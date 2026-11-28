package main

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
)

func (a *app) runPick() error {
	if !a.ttyIn {
		return fmt.Errorf("knfg pick needs a terminal; use knfg ls and knfg <store>")
	}
	stores, err := listStores(a.root)
	if err != nil {
		return err
	}
	active := activeContext(a.root)

	type entry struct{ name string }
	var entries []entry
	for _, s := range stores {
		for _, c := range s.Meta.Contexts {
			entries = append(entries, entry{name: s.mergedContextName(c)})
		}
	}
	if len(entries) == 0 {
		return fmt.Errorf("no stores loaded; run: knfg load <kubeconfig> -n <name>")
	}

	for i, e := range entries {
		marker := "  "
		if e.name == active {
			marker = "* "
		}
		fmt.Fprintf(a.out, "%2d) %s%s\n", i+1, marker, e.name)
	}
	fmt.Fprintf(a.out, "activate which? [1-%d, q to quit] ", len(entries))

	line, _ := bufio.NewReader(a.in).ReadString('\n')
	answer := strings.TrimSpace(line)
	if answer == "" || strings.EqualFold(answer, "q") {
		return nil
	}
	n, convErr := strconv.Atoi(answer)
	if convErr != nil || n < 1 || n > len(entries) {
		return fmt.Errorf("no such choice: %q", answer)
	}
	if _, err := rebuild(a.root, entries[n-1].name); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "now active: %s\n", entries[n-1].name)
	return nil
}
