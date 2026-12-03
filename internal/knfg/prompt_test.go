package knfg

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func TestAsk(t *testing.T) {
	var out bytes.Buffer
	ask, _ := newPrompter(bufio.NewReader(strings.NewReader("\nyes\nno\nbogus\ny\n")), &out)

	if v, err := ask("import all?", true); err != nil || !v {
		t.Fatalf("empty answer should take the default: %v %v", v, err)
	}
	if v, err := ask("import all?", false); err != nil || !v {
		t.Fatalf("yes: %v %v", v, err)
	}
	if v, err := ask("import all?", true); err != nil || v {
		t.Fatalf("no: %v %v", v, err)
	}
	if v, err := ask("import all?", false); err != nil || !v {
		t.Fatalf("retry after a bad answer: %v %v", v, err)
	}
	if !strings.Contains(out.String(), "please answer y or n") {
		t.Fatalf("no retry prompt in %q", out.String())
	}
}

func TestAskGivesUp(t *testing.T) {
	ask, _ := newPrompter(bufio.NewReader(strings.NewReader("bogus\nbogus\n")), &bytes.Buffer{})
	if _, err := ask("q", true); err == nil {
		t.Fatal("two bad answers should error")
	}
}

func TestPick(t *testing.T) {
	var out bytes.Buffer
	_, pick := newPrompter(bufio.NewReader(strings.NewReader("2\n")), &out)
	i, err := pick([]string{"a", "b", "c"})
	if err != nil || i != 1 {
		t.Fatalf("got %d %v", i, err)
	}
	if !strings.Contains(out.String(), "1) a") || !strings.Contains(out.String(), "3) c") {
		t.Fatalf("list not printed: %q", out.String())
	}

	_, pick = newPrompter(bufio.NewReader(strings.NewReader("9\n")), &bytes.Buffer{})
	if _, err := pick([]string{"a", "b"}); err == nil {
		t.Fatal("out of range choice accepted")
	}
}
