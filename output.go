package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type lsContext struct {
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Namespace string `json:"namespace"`
	Server    string `json:"server"`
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

func renderTable(w io.Writer, rows []lsRow, all, paint bool) {
	if len(rows) == 0 {
		fmt.Fprint(w, "no stores loaded\nrun: knfg load <kubeconfig> -n <name>\n")
		return
	}

	nameWidth := 0
	midWidth := 0
	for _, r := range rows {
		nameWidth = max(nameWidth, len(r.Name))
		if all {
			continue
		}
		midWidth = max(midWidth, len(summary(r)), len(activeContextName(r)))
	}
	nameWidth += 3
	midWidth += 3

	for _, r := range rows {
		marker := "  "
		if r.Active {
			marker = "* "
		}
		if paint && r.Active {
			marker = "\x1b[32m*\x1b[0m "
		}
		if all {
			fmt.Fprintln(w, strings.TrimRight(marker+r.Name, " "))
			for _, c := range r.Contexts {
				cm := "  "
				if c.Active {
					cm = "* "
				}
				fmt.Fprintf(w, "  %s%s\n", cm, contextLine(c))
			}
			continue
		}
		line := marker + pad(r.Name, nameWidth) + pad(summary(r), midWidth)
		if ns := r.namespace(); ns != "" {
			line += "ns " + ns
		}
		fmt.Fprintln(w, strings.TrimRight(line, " "))
	}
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

func (r lsRow) namespace() string {
	for _, c := range r.Contexts {
		if c.Active {
			return c.Namespace
		}
	}
	return ""
}

func contextLine(c lsContext) string {
	line := c.Name
	if c.Namespace != "" {
		line = pad(line, len(line)+3) + "ns " + c.Namespace
	}
	return line
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s + " "
	}
	return s + strings.Repeat(" ", width-len(s))
}

func (a *app) runLs(stores []store, all, asJSON bool) error {
	rows, err := buildRows(stores, activeContext(a.root))
	if err != nil {
		return err
	}
	if asJSON {
		return renderJSON(a.out, rows)
	}
	renderTable(a.out, rows, all, a.isTTY && os.Getenv("NO_COLOR") == "")
	return nil
}
