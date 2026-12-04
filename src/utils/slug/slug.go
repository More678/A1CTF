// Package slug 题库题目标识：只含小写字母、数字和连字符，不以连字符开头或结尾，最长 64 个字符。
// 标识在题库内唯一，用作导出包里的目录名。
package slug

import (
	"fmt"
	"regexp"
	"strings"
)

const MaxLen = 64

var (
	validRegex   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	invalidChars = regexp.MustCompile(`[^a-z0-9]+`)
)

// Valid 标识格式是否正确
func Valid(s string) bool {
	return len(s) <= MaxLen && validRegex.MatchString(s)
}

// Generate 按名称生成标识，名称里没有字母和数字时返回空字符串
func Generate(name string) string {
	s := invalidChars.ReplaceAllString(strings.ToLower(name), "-")
	return truncate(strings.Trim(s, "-"), MaxLen)
}

// Fallback 名称生成不出标识时使用“分类-题目id”
func Fallback(category string, id int64) string {
	return truncate(strings.Trim(invalidChars.ReplaceAllString(strings.ToLower(category), "-"), "-")+fmt.Sprintf("-%d", id), MaxLen)
}

// WithSuffix 加序号后缀（n >= 2），超长时截断前半部分
func WithSuffix(base string, n int) string {
	suffix := fmt.Sprintf("-%d", n)
	return truncate(base, MaxLen-len(suffix)) + suffix
}

// Unique 从 base 开始找一个未被占用的标识：base、base-2、base-3……
func Unique(base string, taken func(string) (bool, error)) (string, error) {
	for n := 1; ; n++ {
		candidate := base
		if n > 1 {
			candidate = WithSuffix(base, n)
		}
		used, err := taken(candidate)
		if err != nil {
			return "", err
		}
		if !used {
			return candidate, nil
		}
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.TrimRight(s, "-")
}
