package knfg

import (
	"os"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

const soloConfig = `apiVersion: v1
kind: Config
clusters:
- name: default
  cluster: {server: https://solo.example:6443}
contexts:
- name: admin
  context: {cluster: default, user: default}
current-context: admin
users:
- name: default
  user: {token: solo}
`

const pairConfig = `apiVersion: v1
kind: Config
clusters:
- name: default
  cluster: {server: https://pair.example:6443}
contexts:
- name: a
  context: {cluster: default, user: default, namespace: apps}
- name: b
  context: {cluster: default, user: default}
current-context: a
users:
- name: default
  user:
    exec:
      command: aws
      args: [eks, get-token]
      env:
      - {name: AWS_PROFILE, value: pair}
`

func seed(t *testing.T, root string, entries ...store) []store {
	t.Helper()
	for _, s := range entries {
		config := soloConfig
		if s.Name == "pair" {
			config = pairConfig
		}
		if err := saveStore(root, s, []byte(config)); err != nil {
			t.Fatal(err)
		}
	}
	out := make([]store, 0, len(entries))
	for _, s := range entries {
		got, err := loadStore(root, s.Name)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, *got)
	}
	return out
}

func TestBuildMerged(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)

	k, err := buildMerged(stores, "pair:b")
	if err != nil {
		t.Fatal(err)
	}
	out, err := k.marshal()
	if err != nil {
		t.Fatal(err)
	}
	k = mustParse(t, string(out))

	if got := k.names("contexts"); !reflect.DeepEqual(got, []string{"solo", "pair:a", "pair:b"}) {
		t.Fatalf("contexts %v", got)
	}
	if got := k.names("clusters"); !reflect.DeepEqual(got, []string{"solo", "pair:default"}) {
		t.Fatalf("clusters %v", got)
	}
	if got := k.names("users"); !reflect.DeepEqual(got, []string{"solo", "pair:default"}) {
		t.Fatalf("users %v", got)
	}
	if got := field(k.body("contexts", "pair:a"), "cluster"); got != "pair:default" {
		t.Fatalf("pair:a cluster %q", got)
	}
	if got := field(k.body("contexts", "pair:a"), "user"); got != "pair:default" {
		t.Fatalf("pair:a user %q", got)
	}
	if got := field(k.body("contexts", "solo"), "cluster"); got != "solo" {
		t.Fatalf("solo cluster %q", got)
	}
	if k.currentContext() != "pair:b" {
		t.Fatalf("current %q", k.currentContext())
	}
	prefs := mappingValue(k.root, "preferences")
	if prefs == nil || prefs.Kind != yaml.MappingNode || len(prefs.Content) != 0 {
		t.Fatalf("preferences %+v", prefs)
	}
}

func TestBuildMergedKeepsOnlyImportedContexts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := seed(t, root, store{Name: "pair", Meta: storeMeta{Contexts: []string{"b"}, Default: "b"}})
	k, err := buildMerged(stores, "pair")
	if err != nil {
		t.Fatal(err)
	}
	if got := k.names("contexts"); !reflect.DeepEqual(got, []string{"pair"}) {
		t.Fatalf("contexts %v", got)
	}
	if k.entry("clusters", "pair") == nil || k.entry("users", "pair") == nil {
		t.Fatal("cluster and user of the kept context should carry over")
	}
	if k.currentContext() != "pair" {
		t.Fatalf("current %q", k.currentContext())
	}
}

func TestBuildMergedPreservesExecPlugin(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stores := seed(t, root, store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}})
	k, err := buildMerged(stores, "")
	if err != nil {
		t.Fatal(err)
	}
	exec := mappingValue(k.body("users", "pair:default"), "exec")
	if exec == nil {
		t.Fatal("exec block lost")
	}
	if got := field(exec, "command"); got != "aws" {
		t.Fatalf("command %q", got)
	}
	args := mappingValue(exec, "args")
	if args == nil || len(args.Content) != 2 {
		t.Fatalf("args %+v", args)
	}
}

func TestRebuildAdoptsAndPreserves(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)

	active, err := rebuild(root, "solo")
	if err != nil || active != "solo" {
		t.Fatalf("first rebuild: %q %v", active, err)
	}

	active, err = rebuild(root, "pair:a")
	if err != nil || active != "pair:a" {
		t.Fatalf("second rebuild: %q %v", active, err)
	}
	active, err = rebuild(root, "")
	if err != nil || active != "pair:a" {
		t.Fatalf("empty desired must preserve a live current-context: %q %v", active, err)
	}

	if err := removeStore(root, "pair"); err != nil {
		t.Fatal(err)
	}
	active, err = rebuild(root, "")
	if err != nil || active != "" {
		t.Fatalf("removing the active store must clear the context: %q %v", active, err)
	}
	active, err = rebuild(root, "solo")
	if err != nil || active != "solo" {
		t.Fatalf("fallback: %q %v", active, err)
	}

	b, err := os.ReadFile(mergedPath(root))
	if err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, string(b))
	if k.currentContext() != "solo" {
		t.Fatalf("file current %q", k.currentContext())
	}
	if got := k.names("contexts"); !reflect.DeepEqual(got, []string{"solo"}) {
		t.Fatalf("contexts %v", got)
	}
}
