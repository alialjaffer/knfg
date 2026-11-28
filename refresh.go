package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (a *app) runRefresh(names []string) error {
	stores, err := listStores(a.root)
	if err != nil {
		return err
	}
	if len(stores) == 0 {
		return fmt.Errorf("no stores loaded; run: knfg load <kubeconfig> -n <name>")
	}
	if len(names) > 0 {
		var picked []store
		for _, want := range names {
			found := false
			for _, s := range stores {
				if s.Name == want {
					picked = append(picked, s)
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("no store named %s", want)
			}
		}
		stores = picked
	}

	for _, s := range stores {
		if err := refreshStore(a.root, s); err != nil {
			return err
		}
		fmt.Fprintf(a.out, "refreshed %s (%d %s)\n", s.Name, len(s.Meta.Contexts), contextNoun(len(s.Meta.Contexts)))
	}
	_, err = rebuild(a.root, "")
	return err
}

func refreshStore(root string, s store) error {
	if s.Meta.Source == "" {
		return fmt.Errorf("%s has no source path recorded", s.Name)
	}
	b, err := os.ReadFile(s.Meta.Source)
	if err != nil {
		return fmt.Errorf("%s: %v", s.Name, err)
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		return fmt.Errorf("%s: %v", s.Name, err)
	}

	available := k.names("contexts")
	var kept []string
	for _, c := range s.Meta.Contexts {
		if contains(available, c) {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return fmt.Errorf("%s: none of the imported contexts are in %s any more", s.Name, s.Meta.Source)
	}

	def := s.Meta.Default
	if !contains(kept, def) {
		def = kept[0]
	}
	ns := map[string]string{}
	for c, v := range s.Meta.Namespaces {
		if contains(kept, c) {
			ns[c] = v
		}
	}

	if err := absolutizePaths(k, filepath.Dir(s.Meta.Source)); err != nil {
		return err
	}
	pruneToContexts(k, kept)
	body, err := k.marshal()
	if err != nil {
		return err
	}
	return saveStore(root, store{
		Name: s.Name,
		Meta: storeMeta{Source: s.Meta.Source, Default: def, Contexts: kept, Namespaces: ns, Loaded: time.Now().UTC()},
	}, body)
}
