package claudesdk

import (
	"slices"
	"strings"
)

// GetSessionMessages：读一个会话当前这一支对话里的用户和 Agent 消息（可选带上系统消息），按时间先后。

// GetSessionMessages 读会话的消息；会话不存在时为空。
func GetSessionMessages(sessionID string, opts GetSessionMessagesOptions) ([]SessionMessage, error) {
	out := []SessionMessage{}
	if !validSessionID(sessionID) {
		return out, nil
	}
	f := findSession(sessionID, opts.Dir)
	if f == nil {
		return out, nil
	}
	t, err := loadTranscript(f.path, f.size)
	if err != nil {
		return out, nil
	}
	chain, g, leaf := mainChain(t.entries)
	trailing := trailingQueued(t.entries, g, chain, leaf)
	rows := append(slices.Clone(chain), trailing...)
	trailingIDs := make(map[string]bool, len(trailing))
	for _, e := range trailing {
		trailingIDs[e.uuid()] = true
	}
	for _, e := range settleRows(rows, false, trailingIDs, t.delivered) {
		if visible(e, opts.IncludeSystemMessages) {
			out = append(out, toMessage(e, nil, nil))
		}
	}
	return page(out, opts.Limit, opts.Offset), nil
}

// trailingQueued 挂在最后一条消息之后、还没轮到回复的排队消息（按时间先后）；通向别的分支的不算。
func trailingQueued(entries []*entry, g *graph, chain []*entry, leaf *entry) []*entry {
	if leaf == nil {
		return nil
	}
	children := map[string][]*entry{}
	for _, e := range entries {
		if e.conversational() {
			continue
		}
		keys := []string{e.parent()}
		if r := g.nodes[e.uuid()]; r != nil && r.parent() != e.parent() {
			keys = append(keys, r.parent())
		}
		for _, k := range keys {
			if k != "" {
				children[k] = append(children[k], e)
			}
		}
	}
	seen := make(map[string]bool, len(chain))
	for _, e := range chain {
		seen[e.uuid()] = true
	}
	latest := map[string]*entry{}
	for _, e := range entries {
		latest[e.uuid()] = e
	}
	// offBranch 通向链外消息的记录
	offBranch := map[string]bool{}
	for _, e := range entries {
		if !e.conversational() || e.sidechain() || e.teammate() || seen[e.uuid()] {
			continue
		}
		for p := latest[e.parent()]; p != nil && !seen[p.uuid()] && !offBranch[p.uuid()]; p = latest[p.parent()] {
			offBranch[p.uuid()] = true
		}
	}
	var found []*entry
	stack := []*entry{leaf}
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if e != leaf {
			if seen[e.uuid()] {
				continue
			}
			seen[e.uuid()] = true
			if e.queuedCommand() && !offBranch[e.uuid()] {
				found = append(found, e)
			}
		}
		kids := children[e.uuid()]
		if len(kids) > 1 {
			kids = slices.Clone(kids)
			slices.SortStableFunc(kids, func(a, b *entry) int { return strings.Compare(a.Timestamp.str(), b.Timestamp.str()) })
		}
		for i := len(kids) - 1; i >= 0; i-- {
			if !seen[kids[i].uuid()] {
				stack = append(stack, kids[i])
			}
		}
	}
	return found
}

// visible 是否显示：用户和 Agent 消息（可选系统消息），去掉元信息、子 Agent、团队成员的和只为结束安静回合的空回复。
func visible(e *entry, withSystem bool) bool {
	if !e.conversational() && !(e.is("system") && withSystem) {
		return false
	}
	if quietClose(e) {
		return false
	}
	if e.IsMeta.truthy && !extraOrigin(e.Origin) {
		return false
	}
	return !e.sidechain() && !e.teammate()
}

// quietClose 结束安静回合的那条 Agent 消息（内容为空或只有“不用回复”）。
func quietClose(e *entry) bool {
	if !e.is("assistant") || !e.ClosesQuietTurn.isTrue || !jsObject(e.Message) || !e.msg.hasContent || !e.msg.isArray || len(e.msg.blocks) != 1 {
		return false
	}
	b := e.msg.blocks[0]
	return b.object && b.Type.str() == "text" && b.Text.ok && (b.Text.s == "" || b.Text.s == "No response requested.")
}
