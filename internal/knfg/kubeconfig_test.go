package knfg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

const execPlugin = `apiVersion: v1
kind: Config
preferences: {}
clusters:
- name: prod
  cluster:
    server: https://prod.example:6443
    certificate-authority-data: QUJD
    extensions:
    - name: cluster-info
      extension: {foo: bar}
contexts:
- name: prod-admin
  context: {cluster: prod, user: prod-admin, namespace: apps}
- name: prod-view
  context: {cluster: prod, user: prod-view}
current-context: prod-admin
users:
- name: prod-admin
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: aws
      args: [eks, get-token, --cluster-name, prod]
      env:
      - {name: AWS_PROFILE, value: prod}
      interactiveMode: Never
- name: prod-view
  user: {token: "abc.def.ghi"}
`

func mustParse(t *testing.T, s string) *kubeconfig {
	t.Helper()
	k, err := parseKubeconfig([]byte(s))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return k
}

func TestParseAndMarshalLosesNothing(t *testing.T) {
	t.Parallel()
	k := mustParse(t, execPlugin)
	if got := k.names("contexts"); !reflect.DeepEqual(got, []string{"prod-admin", "prod-view"}) {
		t.Fatalf("contexts %v", got)
	}
	if got := field(k.body("contexts", "prod-admin"), "namespace"); got != "apps" {
		t.Fatalf("namespace %q", got)
	}
	if got := field(k.body("users", "prod-admin"), "exec"); got != "" {
		t.Fatalf("exec should be a mapping, got %q", got)
	}
	if k.currentContext() != "prod-admin" {
		t.Fatalf("current %q", k.currentContext())
	}

	out, err := k.marshal()
	if err != nil {
		t.Fatal(err)
	}
	var want, have any
	if err := yaml.Unmarshal([]byte(execPlugin), &want); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(out, &have); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, have) {
		t.Fatalf("round trip differs:\n%s", out)
	}
}

func TestEditOperations(t *testing.T) {
	t.Parallel()
	k := mustParse(t, execPlugin)
	if err := k.renameEntry("contexts", "prod-view", "x:y"); err != nil {
		t.Fatal(err)
	}
	k.setCurrentContext("x:y")
	if err := k.removeEntry("users", "prod-view"); err != nil {
		t.Fatal(err)
	}

	out, err := k.marshal()
	if err != nil {
		t.Fatal(err)
	}
	back := mustParse(t, string(out))
	if got := back.names("contexts"); !reflect.DeepEqual(got, []string{"prod-admin", "x:y"}) {
		t.Fatalf("contexts %v", got)
	}
	if back.currentContext() != "x:y" {
		t.Fatalf("current %q", back.currentContext())
	}
	if got := back.names("users"); !reflect.DeepEqual(got, []string{"prod-admin"}) {
		t.Fatalf("users %v", got)
	}
	if got := field(back.body("clusters", "prod"), "certificate-authority-data"); got != "QUJD" {
		t.Fatalf("cluster data %q", got)
	}

	dup := mustParse(t, execPlugin)
	item := cloneNode(dup.entry("contexts", "prod-admin"))
	if err := dup.addEntry("contexts", item); err == nil {
		t.Fatal("expected duplicate name error")
	}
	setField(item, "name", "prod-copy")
	if err := dup.addEntry("contexts", item); err != nil {
		t.Fatalf("adding a renamed copy: %v", err)
	}
	if got := dup.names("contexts"); len(got) != 3 {
		t.Fatalf("contexts %v", got)
	}
}

func TestParseRejectsNonKubeconfig(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"", "just a string", "kind: Pod\n", "- a\n- b\n"} {
		if _, err := parseKubeconfig([]byte(bad)); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestRoundTripRealFiles(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("KNFG_REAL_FIXTURES")
	if dir == "" {
		t.Skip("set KNFG_REAL_FIXTURES to a directory of kubeconfigs")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) == 0 {
		t.Fatalf("no files in %s", dir)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		k, err := parseKubeconfig(b)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		out, err := k.marshal()
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		var want, have any
		if err := yaml.Unmarshal(b, &want); err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(out, &have); err != nil {
			t.Errorf("%s marshal: %v", f, err)
			continue
		}
		if !reflect.DeepEqual(want, have) {
			t.Errorf("%s: round trip differs", f)
		}
	}
}
