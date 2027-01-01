package transfer

import (
	"bytes"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	"proxy_dispatcher/internal/settings"
)

// 这些配置取决于所在的电脑和网络，导出时去掉，导入时保留那台电脑原来的。
var computerKeys = []string{"listen_port", "web_port", "data_dir", "interface_name", "direct_dns", "core"}

const (
	sourcesKey = "sources"
	nameKey    = "name"
	pathKey    = "path"
	launchKey  = "launch"
)

// Portable 返回配置文件里能在其他电脑上使用的部分，注释保留。
func Portable(content []byte) (string, error) {
	root, err := parse(content)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(descendants(root), func(node *yaml.Node) bool { return node.Kind == yaml.AliasNode }) {
		// 引用可能指向要去掉的内容，先换成实际的值
		if root, err = expand(root); err != nil {
			return "", err
		}
	}
	remove(root, computerKeys...)
	for _, source := range sourcesOf(root) {
		remove(source, launchKey)
		if path := find(source, pathKey); path != nil {
			path.SetString("")
		}
	}
	return render(root)
}

// Localize 把导入的配置变成这台电脑能用的。former 是这台电脑原来的配置文件，nodePath 返回来源的订阅文件放在哪里。
//
// 启动其他程序的命令只使用这台电脑原来的：文件可能来自别人，不能让它决定运行什么。
func Localize(imported string, former []byte, nodePath func(source string) string) (string, error) {
	root, err := parse([]byte(imported))
	if err != nil {
		return "", settings.ProblemTransferInvalid
	}
	original, err := parse(former)
	if err != nil {
		return "", fmt.Errorf("the present configuration file: %w", err)
	}
	remove(root, computerKeys...)
	var kept []*yaml.Node
	for i := 0; i+1 < len(original.Content); i += 2 {
		if slices.Contains(computerKeys, original.Content[i].Value) {
			kept = append(kept, original.Content[i], original.Content[i+1])
		}
	}
	root.Content = append(kept, root.Content...)
	formerSources := sourcesOf(original)
	for _, source := range sourcesOf(root) {
		name := nameOf(source)
		if path := find(source, pathKey); path != nil {
			path.SetString(nodePath(name))
		}
		remove(source, launchKey)
		index := slices.IndexFunc(formerSources, func(candidate *yaml.Node) bool { return nameOf(candidate) == name })
		if index < 0 {
			continue
		}
		if launch := find(formerSources[index], launchKey); launch != nil {
			source.Content = append(source.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: launchKey}, launch)
		}
	}
	return render(root)
}

// parse 返回最外层的映射，没有内容时返回空的。
func parse(content []byte) (*yaml.Node, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("parse the configuration file: %w", err)
	}
	if document.Kind == 0 {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	root := document.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the configuration file is not a mapping")
	}
	return root, nil
}

func expand(root *yaml.Node) (*yaml.Node, error) {
	var values map[string]any
	if err := root.Decode(&values); err != nil {
		return nil, fmt.Errorf("expand the configuration file: %w", err)
	}
	var expanded yaml.Node
	if err := expanded.Encode(values); err != nil {
		return nil, fmt.Errorf("expand the configuration file: %w", err)
	}
	return &expanded, nil
}

func render(root *yaml.Node) (string, error) {
	if len(root.Content) == 0 {
		return "", nil
	}
	var content bytes.Buffer
	encoder := yaml.NewEncoder(&content)
	encoder.SetIndent(2)
	if err := encoder.Encode(root); err != nil {
		return "", fmt.Errorf("write the configuration file: %w", err)
	}
	return content.String(), nil
}

func descendants(node *yaml.Node) []*yaml.Node {
	nodes := []*yaml.Node{node}
	for _, child := range node.Content {
		nodes = append(nodes, descendants(child)...)
	}
	return nodes
}

func sourcesOf(root *yaml.Node) []*yaml.Node {
	list := find(root, sourcesKey)
	if list == nil {
		return nil
	}
	return list.Content
}

func nameOf(source *yaml.Node) string {
	name := find(source, nameKey)
	if name == nil {
		return ""
	}
	return name.Value
}

func find(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func remove(mapping *yaml.Node, keys ...string) {
	var remaining []*yaml.Node
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if !slices.Contains(keys, mapping.Content[i].Value) {
			remaining = append(remaining, mapping.Content[i], mapping.Content[i+1])
		}
	}
	mapping.Content = remaining
}
