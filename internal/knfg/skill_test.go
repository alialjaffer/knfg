package knfg

import (
	"bytes"
	"strings"
	"testing"

	"github.com/alialjaffer/knfg/internal/skill"
)

func TestSkillPrintsMarkdown(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runSkill(&out, &errOut); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != skill.Markdown() {
		t.Fatalf("stdout %q, want the embedded skill", got)
	}
	if !strings.HasPrefix(out.String(), "---\nname: knfg\n") {
		t.Fatalf("stdout does not start with front matter:\n%s", out.String())
	}
	if strings.Contains(out.String(), "Install it where your agent") {
		t.Fatal("install hint leaked into stdout")
	}
	if !strings.Contains(errOut.String(), "SKILL.md") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

// An agent loading the skill needs the front matter to parse, and the name to
// match the directory it is installed in.
func TestSkillFrontMatter(t *testing.T) {
	md := skill.Markdown()
	if !strings.HasPrefix(md, "---\nname: "+skill.Name+"\n") {
		t.Fatalf("front matter name is not %q:\n%s", skill.Name, md[:min(len(md), 80)])
	}
	rest := strings.TrimPrefix(md, "---\nname: "+skill.Name+"\n")
	if !strings.HasPrefix(rest, "description: ") {
		t.Fatalf("no description line:\n%s", rest[:min(len(rest), 80)])
	}
	if !strings.Contains(md, "\n---\n") {
		t.Fatal("front matter is not closed")
	}
}
