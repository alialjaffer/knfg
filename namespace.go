package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Merged context names are either "store" or "store:ctx"; both must resolve.
func activeTarget(stores []store, active string) (store, string, bool) {
	if active == "" {
		return store{}, "", false
	}
	if name, ctx, ok := strings.Cut(active, ":"); ok {
		for _, s := range stores {
			if s.Name == name && contains(s.Meta.Contexts, ctx) {
				return s, ctx, true
			}
		}
		return store{}, "", false
	}
	for _, s := range stores {
		if s.Name == active && len(s.Meta.Contexts) == 1 {
			return s, s.Meta.Contexts[0], true
		}
	}
	return store{}, "", false
}

func (a *app) runNs(ns string, clear bool) error {
	stores, err := listStores(a.root)
	if err != nil {
		return err
	}
	active := activeContext(a.root)
	s, ctx, ok := activeTarget(stores, active)
	if !ok {
		return fmt.Errorf("no active context; run: knfg <store>")
	}
	st, err := loadStore(a.root, s.Name)
	if err != nil {
		return err
	}

	if ns == "" && !clear {
		fmt.Fprintln(a.out, st.Meta.Namespaces[ctx])
		return nil
	}

	if clear {
		delete(st.Meta.Namespaces, ctx)
	} else {
		if st.Meta.Namespaces == nil {
			st.Meta.Namespaces = map[string]string{}
		}
		st.Meta.Namespaces[ctx] = ns
	}
	body, err := os.ReadFile(filepath.Join(st.Dir, "config"))
	if err != nil {
		return err
	}
	if err := saveStore(a.root, *st, body); err != nil {
		return err
	}
	if _, err := rebuild(a.root, active); err != nil {
		return err
	}

	if clear {
		fmt.Fprintf(a.out, "%s namespace cleared\n", active)
	} else {
		fmt.Fprintf(a.out, "%s namespace: %s\n", active, ns)
	}
	return nil
}
