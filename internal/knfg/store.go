package knfg

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

type storeMeta struct {
	Source     string            `json:"source"`
	Default    string            `json:"default"`
	Contexts   []string          `json:"contexts"`
	Namespaces map[string]string `json:"namespaces,omitempty"`
	Loaded     time.Time         `json:"loaded"`
}

type store struct {
	Name string
	Dir  string
	Meta storeMeta
}

func mergedPath(root string) string { return filepath.Join(root, "knfg.yaml") }

func storesDir(root string) string { return filepath.Join(root, "stores") }

func contextNoun(n int) string {
	if n == 1 {
		return "context"
	}
	return "contexts"
}

func sanitizeName(s string) string {
	s = filepath.Base(s)
	if ext := filepath.Ext(s); ext != "" && len(ext) <= 5 {
		s = strings.TrimSuffix(s, ext)
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('-')
	}
	return b.String()
}

func validateName(s string) error {
	if reservedNames[s] {
		return fmt.Errorf("%q is a knfg command, pick another store name", s)
	}
	switch {
	case s == "":
		return fmt.Errorf("store name is empty")
	case s == "." || s == "..":
		return fmt.Errorf("store name %q is not allowed", s)
	case len(s) > 64:
		return fmt.Errorf("store name is longer than 64 characters")
	case strings.ContainsAny(s, ":/ \t\n"):
		return fmt.Errorf("store name %q cannot contain ':', '/' or whitespace", s)
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			continue
		}
		return fmt.Errorf("store name %q has an unsupported character %q", s, r)
	}
	return nil
}

func saveStore(root string, s store, config []byte) error {
	if err := validateName(s.Name); err != nil {
		return err
	}
	dir := filepath.Join(storesDir(root), s.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if s.Meta.Loaded.IsZero() {
		s.Meta.Loaded = time.Now().UTC()
	}
	meta, err := json.MarshalIndent(s.Meta, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "config"), config); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "meta.json"), append(meta, '\n'))
}

func loadStore(root, name string) (*store, error) {
	if err := validateName(name); err != nil {
		return nil, err
	}
	dir := filepath.Join(storesDir(root), name)
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil, err
	}
	s := &store{Name: name, Dir: dir}
	if err := json.Unmarshal(b, &s.Meta); err != nil {
		return nil, fmt.Errorf("store %s: %v", name, err)
	}
	return s, nil
}

func storeExists(root, name string) bool {
	_, err := os.Stat(filepath.Join(storesDir(root), name))
	return err == nil
}

func listStores(root string) ([]store, error) {
	entries, err := os.ReadDir(storesDir(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []store
	for _, e := range entries {
		if !e.IsDir() || validateName(e.Name()) != nil {
			continue
		}
		s, err := loadStore(root, e.Name())
		if err != nil {
			s = &store{Name: e.Name(), Dir: filepath.Join(storesDir(root), e.Name())}
		}
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func removeStore(root, name string) error {
	if err := validateName(name); err != nil {
		return err
	}
	dir := filepath.Join(storesDir(root), name)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("no store named %s", name)
	}
	return os.RemoveAll(dir)
}

func renameStore(root, old, new string) error {
	if err := validateName(new); err != nil {
		return err
	}
	from := filepath.Join(storesDir(root), old)
	to := filepath.Join(storesDir(root), new)
	if _, err := os.Stat(from); err != nil {
		return fmt.Errorf("no store named %s", old)
	}
	if _, err := os.Stat(to); err == nil {
		return fmt.Errorf("a store named %s already exists", new)
	}
	return os.Rename(from, to)
}

func (s store) mergedContextName(ctx string) string {
	if len(s.Meta.Contexts) == 1 {
		return s.Name
	}
	return s.Name + ":" + ctx
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func (a *app) runRm(name string, yes bool) error {
	if _, err := loadStore(a.root, name); err != nil {
		return fmt.Errorf("no store named %s", name)
	}
	active := activeContext(a.root)
	if !yes {
		if !a.isTTY {
			return fmt.Errorf("refusing to remove %s without --yes", name)
		}
		ask, _ := newPrompter(bufio.NewReader(a.in), a.out)
		ok, err := ask(fmt.Sprintf("remove %s?", name), false)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(a.out, "aborted")
			return nil
		}
	}
	wasActive := active == name || strings.HasPrefix(active, name+":")
	if err := removeStore(a.root, name); err != nil {
		return err
	}
	after, err := rebuild(a.root, "")
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "removed %s\n", name)
	if wasActive && after == "" {
		fmt.Fprintln(a.out, "no active context; run: knfg <store>")
	}
	return nil
}

func (a *app) runRename(old, new string) error {
	active := activeContext(a.root)
	if err := renameStore(a.root, old, new); err != nil {
		return err
	}
	desired := ""
	switch {
	case active == old:
		desired = new
	case strings.HasPrefix(active, old+":"):
		desired = new + strings.TrimPrefix(active, old)
	}
	if _, err := rebuild(a.root, desired); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "renamed %s to %s\n", old, new)
	return nil
}
