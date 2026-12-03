package knfg

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitCreatesEmptyConfig(t *testing.T) {
	root := t.TempDir()
	out, err := run(t, root, "init")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"export KUBECONFIG=", "knfg completion", "knfg load", "knfg skill"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
	if !strings.Contains(out, mergedPath(root)) {
		t.Fatalf("output does not name the merged file: %q", out)
	}

	b, err := os.ReadFile(mergedPath(root))
	if err != nil {
		t.Fatal(err)
	}
	k, err := parseKubeconfig(b)
	if err != nil {
		t.Fatalf("empty config does not parse: %v", err)
	}
	if len(k.names("contexts")) != 0 {
		t.Fatalf("contexts %v", k.names("contexts"))
	}
	if fi, err := os.Stat(storesDir(root)); err != nil || !fi.IsDir() {
		t.Fatalf("stores dir: %v", err)
	}

	sentinel := []byte("apiVersion: v1\nkind: Config\ncurrent-context: keep-me\n")
	if err := os.WriteFile(mergedPath(root), sentinel, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, root, "init"); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(mergedPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, sentinel) {
		t.Fatal("init overwrote an existing merged file")
	}
}

func TestWarnKubeconfig(t *testing.T) {
	merged := filepath.Join(t.TempDir(), "knfg.yaml")

	t.Setenv("KUBECONFIG", "/tmp/other-config")
	var buf bytes.Buffer
	warnKubeconfig(&buf, merged)
	if !strings.Contains(buf.String(), "/tmp/other-config") || !strings.Contains(buf.String(), "not reading") {
		t.Fatalf("warning %q", buf.String())
	}

	t.Setenv("KUBECONFIG", merged)
	buf.Reset()
	warnKubeconfig(&buf, merged)
	if buf.String() != "" {
		t.Fatalf("no warning expected, got %q", buf.String())
	}

	t.Setenv("KUBECONFIG", "/tmp/a:"+merged)
	buf.Reset()
	warnKubeconfig(&buf, merged)
	if buf.String() != "" {
		t.Fatalf("merged file in a list should be accepted, got %q", buf.String())
	}

	t.Setenv("KUBECONFIG", "")
	buf.Reset()
	warnKubeconfig(&buf, merged)
	if buf.String() != "" {
		t.Fatalf("no warning expected when unset, got %q", buf.String())
	}
}
