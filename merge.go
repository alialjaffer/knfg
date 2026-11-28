package main

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

func buildMerged(stores []store, active string) (*kubeconfig, error) {
	k := &kubeconfig{root: &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}}
	k.root.Content = append(k.root.Content,
		scalar("apiVersion"), scalar("v1"),
		scalar("kind"), scalar("Config"),
		scalar("preferences"), &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"},
	)

	for _, s := range stores {
		src, err := readStoreConfig(s)
		if err != nil {
			return nil, err
		}
		for _, ctx := range s.Meta.Contexts {
			item := src.entry("contexts", ctx)
			body := src.body("contexts", ctx)
			if item == nil || body == nil {
				return nil, fmt.Errorf("store %s: context %q is missing from its config", s.Name, ctx)
			}
			merged := cloneNode(item)
			setField(merged, "name", s.mergedContextName(ctx))
			inner := mappingValue(merged, "context")
			if ns := s.Meta.Namespaces[ctx]; ns != "" {
				setField(inner, "namespace", ns)
			}

			for _, ref := range []struct{ section, key string }{
				{"clusters", "cluster"},
				{"users", "user"},
			} {
				name := field(body, ref.key)
				if name == "" {
					continue
				}
				newName := s.mergedContextName(name)
				refItem := src.entry(ref.section, name)
				if refItem == nil {
					// kubectl lists a context with a dangling ref without complaint,
					// so keep it rather than refusing the whole file.
					continue
				}
				if k.entry(ref.section, newName) == nil {
					copied := cloneNode(refItem)
					setField(copied, "name", newName)
					if err := k.addEntry(ref.section, copied); err != nil {
						return nil, err
					}
				}
				setField(inner, ref.key, newName)
			}
			if err := k.addEntry("contexts", merged); err != nil {
				return nil, err
			}
		}
	}

	if active != "" && k.entry("contexts", active) != nil {
		k.setCurrentContext(active)
	}
	return k, nil
}

// desired wins, then whatever current-context survives, then nothing. Callers
// that only want a mutation to stick pass "".
func rebuild(root, desired string) (string, error) {
	stores, err := listStores(root)
	if err != nil {
		return "", err
	}

	previous := ""
	if b, err := os.ReadFile(mergedPath(root)); err == nil {
		if old, err := parseKubeconfig(b); err == nil {
			previous = old.currentContext()
		}
	}

	k, err := buildMerged(stores, "")
	if err != nil {
		return "", err
	}

	active := ""
	for _, want := range []string{desired, previous} {
		if want != "" && k.entry("contexts", want) != nil {
			active = want
			break
		}
	}
	if active != "" {
		k.setCurrentContext(active)
	}

	out, err := k.marshal()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	if err := writeFileAtomic(mergedPath(root), out); err != nil {
		return "", err
	}
	return active, nil
}

func readStoreConfig(s store) (*kubeconfig, error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, "config"))
	if err != nil {
		return nil, fmt.Errorf("store %s: %v", s.Name, err)
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		return nil, fmt.Errorf("store %s: %v", s.Name, err)
	}
	return k, nil
}

func activeContext(root string) string {
	b, err := os.ReadFile(mergedPath(root))
	if err != nil {
		return ""
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		return ""
	}
	return k.currentContext()
}
