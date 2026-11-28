package main

import (
	"bufio"
	"fmt"
	"os"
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

func (a *app) runLoad(path string, opts loadOptions) error {
	warnKubeconfig(a.err, mergedPath(a.root))
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("read %s: %v", path, err)
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}

	name := opts.Name
	if name == "" {
		name = sanitizeName(path)
	}
	if err := validateName(name); err != nil {
		return err
	}

	existing, _ := loadStore(a.root, name)
	if existing != nil && !opts.Force {
		return fmt.Errorf("%s is already loaded from %s; pass -f to replace it", name, existing.Meta.Source)
	}

	var ask func(string, bool) (bool, error)
	var pick func([]string) (int, error)
	if a.ttyIn {
		ask, pick = newPrompter(bufio.NewReader(a.in), a.out)
	}

	opts.Name = name
	total := len(k.names("contexts"))
	plan, err := planImport(k, path, opts, a.ttyIn, ask, pick)
	if err != nil {
		return err
	}
	if existing != nil && opts.Force && !opts.All && opts.Context == "" {
		available := k.names("contexts")
		var kept []string
		for _, c := range existing.Meta.Contexts {
			if contains(available, c) {
				kept = append(kept, c)
			}
		}
		if len(kept) > 0 {
			plan.Contexts = kept
			if contains(kept, existing.Meta.Default) {
				plan.Default = existing.Meta.Default
			} else {
				plan.Default = kept[0]
			}
		}
	}

	if err := absolutizePaths(k, filepath.Dir(abs)); err != nil {
		return err
	}
	pruneToContexts(k, plan.Contexts)
	body, err := k.marshal()
	if err != nil {
		return err
	}
	s := store{Name: plan.Name, Meta: storeMeta{Source: abs, Default: plan.Default, Contexts: plan.Contexts}}
	if err := saveStore(a.root, s, body); err != nil {
		return err
	}

	desired := ""
	if activeContext(a.root) == "" {
		desired = s.mergedContextName(plan.Default)
	}
	active, err := rebuild(a.root, desired)
	if err != nil {
		if existing == nil {
			_ = removeStore(a.root, plan.Name)
			_, _ = rebuild(a.root, "")
		}
		return err
	}

	noun := "contexts"
	if len(plan.Contexts) == 1 {
		noun = "context"
	}
	if len(plan.Contexts) < total {
		fmt.Fprintf(a.out, "using context %s\n", strings.Join(plan.Contexts, ", "))
	}
	fmt.Fprintf(a.out, "loaded %s (%d %s)\n", plan.Name, len(plan.Contexts), noun)
	if active != "" && (active == plan.Name || strings.HasPrefix(active, plan.Name+":")) {
		fmt.Fprintf(a.out, "now active: %s\n", active)
	}
	fmt.Fprintf(a.out, "run: knfg %s\n", s.mergedContextName(plan.Default))
	return nil
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func pruneToContexts(k *kubeconfig, keep []string) {
	for _, name := range k.names("contexts") {
		if !contains(keep, name) {
			_ = k.removeEntry("contexts", name)
		}
	}

	usedClusters := map[string]bool{}
	usedUsers := map[string]bool{}
	for _, name := range k.names("contexts") {
		body := k.body("contexts", name)
		usedClusters[field(body, "cluster")] = true
		usedUsers[field(body, "user")] = true
	}
	for _, section := range []struct {
		name string
		used map[string]bool
	}{
		{"clusters", usedClusters},
		{"users", usedUsers},
	} {
		for _, name := range k.names(section.name) {
			if !section.used[name] {
				_ = k.removeEntry(section.name, name)
			}
		}
	}
}
