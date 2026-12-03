package knfg

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	contextHead  = 6
	contextTail  = 6
	contextWidth = contextHead + contextTail + 3
)

type lsContext struct {
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Namespace string `json:"namespace"`
	Server    string `json:"server"`
	Identity  string `json:"identity"`
	Role      string `json:"role"`
}

type lsRow struct {
	Name     string      `json:"name"`
	Active   bool        `json:"active"`
	Source   string      `json:"source"`
	Contexts []lsContext `json:"contexts"`
}

func buildRows(stores []store, active string) ([]lsRow, error) {
	rows := make([]lsRow, 0, len(stores))
	for _, s := range stores {
		row := lsRow{Name: s.Name, Source: s.Meta.Source, Contexts: []lsContext{}}
		var cfg *kubeconfig
		if c, err := readStoreConfig(s); err == nil {
			cfg = c
		}
		for _, name := range s.Meta.Contexts {
			c := lsContext{Name: name}
			if cfg != nil {
				body := cfg.body("contexts", name)
				c.Namespace = field(body, "namespace")
				if cluster := cfg.body("clusters", field(body, "cluster")); cluster != nil {
					c.Server = field(cluster, "server")
				}
				id := identOf(cfg, name)
				c.Identity = id.Who
				c.Role = id.Role
			}
			if s.mergedContextName(name) == active {
				c.Active = true
				row.Active = true
			}
			row.Contexts = append(row.Contexts, c)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type lsLine struct {
	marker, name, context, role, namespace string
}

func renderTable(w io.Writer, rows []lsRow, all, wide, paint bool) {
	if len(rows) == 0 {
		fmt.Fprint(w, "no stores loaded\nrun: knfg load <kubeconfig> -n <name>\n")
		return
	}

	var lines []lsLine
	for _, r := range rows {
		marker := "  "
		if r.Active {
			marker = "* "
		}
		if all {
			lines = append(lines, lsLine{marker: marker, name: r.Name})
			for _, c := range r.Contexts {
				cm := "  "
				if c.Active {
					cm = "* "
				}
				lines = append(lines, lsLine{
					marker:    "  " + cm,
					name:      "",
					context:   shift(c.Name, wide),
					role:      c.Role,
					namespace: c.Namespace,
				})
			}
			continue
		}
		lines = append(lines, lsLine{
			marker:    marker,
			name:      r.Name,
			context:   shift(summary(r), wide),
			role:      shownRole(r),
			namespace: r.namespace(),
		})
	}

	nameWidth, ctxWidth, roleWidth := 0, 0, 0
	for _, l := range lines {
		nameWidth = max(nameWidth, len(l.name))
		ctxWidth = max(ctxWidth, len(l.context))
		roleWidth = max(roleWidth, len(l.role))
	}

	for _, l := range lines {
		line := l.marker
		if l.name != "" {
			line += pad(l.name, nameWidth+3)
		}
		line += pad(l.context, ctxWidth+3)
		if roleWidth > 0 {
			line += pad(l.role, roleWidth+3)
		}
		if l.namespace != "" {
			line += "ns " + l.namespace
		}
		if paint && l.marker == "* " {
			line = "\x1b[32m*\x1b[0m " + strings.TrimPrefix(line, "* ")
		}
		fmt.Fprintln(w, strings.TrimRight(line, " "))
	}
}

// Six characters each end: enough to tell two generated names apart, small
// enough to leave the role column in view on a narrow terminal.
func shift(s string, wide bool) string {
	if wide || len(s) <= contextWidth {
		return s
	}
	return s[:contextHead] + "..." + s[len(s)-contextTail:]
}

func renderJSON(w io.Writer, rows []lsRow) error {
	b, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}

func summary(r lsRow) string {
	if name := activeContextName(r); name != "" {
		return name
	}
	if len(r.Contexts) == 1 {
		if r.Contexts[0].Name == r.Name {
			return "1 context"
		}
		return r.Contexts[0].Name
	}
	return fmt.Sprintf("%d contexts", len(r.Contexts))
}

func activeContextName(r lsRow) string {
	for _, c := range r.Contexts {
		if c.Active {
			return c.Name
		}
	}
	return ""
}

func shownRole(r lsRow) string {
	if name := activeContextName(r); name != "" {
		for _, c := range r.Contexts {
			if c.Name == name {
				return c.Role
			}
		}
	}
	if len(r.Contexts) == 1 {
		return r.Contexts[0].Role
	}
	return ""
}

func (r lsRow) namespace() string {
	for _, c := range r.Contexts {
		if c.Active {
			return c.Namespace
		}
	}
	return ""
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s + " "
	}
	return s + strings.Repeat(" ", width-len(s))
}

func (a *app) runLs(stores []store, filter []string, all, asJSON, wide bool) error {
	rows, err := buildRows(stores, activeContext(a.root))
	if err != nil {
		return err
	}
	if len(filter) > 0 {
		var selected []lsRow
		seen := map[string]bool{}
		for _, want := range filter {
			found := false
			for _, r := range rows {
				if r.Name != want {
					continue
				}
				found = true
				if !seen[r.Name] {
					seen[r.Name] = true
					selected = append(selected, r)
				}
				break
			}
			if !found {
				if got := suggestions(stores, want); len(got) > 0 {
					return fmt.Errorf("no store named %s. Did you mean: %s", want, strings.Join(got, ", "))
				}
				return fmt.Errorf("no store named %s", want)
			}
		}
		rows = selected
		if !asJSON {
			all = true
		}
	}
	if asJSON {
		return renderJSON(a.out, rows)
	}
	renderTable(a.out, rows, all, wide, a.isTTY && os.Getenv("NO_COLOR") == "")
	return nil
}
