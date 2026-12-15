package claudesdk

import (
	"bytes"
	"encoding/json"
	"os"
)

// 会话文件的读取与逐行解析：大文件跳过最后一次（不保留原文的）压缩之前的内容，每行解析成一条记录，
// 顺带数出排队消息被送达的次数。

const (
	// skipThreshold 超过这么大的会话文件才跳过压缩前的内容
	skipThreshold = 5 * 1024 * 1024
	// readChunk 顺序读大文件时每次读的大小
	readChunk = 1024 * 1024
	// boundaryWindow 压缩分界的标记要出现在一行的前这么多字节里才检查
	boundaryWindow = 256
)

var (
	boundaryMark   = []byte(`"compact_boundary"`)
	snapshotPrefix = []byte(`{"type":"attribution-snapshot"`)
	systemPrefix   = []byte(`{"type":"system"`)
)

// transcript 解析好的会话记录。
type transcript struct {
	entries []*entry
	// delivered 排队消息送达的计数（见 deliveryLedger）
	delivered map[string]int
}

// loadTranscript 读会话文件；大文件跳过压缩前的内容。
func loadTranscript(path string, size int64) (*transcript, error) {
	if size > skipThreshold && os.Getenv("CLAUDE_CODE_DISABLE_PRECOMPACT_SKIP") == "" {
		if t := probeTail(path, size); t != nil {
			return t, nil
		}
		buf, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return parseTranscript(buf[lastResetLine(buf, true):], mainKinds), nil
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseTranscript(buf, mainKinds), nil
}

// probeTail 只读文件末尾一段：其中有压缩分界、并且这一段自成一体（对话链从分界开始、要的记录都在里面）时就用它。
func probeTail(path string, size int64) *transcript {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	limit := min(int64(64*1024*1024), size/2)
	tries := 0
	for window := int64(2 * 1024 * 1024); window <= limit && tries < 2; window *= 2 {
		buf := make([]byte, window)
		if n, _ := f.ReadAt(buf, size-window); int64(n) < window {
			return nil
		}
		start := bytes.IndexByte(buf, '\n') + 1
		if start <= 0 || !bytes.Contains(buf[start:], boundaryMark) {
			continue
		}
		tries++
		part := buf[start:]
		t := parseTranscript(part[lastResetLine(part, false):], mainKinds)
		if selfContained(t.entries) {
			return t
		}
	}
	return nil
}

// lastResetLine 最后一条不保留原文的压缩分界所在行的开头；没有时为 0。
// chunked 为真时按顺序分块读文件的规则判断跨块的行：前一块里的部分不短于 30 字节时，只看它是不是以 {"type":"system" 开头。
func lastResetLine(buf []byte, chunked bool) int {
	reset := 0
	for start := 0; start < len(buf); {
		nl := bytes.IndexByte(buf[start:], '\n')
		if nl < 0 {
			break
		}
		nl += start
		line := buf[start:nl]
		carry := 0
		if chunked {
			if c := nl / readChunk * readChunk; c > start {
				carry = c - start
			}
		}
		check := false
		if carry >= len(snapshotPrefix) {
			check = bytes.HasPrefix(line, systemPrefix)
		} else if !bytes.HasPrefix(line, snapshotPrefix) {
			head := line[:min(len(line), boundaryWindow+len(boundaryMark)-1)]
			if i := bytes.Index(head, boundaryMark); i >= 0 && i < boundaryWindow {
				check = true
			}
		}
		if check && plainBoundary(line) {
			reset = start
		}
		start = nl + 1
	}
	return reset
}

// plainBoundary 一行是压缩分界，且压缩时没有保留原文。
func plainBoundary(line []byte) bool {
	var v struct {
		Type            jsString        `json:"type"`
		Subtype         jsString        `json:"subtype"`
		CompactMetadata json.RawMessage `json:"compactMetadata"`
	}
	if !jsObject(line) || json.Unmarshal(line, &v) != nil {
		return false
	}
	if v.Type.str() != "system" || v.Subtype.str() != "compact_boundary" {
		return false
	}
	p := preservedOf(v.CompactMetadata)
	return !truthy(p.Segment) && !truthy(p.Messages)
}

// recordKinds 当记录收下的类型。
type recordKinds map[string]bool

var (
	mainKinds     = recordKinds{"user": true, "assistant": true, "progress": true, "system": true, "attachment": true}
	subagentKinds = recordKinds{"user": true, "assistant": true, "attachment": true}
)

// parseTranscript 逐行解析：收下指定类型、有 uuid 的记录，解析不了的行跳过。
func parseTranscript(buf []byte, kinds recordKinds) *transcript {
	t := &transcript{}
	ledger := newDeliveryLedger()
	for len(buf) > 0 {
		line := buf
		if i := bytes.IndexByte(buf, '\n'); i >= 0 {
			line, buf = buf[:i], buf[i+1:]
		} else {
			buf = nil
		}
		for len(line) > 0 && line[0] <= ' ' {
			line = line[1:]
		}
		if len(line) == 0 {
			continue
		}
		e := decodeEntry(line)
		if e == nil {
			continue
		}
		if e.Type.ok && kinds[e.Type.s] && e.UUID.ok {
			t.entries = append(t.entries, e)
		}
		ledger.observe(e)
	}
	t.delivered = ledger.counts()
	return t
}
