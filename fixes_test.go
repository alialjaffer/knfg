package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const danglingConfig = `apiVersion: v1
kind: Config
clusters:
- name: here
  cluster: {server: https://here:6443}
contexts:
- name: good
  context: {cluster: here, user: u}
- name: orphan
  context: {cluster: missing, user: missing}
current-context: good
users:
- name: u
  user: {token: t}
`

const anchoredConfig = `apiVersion: v1
kind: Config
clusters:
- name: c1
  cluster: {server: https://one:6443}
- name: c2
  cluster: &shared {server: https://two:6443}
contexts:
- name: keep
  context: {cluster: c2, user: u1}
- name: drop
  context: {cluster: c1, user: u2}
current-context: keep
users:
- name: u1
  user: &cred {token: TOKEN-TWO}
- name: u2
  user: *cred
`

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLoadToleratesDanglingRefs(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "kc", danglingConfig)

	out, err := run(t, root, "load", src, "--all")
	if err != nil {
		t.Fatalf("a dangling ref in an unrelated context must not fail the load: %v", err)
	}
	if !strings.Contains(out, "loaded kc (2 contexts)") {
		t.Fatalf("output %q", out)
	}
	k := mustParse(t, string(mustRead(t, mergedPath(root))))
	if k.entry("contexts", "kc:orphan") == nil {
		t.Fatal("orphan context dropped")
	}
	if got := field(k.body("contexts", "kc:orphan"), "cluster"); got != "missing" {
		t.Fatalf("orphan cluster ref %q", got)
	}
}

func TestLoadRollsBackWhenRebuildFails(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "broken", Meta: storeMeta{Contexts: []string{"x"}, Default: "x"}})
	if err := os.Remove(filepath.Join(root, "stores", "broken", "config")); err != nil {
		t.Fatal(err)
	}
	src := writeSource(t, t.TempDir(), "new", threeContexts)

	if _, err := run(t, root, "load", src); err == nil {
		t.Fatal("expected the unreadable store to fail the rebuild")
	}
	if _, err := loadStore(root, "new"); err == nil {
		t.Fatal("failed load left the store on disk")
	}
}

func TestAliasesAreFlattened(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "anch", anchoredConfig)

	if _, err := run(t, root, "load", src, "--context", "keep"); err != nil {
		t.Fatal(err)
	}
	b := mustRead(t, mergedPath(root))
	if !strings.Contains(string(b), "TOKEN-TWO") {
		t.Fatalf("aliased credentials were lost:\n%s", b)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("merged file does not parse: %v", err)
	}
	var walk func(*yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if n.Kind == yaml.AliasNode || n.Anchor != "" {
			return true
		}
		for _, c := range n.Content {
			if walk(c) {
				return true
			}
		}
		return false
	}
	if walk(&doc) {
		t.Fatalf("merged file still contains anchors or aliases:\n%s", b)
	}
}

func TestAliasesDoNotCrossStores(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	first := writeSource(t, dir, "aa", anchoredConfig)
	second := writeSource(t, dir, "bb", strings.Replace(anchoredConfig, "TOKEN-TWO", "TOKEN-SECOND", 1))

	if _, err := run(t, root, "load", first, "--context", "keep"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "load", second, "--context", "keep"); err != nil {
		t.Fatal(err)
	}
	b := string(mustRead(t, mergedPath(root)))
	k := mustParse(t, b)
	if got := field(k.body("users", "bb"), "token"); got != "TOKEN-SECOND" {
		t.Fatalf("bb token is %q, want TOKEN-SECOND", got)
	}
	if got := field(k.body("users", "aa"), "token"); got != "TOKEN-TWO" {
		t.Fatalf("aa token is %q, want TOKEN-TWO", got)
	}
}

func TestLsWarnsWhenKubeconfigElsewhere(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}})
	t.Setenv("KUBECONFIG", "/tmp/somewhere-else")

	out, err := run(t, root, "ls")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/tmp/somewhere-else") || !strings.Contains(out, "not reading") {
		t.Fatalf("ls did not warn: %q", out)
	}
}

func TestPromptsWhenStdinIsTTY(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)

	var buf bytes.Buffer
	a := &app{root: root, out: &buf, err: &buf, in: strings.NewReader("y\n"), isTTY: false, ttyIn: true}
	cmd := newRootCmd(a)
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"load", src})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Import all?") {
		t.Fatalf("no prompt when stdin is a TTY: %q", buf.String())
	}
	s, err := loadStore(root, "three")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 3 {
		t.Fatalf("contexts %v", s.Meta.Contexts)
	}
}

func TestLoadContextPrunesStoreCopy(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)

	if _, err := run(t, root, "load", src, "--context", "b"); err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, string(mustRead(t, filepath.Join(root, "stores", "three", "config"))))
	if got := k.names("contexts"); len(got) != 1 || got[0] != "b" {
		t.Fatalf("contexts in the store copy: %v", got)
	}
	if got := k.names("clusters"); len(got) != 1 {
		t.Fatalf("clusters in the store copy: %v", got)
	}
	if got := k.names("users"); len(got) != 1 {
		t.Fatalf("users in the store copy: %v", got)
	}
}

func TestLoadNamesTheContextItTook(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)

	out, err := run(t, root, "load", src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "using context b") {
		t.Fatalf("output %q does not name the imported context", out)
	}
}
