// Package dependency resolves the declared dependencies of workstation
// capabilities into an ordered, deduplicated set of install targets.
package dependency

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// Resolve reads every capability declaration under root, validates its
// targets, and returns each unique target once in install order.
func Resolve(root string) ([]Target, error) {
	decls, err := readDeclarations(root)
	if err != nil {
		return nil, err
	}
	sets := newTargetSets()
	if err := addDeclarations(sets, root, decls); err != nil {
		return nil, err
	}
	ordered, err := orderNodes(sets.nodes, sets.edges)
	if err != nil {
		return nil, err
	}
	return sets.targets(ordered), nil
}

func addDeclarations(sets *targetSets, root string, decls []ownerDeclaration) error {
	for _, item := range decls {
		for kind, names := range item.decl.DependsOn {
			if err := sets.add(root, item, kind, names); err != nil {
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

func (s *targetSets) add(root string, item ownerDeclaration, kind Kind, names []string) error {
	switch kind {
	case PackageKind:
		return s.addPackages(root, item.owner, names)
	case ApplicationKind, RepositoryKind:
		return s.addNodes(root, item, kind, names)
	default:
		return fmt.Errorf("%s: unknown dependency kind: %s", item.owner, kind)
	}
}

func (s *targetSets) addPackages(root, owner string, names []string) error {
	for _, name := range names {
		if err := validate(root, PackageKind, name, owner); err != nil {
			return err
		}
		s.packages[name] = true
	}
	return nil
}

func (s *targetSets) addNodes(root string, item ownerDeclaration, kind Kind, names []string) error {
	for _, name := range names {
		if err := validate(root, kind, name, item.owner); err != nil {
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

func readDeclarations(root string) ([]ownerDeclaration, error) {
	var items []ownerDeclaration
	for _, tree := range []string{"application", "repository", "task"} {
		found, err := readTreeDeclarations(root, tree)
		if err != nil {
			return nil, err
		}
		items = append(items, found...)
	}
	return items, nil
}

func readTreeDeclarations(root, tree string) ([]ownerDeclaration, error) {
	pattern := filepath.Join(root, "provision", tree, "*", "dependencies.json")
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var items []ownerDeclaration
	for _, path := range paths {
		item, err := readDeclaration(path, tree)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func readDeclaration(path, tree string) (ownerDeclaration, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return ownerDeclaration{}, err
	}
	var decl declaration
	if err := json.Unmarshal(data, &decl); err != nil {
		return ownerDeclaration{}, fmt.Errorf("%s: invalid dependency declaration: %w", path, err)
	}
	return ownerDeclaration{
		owner: filepath.Base(filepath.Dir(path)),
		tree:  tree,
		decl:  decl,
	}, nil
}

func validate(root string, kind Kind, name, owner string) error {
	if name == "" {
		return fmt.Errorf("%s: empty %s dependency name", owner, kind)
	}
	var rel string
	switch kind {
	case PackageKind:
		// Package names are validated by the typed install route, not a leaf file.
		return nil
	case ApplicationKind:
		// Capability implementations are Go now; the colocated manifest directory
		// is the declaration that remains under provision/application/.
		rel = filepath.Join("provision", "application", name)
	case RepositoryKind:
		rel = filepath.Join("provision", "repository", name)
	}
	if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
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
