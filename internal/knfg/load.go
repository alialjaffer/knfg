package knfg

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
	Yes     bool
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
		return importPlan{}, fmt.Errorf("has no contexts")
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
		return importPlan{}, fmt.Errorf("no context %q (has %s)", opts.Context, strings.Join(names, ", "))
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

func (a *app) runLoad(paths []string, opts loadOptions) error {
	warnKubeconfig(a.err, mergedPath(a.root))
	files, err := expandPaths(paths)
	if err != nil {
		return err
	}
	if len(files) > 1 && opts.Name != "" {
		return fmt.Errorf("-n names one file; load them one at a time to name each")
	}

	if opts.Yes {
		opts.All = true
		opts.Force = true
	}

	mass := len(files) > 1
	loaded, scannedSkips := 0, 0
	var failed []string
	for _, f := range files {
		err := a.loadOne(f.path, opts, mass)
		if err == nil {
			loaded++
			continue
		}
		if f.scanned {
			fmt.Fprintf(a.err, "skipped %v\n", err)
			scannedSkips++
			continue
		}
		if !mass {
			return err
		}
		fmt.Fprintf(a.err, "failed %v\n", err)
		failed = append(failed, filepath.Base(f.path))
	}
	if len(failed) > 0 {
		return fmt.Errorf("loaded %d, failed %d (%s)", loaded, len(failed), strings.Join(failed, ", "))
	}
	if mass {
		fmt.Fprintf(a.out, "loaded %d stores", loaded)
		if scannedSkips > 0 {
			fmt.Fprintf(a.out, ", skipped %d", scannedSkips)
		}
		fmt.Fprintln(a.out)
	}
	return nil
}

type loadTarget struct {
	path    string
	scanned bool
}

func expandPaths(paths []string) ([]loadTarget, error) {
	var out []loadTarget
	for _, path := range paths {
		fi, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			out = append(out, loadTarget{path: path})
			continue
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		found := 0
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			out = append(out, loadTarget{path: filepath.Join(path, e.Name()), scanned: true})
			found++
		}
		if found == 0 {
			return nil, fmt.Errorf("no files in %s", path)
		}
	}
	return out, nil
}

func (a *app) loadOne(path string, opts loadOptions, quiet bool) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	shown := filepath.Base(path)
	b, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("%s: %v", shown, err)
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		return fmt.Errorf("%s: %v", shown, err)
	}

	name := opts.Name
	if name == "" {
		name = sanitizeName(path)
	}
	if err := validateName(name); err != nil {
		return err
	}

	existing, _ := loadStore(a.root, name)
	exists := storeExists(a.root, name)
	if exists && !opts.Force {
		from := ""
		if existing != nil {
			from = " from " + existing.Meta.Source
		}
		return fmt.Errorf("%s is already loaded%s; pass -f to replace it", name, from)
	}
	if existing != nil {
		fmt.Fprintf(a.out, "replaced %s (was loaded from %s)\n", name, filepath.Base(existing.Meta.Source))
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
		return fmt.Errorf("%s: %v", shown, err)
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
		if !exists {
			_ = removeStore(a.root, plan.Name)
			_, _ = rebuild(a.root, "")
		}
		return err
	}

	noun := contextNoun(len(plan.Contexts))
	if len(plan.Contexts) < total {
		fmt.Fprintf(a.out, "using context %s\n", strings.Join(plan.Contexts, ", "))
	}
	fmt.Fprintf(a.out, "loaded %s (%d %s)\n", plan.Name, len(plan.Contexts), noun)
	if other, server := sameCluster(a.root, plan.Name); other != "" {
		fmt.Fprintf(a.out, "note: %s and %s both point at %s\n", plan.Name, other, server)
	}
	if quiet {
		return nil
	}
	if active != "" && (active == plan.Name || strings.HasPrefix(active, plan.Name+":")) {
		fmt.Fprintf(a.out, "now active: %s\n", active)
	}
	fmt.Fprintf(a.out, "run: knfg %s\n", s.mergedContextName(plan.Default))
	return nil
}

func sameCluster(root, name string) (string, string) {
	stores, err := listStores(root)
	if err != nil {
		return "", ""
	}
	mine := map[string]bool{}
	for _, s := range stores {
		if s.Name == name {
			mine = clusterKeys(s)
		}
	}
	if len(mine) == 0 {
		return "", ""
	}
	for _, s := range stores {
		if s.Name == name {
			continue
		}
		for key := range clusterKeys(s) {
			if mine[key] {
				server, _, _ := strings.Cut(key, "|")
				return s.Name, server
			}
		}
	}
	return "", ""
}

func clusterKeys(s store) map[string]bool {
	k, err := readStoreConfig(s)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, c := range k.names("contexts") {
		cluster := k.body("clusters", field(k.body("contexts", c), "cluster"))
		if cluster == nil {
			continue
		}
		server := field(cluster, "server")
		if server == "" {
			continue
		}
		out[server+"|"+field(cluster, "certificate-authority-data")] = true
	}
	return out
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
