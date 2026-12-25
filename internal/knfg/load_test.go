package knfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const threeContexts = `apiVersion: v1
kind: Config
clusters:
- name: c
  cluster: {server: https://three.example:6443}
contexts:
- name: a
  context: {cluster: c, user: u}
- name: b
  context: {cluster: c, user: u}
- name: c
  context: {cluster: c, user: u}
current-context: b
users:
- name: u
  user: {token: t}
`

const singleContext = `apiVersion: v1
kind: Config
clusters:
- name: only
  cluster: {server: https://one.example:6443}
contexts:
- name: only
  context: {cluster: only, user: only}
current-context: only
users:
- name: only
  user: {token: t}
`

const relativePaths = `apiVersion: v1
kind: Config
clusters:
- name: c1
  cluster:
    server: https://x:6443
    certificate-authority: ca.crt
contexts:
- name: k1
  context: {cluster: c1, user: u1}
current-context: k1
users:
- name: u1
  user:
    client-certificate: ../c.crt
    client-key: /abs/k.key
`

func TestPlanImport(t *testing.T) {
	multi := mustParse(t, threeContexts)
	one := mustParse(t, singleContext)
	yes := func(string, bool) (bool, error) { return true, nil }
	no := func(string, bool) (bool, error) { return false, nil }
	pickB := func([]string) (int, error) { return 1, nil }

	cases := []struct {
		name string
		k    *kubeconfig
		opts loadOptions
		tty  bool
		ask  func(string, bool) (bool, error)
		pick func([]string) (int, error)
		want importPlan
	}{
		{"single context", one, loadOptions{Name: "solo"}, false, nil, nil,
			importPlan{Name: "solo", Contexts: []string{"only"}, Default: "only"}},
		{"all flag", multi, loadOptions{Name: "three", All: true}, false, nil, nil,
			importPlan{Name: "three", Contexts: []string{"a", "b", "c"}, Default: "b"}},
		{"context flag", multi, loadOptions{Name: "three", Context: "c"}, false, nil, nil,
			importPlan{Name: "three", Contexts: []string{"c"}, Default: "c"}},
		{"interactive accepts all", multi, loadOptions{Name: "three"}, true, yes, nil,
			importPlan{Name: "three", Contexts: []string{"a", "b", "c"}, Default: "b"}},
		{"interactive picks one", multi, loadOptions{Name: "three"}, true, no, pickB,
			importPlan{Name: "three", Contexts: []string{"b"}, Default: "b"}},
		{"non-interactive takes current", multi, loadOptions{Name: "three"}, false, nil, nil,
			importPlan{Name: "three", Contexts: []string{"b"}, Default: "b"}},
		{"non-interactive no callbacks", multi, loadOptions{}, false, nil, nil,
			importPlan{Name: "", Contexts: []string{"b"}, Default: "b"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := planImport(c.k, "/tmp/kube", c.opts, c.tty, c.ask, c.pick)
			if err != nil {
				t.Fatal(err)
			}
			if c.opts.Name == "" {
				c.want.Name = "kube"
			}
			if got.Name != c.want.Name {
				t.Fatalf("name %q, want %q", got.Name, c.want.Name)
			}
			if strings.Join(got.Contexts, ",") != strings.Join(c.want.Contexts, ",") {
				t.Fatalf("contexts %v, want %v", got.Contexts, c.want.Contexts)
			}
			if got.Default != c.want.Default {
				t.Fatalf("default %q, want %q", got.Default, c.want.Default)
			}
		})
	}
}

func TestPlanImportErrors(t *testing.T) {
	multi := mustParse(t, threeContexts)
	if _, err := planImport(multi, "/tmp/kube", loadOptions{Context: "zz"}, false, nil, nil); err == nil {
		t.Fatal("unknown context accepted")
	}
	if _, err := planImport(multi, "/tmp/kube", loadOptions{All: true, Context: "a"}, false, nil, nil); err == nil {
		t.Fatal("--all with --context accepted")
	}
	if _, err := planImport(multi, "/tmp/kube", loadOptions{Name: "a:b"}, false, nil, nil); err == nil {
		t.Fatal("name with colon accepted")
	}
	if _, err := planImport(mustParse(t, "apiVersion: v1\nkind: Config\n"), "/tmp/kube", loadOptions{}, false, nil, nil); err == nil {
		t.Fatal("kubeconfig with no contexts accepted")
	}
}

func TestAbsolutizePaths(t *testing.T) {
	k := mustParse(t, relativePaths)
	if err := absolutizePaths(k, "/tmp/x"); err != nil {
		t.Fatal(err)
	}
	if got := field(k.body("clusters", "c1"), "certificate-authority"); got != "/tmp/x/ca.crt" {
		t.Fatalf("ca %q", got)
	}
	if got := field(k.body("users", "u1"), "client-certificate"); got != "/tmp/c.crt" {
		t.Fatalf("cert %q", got)
	}
	if got := field(k.body("users", "u1"), "client-key"); got != "/abs/k.key" {
		t.Fatalf("key %q", got)
	}
	if got := field(k.body("clusters", "c1"), "server"); got != "https://x:6443" {
		t.Fatalf("server %q", got)
	}
}

func writeSource(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadCommand(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "homelab-talos", threeContexts)

	out, err := run(t, root, "load", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"loaded homelab-talos", "now active: homelab-talos", "run: knfg homelab-talos"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
	s, err := loadStore(root, "homelab-talos")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 1 || s.Meta.Default != "b" {
		t.Fatalf("meta %+v", s.Meta)
	}
	if got := activeContext(root); got != "homelab-talos" {
		t.Fatalf("active %q", got)
	}
}

func TestLoadForceKeepsImportedSet(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)

	if _, err := run(t, root, "load", src, "--all"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "load", src, "-f"); err != nil {
		t.Fatal(err)
	}
	s, err := loadStore(root, "three")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 3 {
		t.Fatalf("contexts collapsed to %v", s.Meta.Contexts)
	}
}

func TestLoadNameCollision(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)

	if _, err := run(t, root, "load", src); err != nil {
		t.Fatal(err)
	}
	_, err := run(t, root, "load", src)
	if err == nil || !strings.Contains(err.Error(), "already loaded") {
		t.Fatalf("expected collision error, got %v", err)
	}
	if _, err := run(t, root, "load", src, "-f"); err != nil {
		t.Fatalf("force: %v", err)
	}
}

func TestLoadOverUnreadableStoreNeedsForce(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)
	dir := filepath.Join(storesDir(root), "three")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := run(t, root, "load", src)
	if err == nil || !strings.Contains(err.Error(), "already loaded") {
		t.Fatalf("expected collision error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config")); err == nil {
		t.Fatal("store was overwritten without -f")
	}
	if _, err := run(t, root, "load", src, "-f"); err != nil {
		t.Fatalf("force: %v", err)
	}
}

func TestLoadRejectsBadName(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)
	if _, err := run(t, root, "load", src, "-n", "a:b"); err == nil {
		t.Fatal("colon in name accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "stores")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(root, "stores"))
		if len(entries) != 0 {
			t.Fatalf("wrote %v", entries)
		}
	}
}

const sameClusterOne = `apiVersion: v1
kind: Config
clusters:
- name: c
  cluster: {server: "https://same.example:6443", certificate-authority-data: QUJD}
contexts:
- name: one
  context: {cluster: c, user: u}
current-context: one
users:
- name: u
  user: {token: t}
`

const sameClusterTwo = `apiVersion: v1
kind: Config
clusters:
- name: other
  cluster: {server: "https://same.example:6443", certificate-authority-data: QUJD}
contexts:
- name: two
  context: {cluster: other, user: u2}
current-context: two
users:
- name: u2
  user: {token: t2}
`

func TestLoadMultiplePaths(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	a := writeSource(t, dir, "first.yml", threeContexts)
	b := writeSource(t, dir, "second.yml", singleContext)

	out, err := run(t, root, "load", a, b, "--all")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "loaded first") || !strings.Contains(out, "loaded second") {
		t.Fatalf("output %q", out)
	}
	stores, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 2 {
		t.Fatalf("stores %v", stores)
	}
}

func TestLoadDirectorySkipsNonKubeconfigs(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	writeSource(t, dir, "one.yml", singleContext)
	writeSource(t, dir, "two.yml", threeContexts)
	writeSource(t, dir, "secret.yml", "apiVersion: v1\nkind: Secret\nmetadata: {name: x}\n")

	out, err := run(t, root, "load", dir, "--all")
	if err != nil {
		t.Fatalf("a directory scan should not fail on a non-kubeconfig: %v", err)
	}
	if !strings.Contains(out, "loaded one") || !strings.Contains(out, "loaded two") {
		t.Fatalf("output %q", out)
	}
	if !strings.Contains(out, "secret.yml") {
		t.Fatalf("skip not reported: %q", out)
	}
	if !strings.Contains(out, "skipped 1") {
		t.Fatalf("no skip summary: %q", out)
	}
	stores, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 2 {
		t.Fatalf("stores %v", stores)
	}
}

func TestLoadNameNeedsOnePath(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	a := writeSource(t, dir, "a.yml", singleContext)
	b := writeSource(t, dir, "b.yml", singleContext)
	if _, err := run(t, root, "load", a, b, "-n", "named"); err == nil {
		t.Fatal("-n accepted with two paths")
	}
}

func TestLoadWarnsOnSameCluster(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	a := writeSource(t, dir, "aa.yml", sameClusterOne)
	b := writeSource(t, dir, "bb.yml", sameClusterTwo)

	if _, err := run(t, root, "load", a); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, root, "load", b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "aa") || !strings.Contains(out, "same.example:6443") {
		t.Fatalf("no duplicate-cluster note: %q", out)
	}
	if _, err := loadStore(root, "aa"); err != nil {
		t.Fatalf("first store vanished: %v", err)
	}
	if _, err := loadStore(root, "bb"); err != nil {
		t.Fatal(err)
	}
}

func TestLoadExplicitBadFileStillFails(t *testing.T) {
	root := t.TempDir()
	bad := writeSource(t, t.TempDir(), "secret.yml", "apiVersion: v1\nkind: Secret\nmetadata: {name: x}\n")
	if _, err := run(t, root, "load", bad); err == nil {
		t.Fatal("an explicitly named non-kubeconfig should fail")
	}
}

func TestLoadYesReplacesSameSource(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	writeSource(t, dir, "one.yml", singleContext)
	writeSource(t, dir, "two.yml", threeContexts)

	if _, err := run(t, root, "load", dir); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, root, "load", dir, "-y")
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if strings.Contains(out, "already loaded") {
		t.Fatalf("-y still collided: %q", out)
	}
	if !strings.Contains(out, "replaced") {
		t.Fatalf("replacement not reported: %q", out)
	}
	s, err := loadStore(root, "two")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 3 {
		t.Fatalf("-y should import every context, got %v", s.Meta.Contexts)
	}
}

func TestLoadYesReplacesOtherSource(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	a := writeSource(t, dir, "a.yml", singleContext)
	b := writeSource(t, dir, "b.yml", threeContexts)

	if _, err := run(t, root, "load", a, "-n", "mine"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, root, "load", b, "-n", "mine", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "replaced mine") || !strings.Contains(out, "a.yml") {
		t.Fatalf("replacement from another source not announced: %q", out)
	}
	s, err := loadStore(root, "mine")
	if err != nil {
		t.Fatal(err)
	}
	if s.Meta.Source != b {
		t.Fatalf("source %q, want %q", s.Meta.Source, b)
	}
}
