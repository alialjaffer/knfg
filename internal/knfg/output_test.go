package knfg

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func lsFixtures(t *testing.T) (string, []store) {
	t.Helper()
	root := t.TempDir()
	seed(t, root,
		store{Name: "homelab", Meta: storeMeta{Contexts: []string{"minikube", "talos-default"}, Default: "talos-default", Source: "/k/homelab"}},
		store{Name: "minikube", Meta: storeMeta{Contexts: []string{"minikube"}, Default: "minikube", Source: "/k/config_mk"}},
		store{Name: "pair", Meta: storeMeta{Contexts: []string{"a", "b"}, Default: "a", Source: "/k/pair"}},
		store{Name: "solo", Meta: storeMeta{Contexts: []string{"admin"}, Default: "admin", Source: "/k/solo"}},
	)
	stores, err := listStores(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, stores
}

func TestRenderTable(t *testing.T) {
	t.Parallel()
	_, stores := lsFixtures(t)
	rows, err := buildRows(stores, "pair:a")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	renderTable(&buf, rows, false, false, false)
	want := "  homelab    2 contexts\n" +
		"  minikube   1 context\n" +
		"* pair       a            exec:aws   ns apps\n" +
		"  solo       admin        token\n"
	if got := buf.String(); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	buf.Reset()
	renderTable(&buf, rows, true, false, false)
	got := buf.String()
	for _, want := range []string{"  homelab\n", "    minikube", "    talos-default", "  * a", "    b"} {
		if !strings.Contains(got, want) {
			t.Fatalf("--all output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "2 contexts") {
		t.Fatalf("--all still summarises contexts:\n%s", got)
	}
}

func TestRenderJSON(t *testing.T) {
	t.Parallel()
	_, stores := lsFixtures(t)
	rows, err := buildRows(stores, "pair:a")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := renderJSON(&buf, rows); err != nil {
		t.Fatal(err)
	}
	var got []lsRow
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Name != "homelab" || got[2].Name != "pair" {
		t.Fatalf("%+v", got)
	}
	if !got[2].Active {
		t.Fatalf("pair not active: %+v", got[2])
	}
	active := 0
	for _, r := range got {
		for _, c := range r.Contexts {
			if c.Active {
				active++
				if c.Namespace != "apps" {
					t.Fatalf("namespace %q", c.Namespace)
				}
			}
		}
	}
	if active != 1 {
		t.Fatalf("%d active contexts", active)
	}
	if got[0].Source != "/k/homelab" {
		t.Fatalf("source %q", got[0].Source)
	}
}

func TestEmptyStoreList(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	renderTable(&buf, nil, false, false, false)
	want := "no stores loaded\nrun: knfg load <kubeconfig> -n <name>\n"
	if got := buf.String(); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestShiftKeepsSixEachEnd(t *testing.T) {
	t.Parallel()
	long := "213846071402284469-cd0839ba46c544c418ec69e2563aec7f3"
	if got := shift(long, false); got != "213846...aec7f3" {
		t.Fatalf("got %q", got)
	}
	if got := shift(long, true); got != long {
		t.Fatalf("--wide changed it: %q", got)
	}
	if got := shift("short-name", false); got != "short-name" {
		t.Fatalf("short name truncated: %q", got)
	}
}
