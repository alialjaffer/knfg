package knfg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	root := t.TempDir()
	s := store{Name: "prod", Meta: storeMeta{Source: "/tmp/x.yaml", Default: "a", Contexts: []string{"a", "b"}}}
	if err := saveStore(root, s, []byte("apiVersion: v1\nkind: Config\n")); err != nil {
		t.Fatal(err)
	}

	got, err := loadStore(root, "prod")
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta.Default != "a" || !reflect.DeepEqual(got.Meta.Contexts, []string{"a", "b"}) {
		t.Fatalf("meta %+v", got.Meta)
	}
	if got.Meta.Source != "/tmp/x.yaml" {
		t.Fatalf("source %q", got.Meta.Source)
	}

	fi, err := os.Stat(filepath.Join(root, "stores", "prod", "config"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %o", fi.Mode().Perm())
	}
	di, err := os.Stat(filepath.Join(root, "stores", "prod"))
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Fatalf("store dir mode %o", di.Mode().Perm())
	}

	if err := saveStore(root, s, []byte("apiVersion: v1\nkind: Config\n")); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(root, "stores", "prod", "*.tmp*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}

	if err := renameStore(root, "prod", "prod2"); err != nil {
		t.Fatal(err)
	}
	if _, err := loadStore(root, "prod2"); err != nil {
		t.Fatal(err)
	}
	if err := renameStore(root, "prod2", "prod2"); err == nil {
		t.Fatal("rename to self should fail")
	}

	if err := removeStore(root, "prod2"); err != nil {
		t.Fatal(err)
	}
	names, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("left behind %v", names)
	}
}

func TestListStoresSortedAndMissingRoot(t *testing.T) {
	root := t.TempDir()
	names, err := listStores(root)
	if err != nil || len(names) != 0 {
		t.Fatalf("%v %v", names, err)
	}
	for _, n := range []string{"zeta", "alpha", "mid"} {
		if err := saveStore(root, store{Name: n}, []byte("apiVersion: v1\nkind: Config\n")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Name != "alpha" || got[2].Name != "zeta" {
		t.Fatalf("%v", got)
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"/a/b/homelab-talos": "homelab-talos",
		"ertiqa.yml":         "ertiqa",
		"config 2":           "config-2",
		"GKE1-prod":          "GKE1-prod",
		"config_aks":         "config_aks",
		"a:b":                "a-b",
		"":                   "",
	}
	for in, want := range cases {
		if got := sanitizeName(in); got != want {
			t.Errorf("sanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateName(t *testing.T) {
	for _, bad := range []string{"", "a:b", "a/b", "a b", ".", ".."} {
		if err := validateName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, ok := range []string{"GKE1-prod", "config_2", "a.b", "prod"} {
		if err := validateName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
}

func TestMergedContextName(t *testing.T) {
	one := store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}}}
	if got := one.mergedContextName("admin"); got != "solo" {
		t.Fatalf("%q", got)
	}
	many := store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}}}
	if got := many.mergedContextName("a"); got != "pair:a" {
		t.Fatalf("%q", got)
	}
}
