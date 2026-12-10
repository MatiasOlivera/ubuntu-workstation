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

	packages := map[string]bool{}
	applications := map[string]bool{}
	repositories := map[string]bool{}
	nodes := map[string]bool{}
	edges := map[string][]string{}
	for _, item := range decls {
		for kind, targets := range item.decl.DependsOn {
			switch kind {
			case PackageKind:
				for _, name := range targets {
					if err := validate(root, kind, name, item.owner); err != nil {
						return nil, err
					}
					packages[name] = true
				}
			case ApplicationKind, RepositoryKind:
				for _, name := range targets {
					if err := validate(root, kind, name, item.owner); err != nil {
						return nil, err
					}
					nodes[name] = true
					if kind == ApplicationKind {
						applications[name] = true
					} else {
						repositories[name] = true
					}
				}
				if item.tree == "application" || item.tree == "repository" {
					edges[item.owner] = append(edges[item.owner], targets...)
					nodes[item.owner] = true
					if item.tree == "application" {
						applications[item.owner] = true
					} else {
						repositories[item.owner] = true
					}
				}
			default:
				return nil, fmt.Errorf("%s: unknown dependency kind: %s", item.owner, kind)
			}
		}
	}

	ordered, err := orderNodes(nodes, edges)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)

	targets := make([]Target, 0, len(names)+len(ordered))
	for _, name := range names {
		targets = append(targets, Target{Kind: PackageKind, Name: name})
	}
	for _, name := range ordered {
		kind := ApplicationKind
		if repositories[name] {
			kind = RepositoryKind
		}
		targets = append(targets, Target{Kind: kind, Name: name})
	}
	return targets, nil
}

func readDeclarations(root string) ([]ownerDeclaration, error) {
	var items []ownerDeclaration
	for _, tree := range []string{"application", "repository", "task"} {
		pattern := filepath.Join(root, "provision", tree, "*", "dependencies.json")
		paths, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			data, err := os.ReadFile(filepath.Clean(path))
			if err != nil {
				return nil, err
			}
			var decl declaration
			if err := json.Unmarshal(data, &decl); err != nil {
				return nil, fmt.Errorf("%s: invalid dependency declaration: %w", path, err)
			}
			items = append(items, ownerDeclaration{
				owner: filepath.Base(filepath.Dir(path)),
				tree:  tree,
				decl:  decl,
			})
		}
	}
	return items, nil
}

func validate(root string, kind Kind, name, owner string) error {
	if name == "" {
		return fmt.Errorf("%s: empty %s dependency name", owner, kind)
	}
	var rel string
	switch kind {
	case PackageKind:
		rel = filepath.Join("provision", "package", name, name+".sh")
	case ApplicationKind:
		rel = filepath.Join("provision", "application", name, name+".sh")
	case RepositoryKind:
		rel = filepath.Join("provision", "repository", name, name+".sh")
	}
	if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
		return fmt.Errorf("%s: unknown %s dependency: %s", owner, kind, name)
	}
	return nil
}

func orderNodes(nodes map[string]bool, edges map[string][]string) ([]string, error) {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := map[string]int{}
	ordered := make([]string, 0, len(nodes))
	var visit func(string) error
	visit = func(name string) error {
		switch state[name] {
		case visiting:
			return fmt.Errorf("dependency cycle through application: %s", name)
		case done:
			return nil
		}
		state[name] = visiting
		for _, dep := range edges[name] {
			if nodes[dep] {
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		state[name] = done
		ordered = append(ordered, name)
		return nil
	}
	names := make([]string, 0, len(nodes))
	for name := range nodes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}
