package knfg

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// /dev/null is a character device, so a mode check calls it a terminal and
// `knfg load < /dev/null` prompts and then dies on EOF.
func TestIsTTYRejectsDevNull(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("no %s: %v", os.DevNull, err)
	}
	defer f.Close()
	if isTTY(f) {
		t.Fatal("/dev/null is not a terminal")
	}
}

func TestIsTTYRejectsRegularFile(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "file")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTTY(f) {
		t.Fatal("a regular file is not a terminal")
	}
}

func TestIsTTYRejectsPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if isTTY(r) {
		t.Fatal("a pipe is not a terminal")
	}
}

// The regression: a redirected /dev/null used to look like a terminal, so a
// multi-context load printed "Import all?" and then failed on EOF.
func TestLoadWithDevNullStdinDoesNotPrompt(t *testing.T) {
	root := t.TempDir()
	src := writeSource(t, t.TempDir(), "multi", threeContexts)

	devnull, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("no %s: %v", os.DevNull, err)
	}
	defer devnull.Close()

	old := os.Stdin
	os.Stdin = devnull
	defer func() { os.Stdin = old }()

	var buf bytes.Buffer
	a := &app{root: root, out: &buf, err: &buf, in: os.Stdin, ttyIn: isTTY(os.Stdin)}
	cmd := newRootCmd(a)
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"load", src})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("load failed: %v (output %q)", err, buf.String())
	}
	if strings.Contains(buf.String(), "Import all?") {
		t.Fatalf("prompted with a redirected stdin: %q", buf.String())
	}

	s, err := loadStore(root, "multi")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Meta.Contexts) != 1 || s.Meta.Default != "b" {
		t.Fatalf("non-interactive load should take the current context, got %+v", s.Meta)
	}
}
