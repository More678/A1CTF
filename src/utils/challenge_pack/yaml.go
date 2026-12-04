package challengepack

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
)

// EnvVar 一个环境变量
type EnvVar struct {
	Name  string
	Value string
}

// EnvList 环境变量写成有序列表，每项是单个“变量名: 值”。顺序有意义：$(VAR) 只能引用排在前面的变量
type EnvList []EnvVar

func (e EnvList) MarshalYAML() (any, error) {
	items := make([]*yaml.Node, 0, len(e))
	for _, v := range e {
		items = append(items, &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: v.Name},
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: v.Value},
		}})
	}
	return &yaml.Node{Kind: yaml.SequenceNode, Content: items}, nil
}

func (e *EnvList) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: env must be a list of \"NAME: value\"", node.Line)
	}
	out := make(EnvList, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.MappingNode || len(item.Content) != 2 || item.Content[1].Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: each env item must be a single \"NAME: value\"", item.Line)
		}
		out = append(out, EnvVar{Name: item.Content[0].Value, Value: item.Content[1].Value})
	}
	*e = out
	return nil
}

func envFromK8s(env []corev1.EnvVar) EnvList {
	if len(env) == 0 {
		return nil
	}
	out := make(EnvList, 0, len(env))
	for _, v := range env {
		if v.ValueFrom != nil {
			continue
		}
		out = append(out, EnvVar{Name: v.Name, Value: v.Value})
	}
	return out
}

func (e EnvList) toK8s() []corev1.EnvVar {
	out := make([]corev1.EnvVar, 0, len(e))
	for _, v := range e {
		out = append(out, corev1.EnvVar{Name: v.Name, Value: v.Value})
	}
	return out
}

// fileNamer 在一个目录里分配不重复的文件名：同一个文件只存一份，不同文件重名时加序号后缀
type fileNamer struct {
	dir    string
	byID   map[string]string
	usedBy map[string]string
}

func newFileNamer(dir string) *fileNamer {
	return &fileNamer{dir: dir, byID: map[string]string{}, usedBy: map[string]string{}}
}

// name 返回文件在包内的相对路径，key 相同的文件共用一个名字
func (n *fileNamer) name(key, want string) string {
	if p, ok := n.byID[key]; ok {
		return p
	}
	base := sanitizeFileName(want)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem, ext = base, ""
	}
	candidate := base
	for i := 2; ; i++ {
		if _, used := n.usedBy[strings.ToLower(candidate)]; !used {
			break
		}
		candidate = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
	n.usedBy[strings.ToLower(candidate)] = key
	p := n.dir + "/" + candidate
	n.byID[key] = p
	return p
}

// sanitizeFileName 去掉路径分隔符和 Windows 不允许的字符
func sanitizeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if name == "" {
		return "file"
	}
	return name
}

func sortedStrings(s []string) []string {
	sort.Strings(s)
	return s
}

// sortedKeys map 的键排序后返回
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
