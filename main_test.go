package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func run(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	a := &app{root: root, out: &buf, err: &buf, in: strings.NewReader(""), isTTY: false}
	cmd := newRootCmd(a)
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestMain(m *testing.M) {
	os.Setenv("KUBECONFIG", "")
	os.Exit(m.Run())
}

func TestVersionCommand(t *testing.T) {
	out, err := run(t, t.TempDir(), "version")
	if err != nil {
		t.Fatal(err)
	}
	if out != "knfg version dev\n" {
		t.Fatalf("got %q", out)
	}
}

func TestConfigRoot(t *testing.T) {
	t.Setenv("KNFG_CONFIG_HOME", "/x")
	t.Setenv("XDG_CONFIG_HOME", "/y")
	if got := configRoot(); got != "/x" {
		t.Fatalf("override: %q", got)
	}

	t.Setenv("KNFG_CONFIG_HOME", "")
	if got := configRoot(); got != "/y/knfg" {
		t.Fatalf("xdg: %q", got)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/h")
	if got := configRoot(); got != "/h/.config/knfg" {
		t.Fatalf("home: %q", got)
	}
}
