package main

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

func completeStores(root string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		stores, err := listStores(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var out []string
		for _, s := range stores {
			cfg, err := readStoreConfig(s)
			if err != nil {
				continue
			}
			if len(s.Meta.Contexts) > 1 && strings.HasPrefix(s.Name, toComplete) {
				out = append(out, fmt.Sprintf("%s\t%d contexts", s.Name, len(s.Meta.Contexts)))
			}
			for _, c := range s.Meta.Contexts {
				name := s.mergedContextName(c)
				if !strings.HasPrefix(name, toComplete) && !strings.HasPrefix(c, toComplete) {
					continue
				}
				out = append(out, name+"\t"+describeContext(cfg, c))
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

func describeContext(k *kubeconfig, name string) string {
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
