package utils

import (
	"fmt"
	"strings"
)

// ColumnMax 普通字符串列（varchar(255)）最多能存的字符数。
const ColumnMax = 255

// TruncateRunes 截到最多 n 个字符（按 Unicode 字符算，不会截出半个字）。
// 客户端传来的 User-Agent、设备名之类写库前用它，超长不能让整个请求失败。
func TruncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

func UniqueNonEmpty(ids []string, exclude string) []string {
	seen := make(map[string]struct{}, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || id == exclude {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func PrivacyString(str string) string {
	if len(str) <= 10 {
		return "******"
	}
	return fmt.Sprintf("%s*******%s", str[:6], str[len(str)-3:])
}
