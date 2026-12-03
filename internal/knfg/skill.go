package knfg

import (
	"fmt"
	"io"

	"github.com/alialjaffer/knfg/internal/skill"
)

// runSkill prints the embedded skill on stdout and the install hint on stderr,
// so `knfg skill > SKILL.md` writes markdown and nothing else.
func runSkill(out, errOut io.Writer) error {
	fmt.Fprint(out, skill.Markdown())
	fmt.Fprintf(errOut, `The skill is on stdout. Install it where your agent reads skills:

  mkdir -p ~/.claude/skills/%[1]s
  knfg skill > ~/.claude/skills/%[1]s/SKILL.md

Pi and other agents read ~/.agents/skills/%[1]s/SKILL.md.
Or ask an agent to do it: "run knfg skill and save the output to your skills directory".
`, skill.Name)
	return nil
}
