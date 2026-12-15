package claudesdk

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf16"
)

// 会话文件由 JS 写、官方 SDK 用 JS 读，字段的类型并不总是固定的；这里的几个类型按 JS 的规则记下一个 JSON 值，
// 让判断（是不是字符串、真值、严格等于 true）与官方一致，而且字段类型不对时不会让整行解析失败。

// jsString 一个 JSON 值，是字符串时记下内容。
type jsString struct {
	s   string
	ok  bool // 是字符串
	set bool // 出现过（含 null）
}

func (v *jsString) UnmarshalJSON(b []byte) error {
	v.set = true
	if len(b) > 0 && b[0] == '"' {
		if json.Unmarshal(b, &v.s) == nil {
			v.ok = true
		}
	}
	return nil
}

// str 是字符串时的内容，否则为空。
func (v jsString) str() string {
	if v.ok {
		return v.s
	}
	return ""
}

// nonEmpty 是非空字符串。
func (v jsString) nonEmpty() bool { return v.ok && v.s != "" }

// jsFlag 一个 JSON 值在 JS 里的真假。
type jsFlag struct {
	truthy bool
	isTrue bool // 恰好是 true
}

func (v *jsFlag) UnmarshalJSON(b []byte) error {
	v.truthy = truthy(b)
	v.isTrue = string(b) == "true"
	return nil
}

// jsValue 一个 JSON 值，留着做 JS 的严格相等比较。
type jsValue struct {
	raw json.RawMessage
	set bool
}

func (v *jsValue) UnmarshalJSON(b []byte) error {
	v.set = true
	v.raw = append(json.RawMessage(nil), b...)
	return nil
}

// orFalse 按 JS 的 v ?? false 取值。
func (v jsValue) orFalse() jsValue {
	if !v.set || string(v.raw) == "null" {
		return jsValue{raw: json.RawMessage("false"), set: true}
	}
	return v
}

// strictEqual 按 JS 的 === 比较：没有的只等于没有的，对象和数组互不相等。
func strictEqual(a, b jsValue) bool {
	if !a.set || !b.set {
		return a.set == b.set
	}
	var x, y any
	if json.Unmarshal(a.raw, &x) != nil || json.Unmarshal(b.raw, &y) != nil {
		return false
	}
	switch x.(type) {
	case nil, bool, float64, string:
		return x == y
	}
	return false
}

// truthy 一个 JSON 值在 JS 里是不是真值。
func truthy(b []byte) bool {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return false
	}
	switch b[0] {
	case 'n', 'f':
		return false
	case 't', '{', '[':
		return true
	case '"':
		return len(b) > 2
	}
	f, err := strconv.ParseFloat(string(b), 64)
	return err != nil || f != 0
}

// jsObject 一个 JSON 值是不是对象（不含 null 和数组）。
func jsObject(b json.RawMessage) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '{'
}

// jsArray 一个 JSON 值是不是数组。
func jsArray(b json.RawMessage) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && b[0] == '['
}

// jsObjectLike 一个 JSON 值在 JS 里 typeof 是不是 "object" 且不是 null（含数组）。
func jsObjectLike(b json.RawMessage) bool { return jsObject(b) || jsArray(b) }

// jsSpace JS 的 trim 去掉的字符。
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// jsTrim 按 JS 的 String.prototype.trim 去掉首尾空白。
func jsTrim(s string) string { return strings.TrimFunc(s, jsSpace) }

// jsLen 字符串在 JS 里的长度（UTF-16 码元数）。
func jsLen(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// jsPrefix 取前 n 个 UTF-16 码元；截在代理对中间时去掉落单的前一半。
func jsPrefix(s string, n int) string {
	units := utf16.Encode([]rune(s))
	if len(units) <= n {
		return s
	}
	units = units[:n]
	if last := units[n-1]; last >= 0xd800 && last <= 0xdbff {
		units = units[:n-1]
	}
	return string(utf16.Decode(units))
}

// jsonString 把一段 JSON 字符串字面量里的内容（不带引号）按 JSON 解转义；解不出来就原样返回。
func jsonString(raw string) string {
	if !strings.Contains(raw, `\`) {
		return strings.ToValidUTF8(raw, "�")
	}
	var s string
	if json.Unmarshal([]byte(`"`+raw+`"`), &s) != nil {
		return strings.ToValidUTF8(raw, "�")
	}
	return s
}

// jsSlice 按 JS 的 Array.prototype.slice 取一段，start、end 为负时从末尾数。
func jsSlice[T any](s []T, start, end int) []T {
	n := len(s)
	clamp := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	start, end = clamp(start), clamp(end)
	if start >= end {
		return []T{}
	}
	return s[start:end]
}
