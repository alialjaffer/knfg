package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type loadOptions struct {
	Name    string
	All     bool
	Context string
	Force   bool
}

type importPlan struct {
	Name     string
	Contexts []string
	Default  string
}

func planImport(k *kubeconfig, path string, opts loadOptions, interactive bool,
	ask func(string, bool) (bool, error), pick func([]string) (int, error)) (importPlan, error) {

	name := opts.Name
	if name == "" {
		name = sanitizeName(path)
	}
	if err := validateName(name); err != nil {
		return importPlan{}, err
	}
	if opts.All && opts.Context != "" {
		return importPlan{}, fmt.Errorf("use --all or --context, not both")
	}

	names := k.names("contexts")
	if len(names) == 0 {
		return importPlan{}, fmt.Errorf("%s has no contexts", path)
	}
	fallback := names[0]
	if cur := k.currentContext(); cur != "" {
		for _, n := range names {
			if n == cur {
				fallback = cur
				break
			}
		}
	}

	if opts.Context != "" {
		for _, n := range names {
			if n == opts.Context {
				return importPlan{Name: name, Contexts: []string{n}, Default: n}, nil
			}
		}
		return importPlan{}, fmt.Errorf("%s has no context %q (has %s)", path, opts.Context, strings.Join(names, ", "))
	}
	if len(names) == 1 {
		return importPlan{Name: name, Contexts: []string{names[0]}, Default: names[0]}, nil
	}
	if opts.All {
		return importPlan{Name: name, Contexts: names, Default: fallback}, nil
	}
	if interactive && ask != nil {
		all, err := ask(fmt.Sprintf("%s has %d contexts. Import all?", name, len(names)), true)
		if err != nil {
			return importPlan{}, err
		}
		if all {
			return importPlan{Name: name, Contexts: names, Default: fallback}, nil
		}
		if pick != nil {
			i, err := pick(names)
			if err != nil {
				return importPlan{}, err
			}
			return importPlan{Name: name, Contexts: []string{names[i]}, Default: names[i]}, nil
		}
	}
	return importPlan{Name: name, Contexts: []string{fallback}, Default: fallback}, nil
}

func absolutizePaths(k *kubeconfig, baseDir string) error {
	for _, ctx := range k.names("contexts") {
		body := k.body("contexts", ctx)
		if body == nil {
			continue
		}
		if c := k.body("clusters", field(body, "cluster")); c != nil {
			absolutizeField(c, "certificate-authority", baseDir)
		}
		if u := k.body("users", field(body, "user")); u != nil {
			for _, key := range []string{"client-certificate", "client-key", "tokenFile"} {
				absolutizeField(u, key, baseDir)
			}
		}
	}
	return nil
}

func absolutizeField(n *yaml.Node, key, baseDir string) {
	v := field(n, key)
	if v == "" || filepath.IsAbs(v) || strings.Contains(v, "://") {
		return
	}
	setField(n, key, filepath.Join(baseDir, v))
}
