package claudesdk

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// 用户提问的文字：一行用户记录里给人看的那句话（列表里的第一句提问、标题兜底、归档后是否又发过提问都靠它）。

const jsWhitespace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var (
	commandNameRE = regexp.MustCompile(`<command-name>([^\n\r\x{2028}\x{2029}]*?)</command-name>`)
	bashInputRE   = regexp.MustCompile(`(?s)<bash-input>(.*?)</bash-input>`)
	// markupRE 以标签开头（系统注入的内容）或是打断提示
	markupRE = regexp.MustCompile(`^(?:[` + jsWhitespace + `]*<[a-z][\w-]*[` + jsWhitespace + `>]|\[Request interrupted by user[^\]]*\])`)
)

// promptRow 判断提问要用的字段。
type promptRow struct {
	Type             jsString        `json:"type"`
	IsMeta           jsFlag          `json:"isMeta"`
	IsCompactSummary jsFlag          `json:"isCompactSummary"`
	Message          json.RawMessage `json:"message"`
	Entrypoint       jsString        `json:"entrypoint"`
	Origin           json.RawMessage `json:"origin"`
}

// promptOf 一条用户记录里给人看的提问；不是提问（元信息、工具结果、只有命令等）时 ok 为 false。
// 遇到的第一个斜杠命令名记进 fallback，整段都只是命令时用它兜底。
func promptOf(r *promptRow, fallback *string) (string, bool) {
	if r.Type.str() != "user" || r.IsMeta.isTrue || r.IsCompactSummary.isTrue || !truthy(r.Message) {
		return "", false
	}
	var texts []string
	if jsObject(r.Message) {
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.Unmarshal(r.Message, &m)
		var s string
		switch {
		case len(m.Content) > 0 && m.Content[0] == '"':
			_ = json.Unmarshal(m.Content, &s)
			texts = append(texts, s)
		case jsArray(m.Content):
			var blocks []json.RawMessage
			_ = json.Unmarshal(m.Content, &blocks)
			for _, raw := range blocks {
				if !jsObjectLike(raw) {
					continue
				}
				var b struct {
					Type jsString `json:"type"`
					Text jsString `json:"text"`
				}
				_ = json.Unmarshal(raw, &b)
				if b.Type.str() == "tool_result" {
					return "", false
				}
				if b.Type.str() == "text" && b.Text.ok {
					texts = append(texts, b.Text.s)
				}
			}
		}
	}
	for _, t := range texts {
		u := jsTrim(strings.ReplaceAll(expandPasted(t), "\n", " "))
		if u == "" {
			continue
		}
		if m := commandNameRE.FindStringSubmatch(u); m != nil {
			if *fallback == "" {
				*fallback = m[1]
			}
			continue
		}
		if m := bashInputRE.FindStringSubmatch(u); m != nil {
			return "! " + jsTrim(m[1]), true
		}
		if markupRE.MatchString(u) {
			if r.Entrypoint.str() == "claude-vscode" && originKind(r.Origin) == "human" && t == texts[len(texts)-1] && *fallback == "" {
				*fallback = shortPrompt(u)
			}
			continue
		}
		return shortPrompt(u), true
	}
	return "", false
}

// originKind 来源对象的 kind。
func originKind(raw json.RawMessage) string {
	if !jsObject(raw) {
		return ""
	}
	var o struct {
		Kind jsString `json:"kind"`
	}
	_ = json.Unmarshal(raw, &o)
	return o.Kind.str()
}

// shortPrompt 超过 200 个字符的截断加省略号。
func shortPrompt(s string) string {
	if jsLen(s) <= 200 {
		return s
	}
	return jsTrim(jsPrefix(s, 200)) + "…"
}

// expandPasted 把粘贴块（<pasted_content id="xxxx">…</pasted_content id="xxxx">）换成里面的内容。
func expandPasted(s string) string {
	const open = `<pasted_content id="`
	type part struct {
		text  string
		block bool
	}
	var parts []part
	textStart, from := 0, 0
	for {
		o := strings.Index(s[from:], open)
		if o < 0 {
			break
		}
		o += from
		idAt := o + len(open)
		if idAt+4 > len(s) || !lowerHex4(s[idAt:idAt+4]) || !strings.HasPrefix(s[idAt+4:], "\">\n") {
			from = idAt
			continue
		}
		id := s[idAt : idAt+4]
		bodyAt := idAt + 4 + 3
		closeTag := `</pasted_content id="` + id + `">`
		c := strings.Index(s[bodyAt-1:], "\n"+closeTag)
		if c < 0 {
			break
		}
		closeAt := bodyAt - 1 + c + 1
		p := o
		for k := 0; k < 2 && p > textStart && s[p-1] == '\n'; k++ {
			p--
		}
		if p > textStart {
			parts = append(parts, part{text: s[textStart:p]})
		}
		textStart = closeAt + len(closeTag)
		for k := 0; k < 2 && textStart < len(s) && s[textStart] == '\n'; k++ {
			textStart++
		}
		parts = append(parts, part{text: s[bodyAt : closeAt-1], block: true})
		from = textStart
	}
	if textStart < len(s) {
		parts = append(parts, part{text: s[textStart:]})
	}
	if len(parts) == 1 && !parts[0].block {
		return s
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text)
	}
	return b.String()
}

func lowerHex4(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return len(s) == 4
}

// userLine 一行文本是不是用户记录（按原文判断，不解析）。
func userLine(line string) bool {
	return strings.Contains(line, `"type":"user"`) || strings.Contains(line, `"type": "user"`)
}

// metaLine 一行文本是不是元信息记录（按原文判断）。
func metaLine(line string) bool {
	return strings.Contains(line, `"isMeta":true`) || strings.Contains(line, `"isMeta": true`)
}

// firstPrompt 会话开头第一句提问；没有时用遇到的第一个斜杠命令名。
func firstPrompt(head string) string {
	fallback := ""
	for _, line := range strings.Split(head, "\n") {
		if !userLine(line) || strings.Contains(line, `"tool_result"`) || metaLine(line) ||
			strings.Contains(line, `"isCompactSummary":true`) || strings.Contains(line, `"isCompactSummary": true`) {
			continue
		}
		var r promptRow
		if !json.Valid([]byte(line)) || !jsObject([]byte(line)) || json.Unmarshal([]byte(line), &r) != nil {
			continue
		}
		if p, ok := promptOf(&r, &fallback); ok {
			return p
		}
	}
	return fallback
}

// mediaPrompt 开头的提问只发了图片或文档时的标题。
func mediaPrompt(head string) string {
	for _, line := range strings.Split(head, "\n") {
		if !userLine(line) || strings.Contains(line, `"tool_result"`) || metaLine(line) {
			continue
		}
		if strings.Contains(line, `"type":"image"`) || strings.Contains(line, `"type": "image"`) {
			return "Image"
		}
		if strings.Contains(line, `"type":"document"`) || strings.Contains(line, `"type": "document"`) {
			return "Document"
		}
	}
	return ""
}

// crossSessionPrompt 开头是别的会话发来的消息时，消息的正文（按原文截取，不解析）。
func crossSessionPrompt(head string) string {
	for _, line := range strings.Split(head, "\n") {
		if !userLine(line) {
			continue
		}
		if v, ok := crossSessionBody(line); ok && !strings.Contains(line, `"tool_result"`) {
			return cleanTitle(jsonString(v))
		}
	}
	return ""
}

// crossSessionBody 在 JSON 原文里找 <cross-session-message …>\n… 后面的正文（到引号或下一个 \n 为止）。
func crossSessionBody(line string) (string, bool) {
	const tag = "<cross-session-message"
	for from := 0; ; {
		i := strings.Index(line[from:], tag)
		if i < 0 {
			return "", false
		}
		i += from
		from = i + 1
		p := i + len(tag)
		if p < len(line) && isWordByte(line[p]) {
			continue
		}
		gt := strings.IndexByte(line[p:], '>')
		if gt < 0 {
			continue
		}
		p += gt + 1
		n := 0
		for strings.HasPrefix(line[p:], `\n`) {
			p += 2
			n++
		}
		if n == 0 || strings.HasPrefix(line[p:], "</") {
			continue
		}
		q := p
		for q < len(line) {
			c := line[q]
			if c == '"' {
				break
			}
			if c == '\\' {
				if q+1 >= len(line) || line[q+1] == 'n' {
					break
				}
				q += 2
				continue
			}
			q++
		}
		if q > len(line) {
			q = len(line)
		}
		if q > p {
			return line[p:q], true
		}
	}
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// cleanTitle 标题清理：去首尾空白，最多 200 个字符，控制字符和格式字符换成空格（夹在非英文字符间的连字符号保留）。
func cleanTitle(s string) string {
	rs := []rune(jsTrim(s))
	if len(rs) > 200 {
		rs = rs[:200]
	}
	var b strings.Builder
	for i := 0; i < len(rs); {
		if !invisible(rs[i]) {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j := i
		for j < len(rs) && invisible(rs[j]) {
			j++
		}
		run := rs[i:j]
		keep := rune(0)
		allFormat := true
		for _, r := range run {
			if !unicode.Is(unicode.Cf, r) {
				allFormat = false
				break
			}
			if keep == 0 && (r == 0x200c || r == 0x200d) {
				keep = r
			}
		}
		if allFormat && keep != 0 && (i > 0 && wideRune(rs[i-1]) || j < len(rs) && wideRune(rs[j])) {
			b.WriteRune(keep)
		} else {
			b.WriteByte(' ')
		}
		i = j
	}
	return jsTrim(b.String())
}

// invisible 控制字符、格式字符和行段分隔符。
func invisible(r rune) bool {
	return unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || r == 0x2028 || r == 0x2029
}

// wideRune 非 ASCII 且不是空白。
func wideRune(r rune) bool { return r > 0x7f && !jsSpace(r) }

// promptSentAfter 文本里是否有晚于 atMs 的人发的提问。
func promptSentAfter(text string, atMs int64) bool {
	for _, line := range strings.Split(text, "\n") {
		if !(strings.Contains(line, `"user"`) || strings.Contains(line, `"queued_command"`)) || strings.Contains(line, `"tool_result"`) {
			continue
		}
		if ms, ok := humanPromptTime([]byte(line)); ok && ms > atMs {
			return true
		}
	}
	return false
}

// humanPromptTime 一行是人发的提问（用户记录或排队的命令）时它的时间。
func humanPromptTime(line []byte) (int64, bool) {
	if !json.Valid(line) || !jsObject(line) {
		return 0, false
	}
	var r struct {
		Type       jsString        `json:"type"`
		Timestamp  *jsString       `json:"timestamp"`
		Message    json.RawMessage `json:"message"`
		Origin     json.RawMessage `json:"origin"`
		Attachment json.RawMessage `json:"attachment"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &r) != nil || json.Unmarshal(line, &fields) != nil || r.Timestamp == nil || !r.Timestamp.ok {
		return 0, false
	}
	var content, origin json.RawMessage
	switch r.Type.str() {
	case "user":
		for _, k := range []string{"isCompactSummary", "isSidechain", "isVirtual", "isVisibleInTranscriptOnly", "isMeta", "textNotTyped", "handedOff", "queueSkipAttachments"} {
			if v, has := fields[k]; has && string(v) != "false" {
				return 0, false
			}
		}
		for _, k := range []string{"persist", "wakeupSource", "scheduledTaskId"} {
			if _, has := fields[k]; has {
				return 0, false
			}
		}
		if v, has := fields["toolUseResult"]; has && string(v) != "null" {
			return 0, false
		}
		if v, has := fields["promptSource"]; has && (len(v) == 0 || v[0] != '"') {
			return 0, false
		}
		if v, has := fields["turnOrigin"]; has && string(v) != `"human"` && string(v) != `"sdk"` && string(v) != `"unknown"` {
			return 0, false
		}
		if !jsObject(r.Message) {
			return 0, false
		}
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.Unmarshal(r.Message, &m)
		content, origin = m.Content, r.Origin
		if _, has := fields["origin"]; has && !validOrigin(origin) {
			return 0, false
		}
	case "attachment":
		if v, has := fields["isSidechain"]; has && string(v) != "false" {
			return 0, false
		}
		if !jsObject(r.Attachment) {
			return 0, false
		}
		var a map[string]json.RawMessage
		_ = json.Unmarshal(r.Attachment, &a)
		if string(a["type"]) != `"queued_command"` {
			return 0, false
		}
		if v, has := a["isMeta"]; has && string(v) != "false" {
			return 0, false
		}
		if v, has := a["commandMode"]; has && string(v) != `"prompt"` && string(v) != `"bash"` {
			return 0, false
		}
		if _, has := a["origin"]; has && !validOrigin(a["origin"]) {
			return 0, false
		}
		content, origin = a["prompt"], a["origin"]
	default:
		return 0, false
	}
	hasOrigin := len(origin) > 0
	if hasOrigin && originKind(origin) != "human" {
		return 0, false
	}
	type block struct {
		Type jsString `json:"type"`
		Text jsString `json:"text"`
	}
	var blocks []block
	if len(content) > 0 && content[0] == '"' {
		var s string
		_ = json.Unmarshal(content, &s)
		blocks = []block{{Type: jsString{s: "text", ok: true}, Text: jsString{s: s, ok: true}}}
	} else if jsArray(content) {
		var raws []json.RawMessage
		_ = json.Unmarshal(content, &raws)
		for _, raw := range raws {
			var b block
			if !jsObject(raw) || json.Unmarshal(raw, &b) != nil || !b.Type.ok {
				blocks = nil
				break
			}
			blocks = append(blocks, b)
		}
	}
	texts := make([]string, len(blocks))
	media := false
	for i, b := range blocks {
		switch b.Type.str() {
		case "tool_result":
			return 0, false
		case "image", "document":
			media = true
		}
		if b.Text.ok {
			texts[i] = strings.TrimLeftFunc(b.Text.s, jsSpace)
		}
	}
	var counts bool
	if hasOrigin {
		some, cmd := false, false
		for _, t := range texts {
			some = some || t != ""
			cmd = cmd || strings.HasPrefix(t, "<command-name>")
		}
		counts = some && !cmd
	} else {
		fallback := ""
		msg, _ := json.Marshal(map[string]json.RawMessage{"content": content})
		_, ok := promptOf(&promptRow{Type: jsString{s: "user", ok: true}, Message: msg}, &fallback)
		counts = ok
		for _, t := range texts {
			counts = counts || strings.HasPrefix(t, "<command-message>")
		}
	}
	if !(counts || media) {
		return 0, false
	}
	return parseJSDate(r.Timestamp.s)
}

// validOrigin 来源是带字符串 kind 的对象。
func validOrigin(raw json.RawMessage) bool {
	if !jsObject(raw) {
		return false
	}
	var o struct {
		Kind jsString `json:"kind"`
	}
	return json.Unmarshal(raw, &o) == nil && o.Kind.ok
}
