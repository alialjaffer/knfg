package main

import (
	"bytes"
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// kubeconfig keeps the parsed YAML as a node tree. Editing nodes rather than
// typed structs is what lets a source file survive load and merge intact:
// exec plugins, auth-provider blocks, extensions, and unknown keys all ride
// through untouched.
type kubeconfig struct{ root *yaml.Node }

var entityKey = map[string]string{
	"contexts": "context",
	"clusters": "cluster",
	"users":    "user",
}

func parseKubeconfig(b []byte) (*kubeconfig, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, errors.New("empty kubeconfig")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("not a kubeconfig: expected a mapping at the top level")
	}
	if kind := field(root, "kind"); kind != "" && kind != "Config" {
		return nil, fmt.Errorf("not a kubeconfig: kind is %q", kind)
	}
	return &kubeconfig{root: root}, nil
}

func (k *kubeconfig) marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(k.root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (k *kubeconfig) names(section string) []string {
	seq := mappingValue(k.root, section)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(seq.Content))
	for _, item := range seq.Content {
		if name := field(item, "name"); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (k *kubeconfig) entry(section, name string) *yaml.Node {
	seq := mappingValue(k.root, section)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return nil
	}
	for _, item := range seq.Content {
		if field(item, "name") == name {
			return item
		}
	}
	return nil
}

func (k *kubeconfig) body(section, name string) *yaml.Node {
	item := k.entry(section, name)
	if item == nil {
		return nil
	}
	return mappingValue(item, entityKey[section])
}

func (k *kubeconfig) addEntry(section string, item *yaml.Node) error {
	name := field(item, "name")
	if name == "" {
		return fmt.Errorf("%s entry has no name", entityKey[section])
	}
	if k.entry(section, name) != nil {
		return fmt.Errorf("%s %q already exists", entityKey[section], name)
	}
	seq := k.ensureSequence(section)
	seq.Content = append(seq.Content, cloneNode(item))
	return nil
}

func (k *kubeconfig) removeEntry(section, name string) error {
	if entityKey[section] == "" {
		return fmt.Errorf("unknown section %q", section)
	}
	seq := mappingValue(k.root, section)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return fmt.Errorf("no %s", section)
	}
	kept := seq.Content[:0]
	found := false
	for _, item := range seq.Content {
		if field(item, "name") == name {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return fmt.Errorf("%s %q not found", entityKey[section], name)
	}
	seq.Content = kept
	return nil
}

func (k *kubeconfig) renameEntry(section, old, new string) error {
	item := k.entry(section, old)
	if item == nil {
		return fmt.Errorf("%s %q not found", entityKey[section], old)
	}
	if old != new && k.entry(section, new) != nil {
		return fmt.Errorf("%s %q already exists", entityKey[section], new)
	}
	setField(item, "name", new)
	return nil
}

func (k *kubeconfig) currentContext() string {
	return field(k.root, "current-context")
}

func (k *kubeconfig) setCurrentContext(name string) {
	setField(k.root, "current-context", name)
}

func (k *kubeconfig) ensureSequence(key string) *yaml.Node {
	for i := 0; i+1 < len(k.root.Content); i += 2 {
		if k.root.Content[i].Value != key {
			continue
		}
		if v := k.root.Content[i+1]; v.Kind == yaml.SequenceNode {
			return v
		}
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		k.root.Content[i+1] = seq
		return seq
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	k.root.Content = append(k.root.Content, scalar(key), seq)
	return seq
}

func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func field(n *yaml.Node, key string) string {
	v := mappingValue(n, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return v.Value
}

func setField(n *yaml.Node, key, value string) {
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != key {
			continue
		}
		v := n.Content[i+1]
		if v.Kind == yaml.ScalarNode && v.Value == value {
			return
		}
		if v.Kind == yaml.ScalarNode {
			v.Value = value
			v.Tag = "!!str"
			return
		}
		n.Content[i+1] = scalar(value)
		return
	}
	n.Content = append(n.Content, scalar(key), scalar(value))
}

func scalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return cloneNode(n.Alias)
	}
	c := *n
	c.Anchor = ""
	c.Alias = nil
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, child := range n.Content {
		c.Content[i] = cloneNode(child)
	}
	return &c
}
