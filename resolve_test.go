package main

import (
	"strings"
	"testing"
)

func storesForResolve() []store {
	return []store{
		{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin"}},
		{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a"}},
		{Name: "minikube", Meta: storeMeta{Contexts: []string{"minikube"}, Default: "minikube"}},
		{Name: "homelab", Meta: storeMeta{Contexts: []string{"minikube", "talos-default"}, Default: "talos-default"}},
	}
}

func TestResolve(t *testing.T) {
	stores := storesForResolve()
	cases := []struct {
		arg, current string
		want         target
	}{
		{"solo", "", target{"solo", "admin", "solo"}},
		{"pair:b", "", target{"pair", "b", "pair:b"}},
		{"pair", "pair:a", target{"pair", "a", "pair:a"}},
		{"pair", "solo", target{"pair", "a", "pair:a"}},
		{"pair", "", target{"pair", "a", "pair:a"}},
		{"minikube", "", target{"minikube", "minikube", "minikube"}},
		{"talos-default", "", target{"homelab", "talos-default", "homelab:talos-default"}},
	}
	for _, c := range cases {
		got, err := resolve(stores, c.current, c.arg)
		if err != nil {
			t.Fatalf("%q from %q: %v", c.arg, c.current, err)
		}
		if got != c.want {
			t.Fatalf("%q from %q = %+v, want %+v", c.arg, c.current, got, c.want)
		}
	}
}

func TestResolveErrors(t *testing.T) {
	stores := storesForResolve()

	if _, err := resolve(stores, "", "pair:zz"); err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Fatalf("unknown context: %v", err)
	}
	if _, err := resolve(stores, "", "minike"); err == nil {
		t.Fatal("prefix should not resolve")
	}
	_, err := resolve(stores, "", "pai")
	if err == nil || !strings.Contains(err.Error(), "pair") {
		t.Fatalf("suggestion missing: %v", err)
	}
	if _, err := resolve(stores, "", "nope:nope"); err == nil {
		t.Fatal("unknown store with context accepted")
	}
}

func TestSuggestions(t *testing.T) {
	stores := storesForResolve()
	got := suggestions(stores, "talos")
	if len(got) != 1 || got[0] != "homelab:talos-default" {
		t.Fatalf("%v", got)
	}
	got = suggestions(stores, "pair")
	if len(got) != 1 || got[0] != "pair" {
		t.Fatalf("%v", got)
	}
	if got := suggestions(stores, "zzz"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}
