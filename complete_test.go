package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func completeValues(t *testing.T, root, toComplete string) []string {
	t.Helper()
	fn := completeStores(root)
	got, directive := fn(&cobra.Command{}, nil, toComplete)
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive %v", directive)
	}
	values := make([]string, len(got))
	for i, g := range got {
		if !strings.Contains(g, "\t") {
			t.Fatalf("completion %q has no description", g)
		}
		values[i] = strings.SplitN(g, "\t", 2)[0]
	}
	return values
}

func TestCompleteStores(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)

	got := completeValues(t, root, "")
	want := []string{"pair", "pair:a", "pair:b", "solo"}
	sort.Strings(got)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v, want %v", got, want)
	}

	got = completeValues(t, root, "pair:")
	if strings.Join(got, " ") != "pair:a pair:b" {
		t.Fatalf("prefix pair: gave %v", got)
	}

	got = completeValues(t, root, "so")
	if strings.Join(got, " ") != "solo" {
		t.Fatalf("prefix so gave %v", got)
	}

	got = completeValues(t, root, "adm")
	if strings.Join(got, " ") != "solo" {
		t.Fatalf("a source context name should complete to its qualified name, got %v", got)
	}

	for _, g := range stringSlice(t, root, "pair:a") {
		if !strings.Contains(g, "apps") {
			t.Fatalf("completion %q lacks the namespace", g)
		}
	}
}

func stringSlice(t *testing.T, root, toComplete string) []string {
	t.Helper()
	got, _ := completeStores(root)(&cobra.Command{}, nil, toComplete)
	return got
}

func TestCompleteSkipsUnreadableStore(t *testing.T) {
	root := t.TempDir()
	seed(t, root, store{Name: "broken", Meta: storeMeta{Contexts: []string{"x"}, Default: "x"}})
	if err := os.Remove(filepath.Join(root, "stores", "broken", "config")); err != nil {
		t.Fatal(err)
	}
	got, directive := completeStores(root)(&cobra.Command{}, nil, "")
	if len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive %v", directive)
	}
}

func TestCompleteStoreNamesOnly(t *testing.T) {
	root := t.TempDir()
	seed(t, root,
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
	)
	got, _ := completeStoreNames(root)(&cobra.Command{}, nil, "")
	if strings.Join(got, " ") != "pair\tsolo" && strings.Join(got, " ") != "pair solo" {
		t.Fatalf("%v", got)
	}
	for _, g := range got {
		if strings.Contains(g, ":") {
			t.Fatalf("store-name completion returned a context: %q", g)
		}
	}
}
