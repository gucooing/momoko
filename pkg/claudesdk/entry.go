package claudesdk

import "encoding/json"

// 一条记录：会话文件里有 uuid 的一行（用户、Agent、系统消息，附件，进度），只解出判断要用的字段，消息原文留着原样输出；
// 字段按 JS 的规则判断（见 jsvalue.go），类型不对也不会让整行作废。

// entry 会话文件里一条有 uuid 的记录（只解出用到的字段，消息原文留着输出）。
type entry struct {
	Type                      jsString        `json:"type"`
	Subtype                   jsString        `json:"subtype"`
	UUID                      jsString        `json:"uuid"`
	ParentUUID                jsString        `json:"parentUuid"`
	SessionID                 jsString        `json:"sessionId"`
	Timestamp                 jsString        `json:"timestamp"`
	IsSidechain               jsValue         `json:"isSidechain"`
	IsMeta                    jsFlag          `json:"isMeta"`
	IsCompactSummary          jsFlag          `json:"isCompactSummary"`
	IsVisibleInTranscriptOnly jsFlag          `json:"isVisibleInTranscriptOnly"`
	IsVirtual                 jsFlag          `json:"isVirtual"`
	TeamName                  jsValue         `json:"teamName"`
	AgentID                   jsValue         `json:"agentId"`
	SourceToolAssistantUUID   jsString        `json:"sourceToolAssistantUUID"`
	PromptSource              jsValue         `json:"promptSource"`
	Message                   json.RawMessage `json:"message"`
	Attachment                json.RawMessage `json:"attachment"`
	Origin                    json.RawMessage `json:"origin"`
	CompactMetadata           json.RawMessage `json:"compactMetadata"`
	ClosesQuietTurn           jsFlag          `json:"closesQuietTurn"`
	InterruptedByShutdown     jsFlag          `json:"interruptedByShutdown"`
	ToolDenialKind            jsString        `json:"toolDenialKind"`
	ToolDenialUnanswered      jsString        `json:"toolDenialUnanswered"`
	ToolDenialFromHost        jsFlag          `json:"toolDenialFromHost"`
	ToolDenialAfterRun        jsFlag          `json:"toolDenialAfterRun"`
	ToolCallEnded             jsString        `json:"toolCallEnded"`
	ToolResultRewritten       jsFlag          `json:"toolResultRewritten"`
	ToolResultFileRefusal     json.RawMessage `json:"toolResultFileRefusal"`
	ToolResultRemedy          json.RawMessage `json:"toolResultRemedy"`
	ToolResultForClaude       json.RawMessage `json:"toolResultForClaude"`
	ToolInputInvalid          jsFlag          `json:"toolInputInvalid"`
	PermissionDecision        json.RawMessage `json:"permissionDecision"`
	ExecutedInput             json.RawMessage `json:"executedInput"`
	NamesPlanFile             jsString        `json:"namesPlanFile"`
	SpokenOnCall              json.RawMessage `json:"spokenOnCall"`
	ResultEndsInWaitingNote   jsFlag          `json:"resultEndsInWaitingNote"`
	NoCommandRan              jsFlag          `json:"noCommandRan"`

	// 排队记录（queue-operation）的字段
	Operation   jsString `json:"operation"`
	Reason      jsString `json:"reason"`
	DeliveryID  jsString `json:"deliveryId"`
	CommandUUID jsString `json:"commandUuid"`

	// 以下由解析后补上
	msg message
	att attachment
	// queued 由排队附件转成的用户消息
	queued bool
	// completedCommand 跑完的本地命令（它的输入和输出）
	completedCommand bool
}

// message 消息里用到的部分。
type message struct {
	object     bool // 是对象（JS 里 typeof 为 object 且不为 null，含数组）
	id         jsString
	hasContent bool
	content    json.RawMessage
	isArray    bool
	blocks     []block
}

// block 消息内容里的一块。
type block struct {
	object    bool
	Type      jsString `json:"type"`
	ID        jsString `json:"id"`
	ToolUseID jsString `json:"tool_use_id"`
	Text      jsString `json:"text"`
	IsError   jsFlag   `json:"is_error"`
	Content   jsString `json:"content"`
}

// attachment 附件里用到的部分（排队的消息）。
type attachment struct {
	object                  bool
	Type                    jsString        `json:"type"`
	Prompt                  json.RawMessage `json:"prompt"`
	Origin                  json.RawMessage `json:"origin"`
	SourceUUID              jsString        `json:"source_uuid"`
	DeliveryID              jsString        `json:"delivery_id"`
	IsMeta                  jsFlag          `json:"isMeta"`
	ForwardedIntent         json.RawMessage `json:"forwardedIntent"`
	CommandMode             jsString        `json:"commandMode"`
	RunID                   jsString        `json:"runId"`
	ResultEndsInWaitingNote jsFlag          `json:"resultEndsInWaitingNote"`
}

// decodeEntry 把一行解析成记录；不是 JSON 对象时为 nil。
func decodeEntry(line []byte) *entry {
	if !jsObject(line) {
		return nil
	}
	e := new(entry)
	if json.Unmarshal(line, e) != nil {
		return nil
	}
	e.msg = decodeMessage(e.Message)
	if jsObjectLike(e.Attachment) {
		e.att.object = jsObject(e.Attachment)
		if e.att.object {
			_ = json.Unmarshal(e.Attachment, &e.att)
		}
	}
	return e
}

func decodeMessage(raw json.RawMessage) message {
	m := message{object: jsObjectLike(raw)}
	if !jsObject(raw) {
		return m
	}
	var v struct {
		ID      jsString        `json:"id"`
		Content json.RawMessage `json:"content"`
	}
	_ = json.Unmarshal(raw, &v)
	m.id, m.content, m.hasContent = v.ID, v.Content, v.Content != nil
	if jsArray(v.Content) {
		m.isArray = true
		var raws []json.RawMessage
		_ = json.Unmarshal(v.Content, &raws)
		m.blocks = make([]block, len(raws))
		for i, r := range raws {
			if jsObject(r) {
				m.blocks[i].object = true
				_ = json.Unmarshal(r, &m.blocks[i])
			}
		}
	}
	return m
}

// uuid 记录的 uuid。
func (e *entry) uuid() string { return e.UUID.s }

// parent 记录的上一条（不是字符串或为空时没有）。
func (e *entry) parent() string { return e.ParentUUID.str() }

// is 记录类型。
func (e *entry) is(t string) bool { return e.Type.ok && e.Type.s == t }

// conversational 用户或 Agent 的消息。
func (e *entry) conversational() bool { return e.is("user") || e.is("assistant") }

// sidechain 子 Agent 那一支的记录。
func (e *entry) sidechain() bool { return truthy(e.IsSidechain.raw) }

// teammate 团队成员的记录。
func (e *entry) teammate() bool { return truthy(e.TeamName.raw) }

// messageID Agent 消息的 id（同一次回复拆成多行时相同）。
func (e *entry) messageID() string {
	if e.is("assistant") && e.msg.object && e.msg.id.ok {
		return e.msg.id.s
	}
	return ""
}

// blockIDs 消息内容里某种块的某个字符串字段。
func (e *entry) blockIDs(typ string, field string) []string {
	var ids []string
	for _, b := range e.msg.blocks {
		if !b.object || b.Type.str() != typ {
			continue
		}
		switch field {
		case "id":
			if b.ID.ok {
				ids = append(ids, b.ID.s)
			}
		case "tool_use_id":
			if b.ToolUseID.ok {
				ids = append(ids, b.ToolUseID.s)
			}
		}
	}
	return ids
}

// toolResultRow 带工具结果的用户消息。
func (e *entry) toolResultRow() bool {
	if !e.is("user") || e.parent() == "" || !e.msg.isArray {
		return false
	}
	for _, b := range e.msg.blocks {
		if b.object && b.Type.str() == "tool_result" {
			return true
		}
	}
	return false
}

// queuedCommand 排队消息的附件记录。
func (e *entry) queuedCommand() bool {
	return e.is("attachment") && e.att.object && e.att.Type.str() == "queued_command"
}

// boundary 压缩分界记录。
func (e *entry) boundary() bool { return e.is("system") && e.Subtype.str() == "compact_boundary" }

// preserved 压缩时保留了原文的那部分：一段连续的记录，或一组记录。
type preserved struct {
	Segment  json.RawMessage `json:"preservedSegment"`
	Messages json.RawMessage `json:"preservedMessages"`
}

// preservedOf 从压缩信息里取保留原文的说明。
func preservedOf(meta json.RawMessage) preserved {
	var p preserved
	if jsObject(meta) {
		_ = json.Unmarshal(meta, &p)
	}
	return p
}
