package knfg

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// One kind of thing per prefix: empty is the commands' territory, a plain prefix
// is store names, and only a colon opens a store's contexts.
func completeStores(root string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 || toComplete == "" {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		stores, err := listStores(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		contexts := strings.Contains(toComplete, ":")
		var out []string
		for _, s := range stores {
			cfg, err := readStoreConfig(s)
			if err != nil {
				continue
			}
			if !contexts {
				if strings.HasPrefix(s.Name, toComplete) {
					out = append(out, s.Name+"\tstore: "+storeDetail(cfg, s))
				}
				continue
			}
			for _, c := range s.Meta.Contexts {
				if name := s.mergedContextName(c); strings.HasPrefix(name, toComplete) {
					out = append(out, name+"\tcontext: "+contextDetail(cfg, c))
				}
			}
		}
		sort.Strings(out)
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeStoreNames(root string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		stores, err := listStores(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var out []string
		for _, s := range stores {
			if strings.HasPrefix(s.Name, toComplete) {
				out = append(out, s.Name)
			}
		}
		sort.Strings(out)
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func storeDetail(k *kubeconfig, s store) string {
	if len(s.Meta.Contexts) == 1 {
		return contextDetail(k, s.Meta.Contexts[0])
	}
	return fmt.Sprintf("%d contexts", len(s.Meta.Contexts))
}

func contextDetail(k *kubeconfig, name string) string {
	body := k.body("contexts", name)
	parts := []string{}
	if ns := field(body, "namespace"); ns != "" {
		parts = append(parts, ns)
	}
	if cluster := k.body("clusters", field(body, "cluster")); cluster != nil {
		if host := serverHost(field(cluster, "server")); host != "" {
			parts = append(parts, host)
		}
	}
	if len(parts) == 0 {
		return "no namespace or server"
	}
	return strings.Join(parts, " ")
}

func serverHost(server string) string {
	if server == "" {
		return ""
	}
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}
