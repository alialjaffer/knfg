package knfg

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReservedStoreNames(t *testing.T) {
	reserved := []string{"ls", "load", "rm", "rename", "init", "version", "completion", "upgrade", "help", "pick", "ns", "refresh", "current"}
	for _, name := range reserved {
		if err := validateName(name); err == nil {
			t.Errorf("%q is accepted as a store name but is a command", name)
		}
	}

	var buf bytes.Buffer
	a := &app{root: t.TempDir(), out: &buf, err: &buf, in: strings.NewReader("")}
	for _, cmd := range newRootCmd(a).Commands() {
		if err := validateName(cmd.Name()); err == nil {
			t.Errorf("command %q is not in the reserved list", cmd.Name())
		}
	}
}

func TestCurrent(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}})

	if _, err := run(t, root, "current"); err == nil {
		t.Fatal("current with no active context should fail")
	}
	if _, err := run(t, root, "pair:b"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, root, "current")
	if err != nil {
		t.Fatal(err)
	}
	if out != "pair:b\n" {
		t.Fatalf("got %q", out)
	}
}

func TestNsSetsAndPrints(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}})
	if _, err := run(t, root, "pair:b"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, root, "ns", "apps")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "pair:b") || !strings.Contains(out, "apps") {
		t.Fatalf("output %q", out)
	}
	k := mustParse(t, string(mustRead(t, mergedPath(root))))
	if got := field(k.body("contexts", "pair:b"), "namespace"); got != "apps" {
		t.Fatalf("namespace %q", got)
	}

	out, err = run(t, root, "ns")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "apps" {
		t.Fatalf("print gave %q", out)
	}

	if _, err := run(t, root, "ns", "--clear"); err != nil {
		t.Fatal(err)
	}
	k = mustParse(t, string(mustRead(t, mergedPath(root))))
	if got := field(k.body("contexts", "pair:b"), "namespace"); got != "" {
		t.Fatalf("namespace after clear %q", got)
	}
}

func TestNsSurvivesRebuild(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
	)
	if _, err := run(t, root, "pair:a"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "ns", "apps"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "rm", "solo", "--yes"); err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, string(mustRead(t, mergedPath(root))))
	if got := field(k.body("contexts", "pair:a"), "namespace"); got != "apps" {
		t.Fatalf("namespace lost after rebuild: %q", got)
	}
}

func TestNsNeedsActiveContext(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}}})
	if _, err := run(t, root, "ns", "apps"); err == nil {
		t.Fatal("ns without an active context accepted")
	}
}

func TestRefreshPicksUpSourceChanges(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)
	if _, err := run(t, root, "load", src, "--all"); err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(threeContexts, "token: t", "token: rotated", 1)
	if err := os.WriteFile(src, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, root, "refresh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "refreshed three") {
		t.Fatalf("output %q", out)
	}
	k := mustParse(t, string(mustRead(t, filepath.Join(root, "stores", "three", "config"))))
	if got := field(k.body("users", "u"), "token"); got != "rotated" {
		t.Fatalf("store copy token %q", got)
	}
	if got := len(k.names("contexts")); got != 3 {
		t.Fatalf("contexts %d", got)
	}
}

func TestRefreshKeepsImportedSetAndActive(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)
	if _, err := run(t, root, "load", src, "--context", "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "refresh", "three"); err != nil {
		t.Fatal(err)
	}
	s, err := loadStore(root, "three")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 1 || s.Meta.Contexts[0] != "b" {
		t.Fatalf("contexts %v", s.Meta.Contexts)
	}
	if got := activeContext(root); got != "three" {
		t.Fatalf("active %q", got)
	}
}

func TestRefreshMissingSource(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "three", threeContexts)
	if _, err := run(t, root, "load", src); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	_, err := run(t, root, "refresh")
	if err == nil || !strings.Contains(err.Error(), "three") {
		t.Fatalf("error %v", err)
	}
}

func TestPickActivatesChoice(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
	)

	var buf bytes.Buffer
	a := &app{root: root, out: &buf, err: &buf, in: strings.NewReader("2\n"), isTTY: false, ttyIn: true}
	cmd := newRootCmd(a)
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"pick"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "1)") || !strings.Contains(buf.String(), "solo") {
		t.Fatalf("picker output %q", buf.String())
	}
	if got := activeContext(root); got != "pair:b" {
		t.Fatalf("active %q", got)
	}
}

func TestPickRefusesPipe(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}})
	_, err := run(t, root, "pick")
	if err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("error %v", err)
	}
}

func TestPickAborts(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}})

	var buf bytes.Buffer
	a := &app{root: root, out: &buf, err: &buf, in: strings.NewReader("q\n"), isTTY: false, ttyIn: true}
	cmd := newRootCmd(a)
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"pick"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := activeContext(root); got != "" {
		t.Fatalf("aborted pick activated %q", got)
	}
}
