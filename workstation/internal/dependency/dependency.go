// Package dependency resolves the declared dependencies of workstation
// capabilities into an ordered, deduplicated set of install targets.
package dependency

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
)

// Kind is the type of a dependency target.
type Kind string

const (
	// PackageKind targets a shared package installer.
	PackageKind Kind = "package"
	// ApplicationKind targets another application capability.
	ApplicationKind Kind = "application"
	// RepositoryKind targets a shared repository capability.
	RepositoryKind Kind = "repository"
)

// Target is one resolved dependency to install.
type Target struct {
	Kind Kind
	Name string
}

type declaration struct {
	DependsOn map[Kind][]string `json:"dependsOn"`
}

type ownerDeclaration struct {
	owner string
	tree  string
	decl  declaration
}

// Resolve reads every embedded capability declaration from fsys, validates its
// targets, and returns each unique target once in install order.
func Resolve(fsys fs.FS) ([]Target, error) {
	decls, err := readDeclarations(fsys)
	if err != nil {
		return nil, err
	}
	sets := newTargetSets()
	if err := addDeclarations(sets, fsys, decls); err != nil {
		return nil, err
	}
	ordered, err := orderNodes(sets.nodes, sets.edges)
	if err != nil {
		return nil, err
	}
	return sets.targets(ordered), nil
}

func addDeclarations(sets *targetSets, fsys fs.FS, decls []ownerDeclaration) error {
	for _, item := range decls {
		for kind, names := range item.decl.DependsOn {
			if err := sets.add(fsys, item, kind, names); err != nil {
				return err
			}
		}
	}
	return nil
}

type targetSets struct {
	packages     map[string]bool
	applications map[string]bool
	repositories map[string]bool
	nodes        map[string]bool
	edges        map[string][]string
}

func newTargetSets() *targetSets {
	return &targetSets{
		packages:     map[string]bool{},
		applications: map[string]bool{},
		repositories: map[string]bool{},
		nodes:        map[string]bool{},
		edges:        map[string][]string{},
	}
}

func (s *targetSets) add(fsys fs.FS, item ownerDeclaration, kind Kind, names []string) error {
	switch kind {
	case PackageKind:
		return s.addPackages(fsys, item.owner, names)
	case ApplicationKind, RepositoryKind:
		return s.addNodes(fsys, item, kind, names)
	default:
		return fmt.Errorf("%s: unknown dependency kind: %s", item.owner, kind)
	}
}

func (s *targetSets) addPackages(fsys fs.FS, owner string, names []string) error {
	for _, name := range names {
		if err := validate(fsys, PackageKind, name, owner); err != nil {
			return err
		}
		s.packages[name] = true
	}
	return nil
}

func (s *targetSets) addNodes(fsys fs.FS, item ownerDeclaration, kind Kind, names []string) error {
	for _, name := range names {
		if err := validate(fsys, kind, name, item.owner); err != nil {
			return err
		}
		s.nodes[name] = true
		s.mark(kind, name)
	}
	if item.tree == "application" || item.tree == "repository" {
		s.edges[item.owner] = append(s.edges[item.owner], names...)
		s.nodes[item.owner] = true
		s.mark(nodeKind(item.tree), item.owner)
	}
	return nil
}

func (s *targetSets) mark(kind Kind, name string) {
	if kind == ApplicationKind {
		s.applications[name] = true
		return
	}
	if kind == RepositoryKind {
		s.repositories[name] = true
	}
}

func nodeKind(tree string) Kind {
	if tree == "application" {
		return ApplicationKind
	}
	return RepositoryKind
}

func (s *targetSets) targets(ordered []string) []Target {
	names := make([]string, 0, len(s.packages))
	for name := range s.packages {
		names = append(names, name)
	}
	sort.Strings(names)

	targets := make([]Target, 0, len(names)+len(ordered))
	for _, name := range names {
		targets = append(targets, Target{Kind: PackageKind, Name: name})
	}
	for _, name := range ordered {
		kind := ApplicationKind
		if s.repositories[name] {
			kind = RepositoryKind
		}
		targets = append(targets, Target{Kind: kind, Name: name})
	}
	return targets
}

func readDeclarations(fsys fs.FS) ([]ownerDeclaration, error) {
	var items []ownerDeclaration
	for _, tree := range []string{"application", "repository", "task"} {
		found, err := readTreeDeclarations(fsys, tree)
		if err != nil {
			return nil, err
		}
		items = append(items, found...)
	}
	return items, nil
}

func readTreeDeclarations(fsys fs.FS, tree string) ([]ownerDeclaration, error) {
	paths, err := fs.Glob(fsys, "data/"+tree+"/*/dependencies.json")
	if err != nil {
		return nil, err
	}
	var items []ownerDeclaration
	for _, file := range paths {
		item, err := readDeclaration(fsys, file, tree)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func readDeclaration(fsys fs.FS, file, tree string) (ownerDeclaration, error) {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return ownerDeclaration{}, err
	}
	var decl declaration
	if err := json.Unmarshal(data, &decl); err != nil {
		return ownerDeclaration{}, fmt.Errorf("%s: invalid dependency declaration: %w", file, err)
	}
	return ownerDeclaration{
		owner: path.Base(path.Dir(file)),
		tree:  tree,
		decl:  decl,
	}, nil
}

func validate(fsys fs.FS, kind Kind, name, owner string) error {
	if name == "" {
		return fmt.Errorf("%s: empty %s dependency name", owner, kind)
	}
	var tree string
	switch kind {
	case PackageKind:
		// Package names are validated by the typed install route, not a manifest.
		return nil
	case ApplicationKind:
		tree = "application"
	case RepositoryKind:
		tree = "repository"
	}
	if _, err := fs.Stat(fsys, "data/"+tree+"/"+name); err != nil {
		return fmt.Errorf("%s: unknown %s dependency: %s", owner, kind, name)
	}
	return nil
}

type nodeOrder struct {
	nodes   map[string]bool
	edges   map[string][]string
	state   map[string]int
	ordered []string
}

const (
	unvisited = 0
	visiting  = 1
	done      = 2
)

func orderNodes(nodes map[string]bool, edges map[string][]string) ([]string, error) {
	o := nodeOrder{
		nodes: nodes,
		edges: edges,
		state: map[string]int{},
	}
	names := make([]string, 0, len(nodes))
	for name := range nodes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := o.visit(name); err != nil {
			return nil, err
		}
	}
	return o.ordered, nil
}

func (o *nodeOrder) visit(name string) error {
	switch o.state[name] {
	case visiting:
		return fmt.Errorf("dependency cycle through application: %s", name)
	case done:
		return nil
	}
	o.state[name] = visiting
	if err := o.visitDeps(name); err != nil {
		return err
	}
	o.state[name] = done
	o.ordered = append(o.ordered, name)
	return nil
}

func (o *nodeOrder) visitDeps(name string) error {
	for _, dep := range o.edges[name] {
		if o.nodes[dep] {
			if err := o.visit(dep); err != nil {
				return err
			}
		}
	}
	return nil
}
