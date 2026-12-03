package knfg

import (
	"fmt"
	"strings"
)

type target struct {
	Store   string
	Context string
	Name    string
}

// resolve stops at the first hit, in the spec's order of precedence.
func resolve(stores []store, current, arg string) (target, error) {
	if arg == "" {
		return target{}, fmt.Errorf("no store given")
	}

	if name, ctx, ok := strings.Cut(arg, ":"); ok {
		for _, s := range stores {
			if s.Name != name {
				continue
			}
			if contains(s.Meta.Contexts, ctx) {
				return target{Store: s.Name, Context: ctx, Name: s.mergedContextName(ctx)}, nil
			}
			return target{}, fmt.Errorf("%s has no context %q (has %s)", name, ctx, strings.Join(s.Meta.Contexts, ", "))
		}
		return target{}, unknown(arg, stores)
	}

	for _, s := range stores {
		if s.Name != arg {
			continue
		}
		if len(s.Meta.Contexts) == 1 {
			return target{Store: s.Name, Context: s.Meta.Contexts[0], Name: s.mergedContextName(s.Meta.Contexts[0])}, nil
		}
		if name, ctx, ok := strings.Cut(current, ":"); ok && name == s.Name && contains(s.Meta.Contexts, ctx) {
			return target{Store: s.Name, Context: ctx, Name: s.mergedContextName(ctx)}, nil
		}
		if contains(s.Meta.Contexts, s.Meta.Default) {
			return target{Store: s.Name, Context: s.Meta.Default, Name: s.mergedContextName(s.Meta.Default)}, nil
		}
		return target{}, fmt.Errorf("%s has %d contexts: %s. Pick one as %s:<context>",
			s.Name, len(s.Meta.Contexts), strings.Join(s.Meta.Contexts, ", "), s.Name)
	}

	var hits []target
	for _, s := range stores {
		if contains(s.Meta.Contexts, arg) {
			hits = append(hits, target{Store: s.Name, Context: arg, Name: s.mergedContextName(arg)})
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return target{}, unknown(arg, stores)
	default:
		names := make([]string, len(hits))
		for i, h := range hits {
			names[i] = h.Name
		}
		return target{}, fmt.Errorf("context %q exists in several stores, pick one: %s", arg, strings.Join(names, ", "))
	}
}

func unknown(arg string, stores []store) error {
	if got := suggestions(stores, arg); len(got) > 0 {
		return fmt.Errorf("no store or context named %q. Did you mean: %s", arg, strings.Join(got, ", "))
	}
	if len(stores) == 0 {
		return fmt.Errorf("no stores loaded. Run: knfg load <kubeconfig> -n <name>")
	}
	names := make([]string, len(stores))
	for i, s := range stores {
		names[i] = s.Name
	}
	return fmt.Errorf("no store or context named %q (stores: %s)", arg, strings.Join(names, ", "))
}

func suggestions(stores []store, arg string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if len(out) < 5 && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if arg == "" {
		return nil
	}
	for _, s := range stores {
		if strings.Contains(strings.ToLower(s.Name), strings.ToLower(arg)) {
			add(s.Name)
		}
	}
	for _, s := range stores {
		for _, c := range s.Meta.Contexts {
			if strings.Contains(strings.ToLower(c), strings.ToLower(arg)) {
				add(s.mergedContextName(c))
			}
		}
	}
	return out
}
