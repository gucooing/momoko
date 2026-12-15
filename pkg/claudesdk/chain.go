package claudesdk

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// 对话链：记录按 parentUuid 连成树，从最后一条消息往回走到开头就是当前这一支对话；
// 同一次 Agent 回复被拆成几行写时只有一行在链上，把其余几行和对应的工具结果补回来。

// graph 按 uuid 索引的记录（同一 uuid 出现多次时取最后一行，顺序按第一次出现）。
type graph struct {
	nodes map[string]*entry
	order []string
	// pos uuid 最后一次出现的行号
	pos map[string]int
}

func newGraph(entries []*entry) *graph {
	g := &graph{nodes: make(map[string]*entry, len(entries)), pos: make(map[string]int, len(entries))}
	for i, e := range entries {
		if _, ok := g.nodes[e.uuid()]; !ok {
			g.order = append(g.order, e.uuid())
		}
		g.nodes[e.uuid()] = e
		g.pos[e.uuid()] = i
	}
	return g
}

// values 按顺序的全部记录。
func (g *graph) values() []*entry {
	out := make([]*entry, 0, len(g.order))
	for _, u := range g.order {
		if e, ok := g.nodes[u]; ok {
			out = append(out, e)
		}
	}
	return out
}

// up 记录的上一条。
func (g *graph) up(e *entry) *entry {
	if p := e.parent(); p != "" {
		return g.nodes[p]
	}
	return nil
}

// pathTo 从开头走到 leaf 的一支（遇到环就停）。
func (g *graph) pathTo(leaf *entry) []*entry {
	var path []*entry
	seen := map[string]bool{}
	for e := leaf; e != nil && !seen[e.uuid()]; e = g.up(e) {
		seen[e.uuid()] = true
		path = append(path, e)
	}
	slices.Reverse(path)
	return path
}

// childSet 有顺序的一组子记录 uuid。
type childSet struct{ items []string }

func (s *childSet) add(u string) {
	if !slices.Contains(s.items, u) {
		s.items = append(s.items, u)
	}
}

func (s *childSet) remove(u string) {
	if i := slices.Index(s.items, u); i >= 0 {
		s.items = slices.Delete(s.items, i, i+1)
	}
}

// relinkPreserved 压缩时保留了原文的部分接回压缩后的对话：保留的那段接在锚点后面，锚点原来的其他后继改接到保留段末尾。
func (g *graph) relinkPreserved() {
	type segment struct {
		Head   jsString `json:"headUuid"`
		Anchor jsString `json:"anchorUuid"`
		Tail   jsString `json:"tailUuid"`
	}
	type group struct {
		UUIDs  json.RawMessage `json:"uuids"`
		Anchor jsString        `json:"anchorUuid"`
	}
	anchors := map[string]*childSet{}
	for _, e := range g.values() {
		if !e.boundary() {
			continue
		}
		p := preservedOf(e.CompactMetadata)
		var a jsString
		switch {
		case truthy(p.Messages) && jsObject(p.Messages):
			var v group
			_ = json.Unmarshal(p.Messages, &v)
			a = v.Anchor
		case truthy(p.Segment) && jsObject(p.Segment):
			var v segment
			_ = json.Unmarshal(p.Segment, &v)
			a = v.Anchor
		}
		if a.ok {
			anchors[a.s] = &childSet{}
		}
	}
	if len(anchors) == 0 {
		return
	}
	for _, e := range g.values() {
		if s := anchors[e.parent()]; s != nil && e.ParentUUID.ok {
			s.add(e.uuid())
		}
	}
	relink := func(child string, parent jsString) {
		e := g.nodes[child]
		if e == nil {
			return
		}
		if s := anchors[e.parent()]; s != nil && e.ParentUUID.ok {
			s.remove(child)
		}
		if s := anchors[parent.s]; s != nil && parent.ok {
			s.add(child)
		}
		c := *e
		c.ParentUUID = parent
		g.nodes[child] = &c
	}
	childrenOf := func(anchor jsString) []string {
		if s := anchors[anchor.s]; s != nil && anchor.ok {
			return slices.Clone(s.items)
		}
		return nil
	}
	for _, u := range g.order {
		e := g.nodes[u]
		if e == nil || !e.boundary() {
			continue
		}
		p := preservedOf(e.CompactMetadata)
		if truthy(p.Messages) {
			var v group
			var ids []jsString
			if !jsObject(p.Messages) || json.Unmarshal(p.Messages, &v) != nil || !jsArray(v.UUIDs) || json.Unmarshal(v.UUIDs, &ids) != nil || len(ids) == 0 {
				continue
			}
			complete := true
			for _, id := range ids {
				if !id.ok || g.nodes[id.s] == nil {
					complete = false
					break
				}
			}
			if !complete {
				continue
			}
			prev := v.Anchor
			for _, id := range ids {
				relink(id.s, prev)
				prev = id
			}
			for _, c := range childrenOf(v.Anchor) {
				if c != ids[0].s {
					relink(c, prev)
				}
			}
		} else if truthy(p.Segment) {
			var v segment
			if jsObject(p.Segment) {
				_ = json.Unmarshal(p.Segment, &v)
			}
			if v.Head.ok {
				relink(v.Head.s, v.Anchor)
			}
			for _, c := range childrenOf(v.Anchor) {
				if c != v.Head.s || !v.Head.ok {
					relink(c, v.Tail)
				}
			}
		}
	}
}

// onMainLine 可以当主对话末端的记录：不是子 Agent、团队成员、进度记录或分叉说明。
func onMainLine(e *entry) bool {
	return !e.sidechain() && !e.teammate() && !e.is("progress") && !(e.is("attachment") && e.att.Type.str() == "fork_briefing")
}

// mainChain 主对话当前这一支：最后写下的主线末端往回找到的第一条消息就是末尾。
// 返回补全后的链、改接过的记录和末尾那条消息；没有消息时链为空。
func mainChain(entries []*entry) ([]*entry, *graph, *entry) {
	g := newGraph(entries)
	g.relinkPreserved()
	values := g.values()
	parents := map[string]bool{}
	mainParents := map[string]bool{}
	for _, e := range values {
		if p := e.parent(); p != "" {
			parents[p] = true
			if onMainLine(e) {
				mainParents[p] = true
			}
		}
	}
	var ends []*entry
	for _, e := range values {
		if onMainLine(e) && !mainParents[e.uuid()] {
			ends = append(ends, e)
		}
	}
	slices.SortStableFunc(ends, func(a, b *entry) int { return g.pos[b.uuid()] - g.pos[a.uuid()] })
	var leaf *entry
	visited := map[string]bool{}
	for _, end := range ends {
		var walked []string
		seen := map[string]bool{}
		for e := end; e != nil && !visited[e.uuid()] && !seen[e.uuid()]; e = g.up(e) {
			if e.conversational() {
				leaf = e
				break
			}
			seen[e.uuid()] = true
			walked = append(walked, e.uuid())
		}
		if leaf != nil {
			break
		}
		for _, u := range walked {
			visited[u] = true
		}
	}
	if leaf == nil {
		var reached []*entry
		for _, e := range values {
			if parents[e.uuid()] {
				continue
			}
			seen := map[string]bool{}
			for x := e; x != nil && !seen[x.uuid()]; x = g.up(x) {
				seen[x.uuid()] = true
				if x.conversational() {
					reached = append(reached, x)
					break
				}
			}
		}
		if len(reached) == 0 {
			return nil, g, nil
		}
		var mainOnly []*entry
		for _, e := range reached {
			if !e.sidechain() && !e.teammate() && !e.IsMeta.truthy {
				mainOnly = append(mainOnly, e)
			}
		}
		if len(mainOnly) > 0 {
			reached = mainOnly
		}
		leaf = reached[0]
		for _, e := range reached[1:] {
			if g.pos[e.uuid()] > g.pos[leaf.uuid()] {
				leaf = e
			}
		}
	}
	chain := g.pathTo(g.nodes[leaf.uuid()])
	inChain := make(map[string]bool, len(chain))
	for _, e := range chain {
		inChain[e.uuid()] = true
	}
	return spliceSiblings(g, chain, inChain), g, leaf
}

// subagentChain 子 Agent 的对话：从文件里最后一条消息往回走；被取消或因退出中断、而工具结果在别处已有的记录不再补回。
func subagentChain(entries []*entry) []*entry {
	g := newGraph(entries)
	var last *entry
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].conversational() {
			last = entries[i]
			break
		}
	}
	if last == nil {
		return nil
	}
	var chain []*entry
	inChain := map[string]bool{}
	for e := last; e != nil && !inChain[e.uuid()]; e = g.up(e) {
		inChain[e.uuid()] = true
		chain = append(chain, e)
	}
	slices.Reverse(chain)
	answered := map[string]bool{}
	var dropped []*entry
	for _, e := range g.values() {
		if e.ToolDenialKind.str() == "cancelled" || e.InterruptedByShutdown.isTrue {
			dropped = append(dropped, e)
			continue
		}
		for _, id := range e.blockIDs("tool_result", "tool_use_id") {
			answered[id] = true
		}
	}
	for i := len(dropped) - 1; i >= 0; i-- {
		ids := dropped[i].blockIDs("tool_result", "tool_use_id")
		all := len(ids) > 0
		for _, id := range ids {
			all = all && answered[id]
		}
		if all {
			delete(g.nodes, dropped[i].uuid())
		}
		for _, id := range ids {
			answered[id] = true
		}
	}
	return spliceSiblings(g, chain, inChain)
}

// spliceSiblings 把链上 Agent 回复的同 id 兄弟行，以及挂在这些行上的工具结果，插到链上这次回复的最后一行后面。
func spliceSiblings(g *graph, chain []*entry, inChain map[string]bool) []*entry {
	var assistants []*entry
	lastByID := map[string]*entry{}
	for _, e := range chain {
		if e.is("assistant") {
			assistants = append(assistants, e)
			if id := e.messageID(); id != "" {
				lastByID[id] = e
			}
		}
	}
	if len(assistants) == 0 {
		return chain
	}
	values := g.values()
	rowsByID := map[string][]*entry{}
	// toolOwner 发起某个工具调用的那一行；两次不同回复用了同一个调用 id 时为 nil
	toolOwner := map[string]*entry{}
	var results []*entry
	for _, e := range values {
		if id := e.messageID(); id != "" {
			rowsByID[id] = append(rowsByID[id], e)
			for _, tu := range e.blockIDs("tool_use", "id") {
				prev, seen := toolOwner[tu]
				if !seen || prev != nil && prev.messageID() == id {
					toolOwner[tu] = e
				} else {
					toolOwner[tu] = nil
				}
			}
		} else if e.toolResultRow() {
			results = append(results, e)
		}
	}
	attached := map[string][]*entry{}
	attachedSeen := map[string]bool{}
	attach := func(parent string, r *entry) {
		key := parent + "\n" + r.uuid()
		if !attachedSeen[key] {
			attachedSeen[key] = true
			attached[parent] = append(attached[parent], r)
		}
	}
	sameLine := func(a, b *entry) bool {
		return strictEqual(a.IsSidechain.orFalse(), b.IsSidechain.orFalse()) && strictEqual(a.AgentID, b.AgentID)
	}
	for _, r := range results {
		attach(r.parent(), r)
		if src := r.SourceToolAssistantUUID; src.ok && src.s != r.parent() {
			if owner := g.nodes[src.s]; owner != nil && sameLine(r, owner) {
				attach(owner.uuid(), r)
			}
		}
		for _, id := range r.blockIDs("tool_result", "tool_use_id") {
			if owner := toolOwner[id]; owner != nil && sameLine(r, owner) {
				attach(owner.uuid(), r)
			}
		}
	}
	answered := map[string]bool{}
	for _, e := range chain {
		for _, id := range e.blockIDs("tool_result", "tool_use_id") {
			answered[id] = true
		}
	}
	order := map[string]int{}
	for i, u := range g.order {
		order[u] = i
	}
	byTime := func(a, b *entry) int { return strings.Compare(a.Timestamp.str(), b.Timestamp.str()) }
	inserts := map[string][]*entry{}
	done := map[string]bool{}
	total := 0
	for _, a := range assistants {
		id := a.messageID()
		if id == "" || done[id] {
			continue
		}
		done[id] = true
		group := rowsByID[id]
		inGroup := map[string]bool{}
		var siblings []*entry
		for _, e := range group {
			inGroup[e.uuid()] = true
			if !inChain[e.uuid()] {
				siblings = append(siblings, e)
			}
		}
		var direct, other []*entry
		taken := map[string]bool{}
		for _, e := range group {
			for _, r := range attached[e.uuid()] {
				if inChain[r.uuid()] || taken[r.uuid()] {
					continue
				}
				taken[r.uuid()] = true
				if r.ParentUUID.ok && inGroup[r.parent()] {
					direct = append(direct, r)
				} else {
					other = append(other, r)
				}
			}
		}
		if len(other) > 0 {
			have := maps.Clone(answered)
			for _, r := range direct {
				for _, tid := range r.blockIDs("tool_result", "tool_use_id") {
					have[tid] = true
				}
			}
			slices.SortStableFunc(other, func(x, y *entry) int { return order[x.uuid()] - order[y.uuid()] })
			for _, r := range other {
				ids := r.blockIDs("tool_result", "tool_use_id")
				useful := false
				for _, tid := range ids {
					if owner := toolOwner[tid]; !have[tid] && owner != nil && inGroup[owner.uuid()] {
						useful = true
						break
					}
				}
				if !useful {
					continue
				}
				for _, tid := range ids {
					have[tid] = true
				}
				direct = append(direct, r)
			}
		}
		if len(siblings) == 0 && len(direct) == 0 {
			continue
		}
		slices.SortStableFunc(siblings, byTime)
		slices.SortStableFunc(direct, byTime)
		add := append(siblings, direct...)
		for _, e := range add {
			inChain[e.uuid()] = true
		}
		total += len(add)
		inserts[lastByID[id].uuid()] = add
	}
	if total == 0 {
		return chain
	}
	out := make([]*entry, 0, len(chain)+total)
	for _, e := range chain {
		out = append(out, e)
		out = append(out, inserts[e.uuid()]...)
	}
	return out
}

// selfContained 只读文件末尾得到的记录能否代替整个文件：链从最后一次压缩分界开始，分界之后的记录引用的都在这段里。
func selfContained(entries []*entry) bool {
	var boundaries []*entry
	for _, e := range entries {
		if e.boundary() {
			boundaries = append(boundaries, e)
		}
	}
	if len(boundaries) > 0 && boundaries[0] == entries[0] {
		p := preservedOf(boundaries[0].CompactMetadata)
		if !truthy(p.Messages) && !truthy(p.Segment) {
			return true
		}
	}
	if len(boundaries) == 0 {
		return false
	}
	last := boundaries[len(boundaries)-1]
	var group struct {
		UUIDs json.RawMessage `json:"uuids"`
	}
	p := preservedOf(last.CompactMetadata)
	if jsObject(p.Messages) {
		_ = json.Unmarshal(p.Messages, &group)
	}
	if !truthy(group.UUIDs) || !jsArray(group.UUIDs) {
		return false
	}
	var ids []jsString
	_ = json.Unmarshal(group.UUIDs, &ids)
	chain, _, _ := mainChain(entries)
	if len(chain) == 0 || chain[0].uuid() != last.uuid() {
		return false
	}
	all := map[string]bool{}
	for _, e := range entries {
		all[e.uuid()] = true
	}
	after := entries[slices.Index(entries, last):]
	leafSeen := false
	for _, e := range after {
		if e.uuid() == chain[len(chain)-1].uuid() {
			leafSeen = true
		}
		if e.ParentUUID.ok && e.parent() != "" && !all[e.parent()] {
			return false
		}
	}
	if !leafSeen {
		return false
	}
	for _, id := range ids {
		if !id.ok || !all[id.s] {
			return false
		}
	}
	var firstID string
	found := false
	for _, e := range entries {
		if e.is("assistant") && !e.sidechain() && !e.IsVirtual.truthy {
			firstID, found = e.messageID(), true
			break
		}
	}
	if !found || firstID == "" {
		return false
	}
	for _, e := range chain {
		if e.messageID() == firstID {
			return false
		}
	}
	return true
}
