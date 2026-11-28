package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestRmActiveStoreClearsCurrentContext(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)
	if _, err := run(t, root, "pair:a"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, root, "rm", "pair", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "removed pair") {
		t.Fatalf("output %q", out)
	}
	if got := activeContext(root); got != "" {
		t.Fatalf("active %q, want none", got)
	}
	stores, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 1 || stores[0].Name != "solo" {
		t.Fatalf("stores %v", stores)
	}
}

func TestRmNeedsConfirmationOffTTY(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}})
	if _, err := run(t, root, "rm", "solo"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected a --yes error, got %v", err)
	}
	if _, err := loadStore(root, "solo"); err != nil {
		t.Fatalf("store should survive: %v", err)
	}
}

func TestRmUnknownStore(t *testing.T) {
	root := t.TempDir()
	_, err := run(t, root, "rm", "nope", "--yes")
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("%v", err)
	}
	if _, statErr := os.Stat(mergedPath(root)); statErr == nil {
		t.Fatal("merged file should not exist")
	}
}

func TestRenameKeepsImportsAndActive(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}})
	if _, err := run(t, root, "solo"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, root, "rename", "solo", "gke1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "renamed solo to gke1") {
		t.Fatalf("output %q", out)
	}
	s, err := loadStore(root, "gke1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Meta.Contexts, []string{"admin"}) {
		t.Fatalf("meta %+v", s.Meta)
	}
	if got := activeContext(root); got != "gke1" {
		t.Fatalf("active %q", got)
	}
}

func TestRenameToExistingStore(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)
	if _, err := run(t, root, "rename", "solo", "pair"); err == nil {
		t.Fatal("rename onto an existing store accepted")
	}
}
