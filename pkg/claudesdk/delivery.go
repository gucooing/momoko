package claudesdk

import (
	"bytes"
	"encoding/json"
	"strings"
)

// 排队消息是否送达：用户在 Agent 干活时发的消息先排队，记成 queued_command 附件；
// 被当轮吸收时另记一条 queue-operation（remove，absorbed_mid_turn）。按这些记录判断哪几条附件真的送到了 Agent 手里。

const (
	deliveryKeyPrefix = "delivery:"
	sourceKeyPrefix   = "uuid:"
	entryKeyPrefix    = "entry:"
)

// deliveryLedger 解析时边读边记的送达账。
type deliveryLedger struct {
	absorbed map[string]int
	// copies 按 source_uuid 记附件原文，同一条消息的几份附件内容不同就不算数
	copies map[string]string
	mixed  []string
	// byDelivery 按 delivery_id 记附件记录的 uuid（按出现顺序，同一 uuid 只记一次）
	byDelivery     map[string][]string
	deliveryOrder  []string
	seenDeliveries map[string]bool
}

func newDeliveryLedger() *deliveryLedger {
	return &deliveryLedger{absorbed: map[string]int{}, copies: map[string]string{}, byDelivery: map[string][]string{}, seenDeliveries: map[string]bool{}}
}

// deliveryID 排队附件的 delivery_id。
func (e *entry) deliveryID() string {
	if e.queuedCommand() && e.att.DeliveryID.nonEmpty() {
		return e.att.DeliveryID.s
	}
	return ""
}

// sourceUUID 排队附件对应的原消息 uuid。
func (e *entry) sourceUUID() string {
	if e.queuedCommand() && e.att.SourceUUID.nonEmpty() {
		return e.att.SourceUUID.s
	}
	return ""
}

// observe 记下一行。
func (l *deliveryLedger) observe(e *entry) {
	if e.is("queue-operation") && e.Operation.str() == "remove" && e.Reason.str() == "absorbed_mid_turn" && (e.DeliveryID.ok || e.CommandUUID.ok) {
		switch {
		case e.DeliveryID.nonEmpty():
			l.absorbed[deliveryKeyPrefix+e.DeliveryID.s]++
		case e.CommandUUID.ok:
			l.absorbed[sourceKeyPrefix+e.CommandUUID.s]++
		}
		return
	}
	if !e.Type.ok || !e.UUID.ok {
		return
	}
	if id := e.deliveryID(); id != "" {
		if !l.seenDeliveries[e.UUID.s] {
			l.seenDeliveries[e.UUID.s] = true
			key := deliveryKeyPrefix + id
			if _, ok := l.byDelivery[key]; !ok {
				l.deliveryOrder = append(l.deliveryOrder, key)
			}
			l.byDelivery[key] = append(l.byDelivery[key], e.UUID.s)
		}
		return
	}
	src := e.sourceUUID()
	if src == "" {
		return
	}
	var buf bytes.Buffer
	text := string(e.Attachment)
	if json.Compact(&buf, e.Attachment) == nil {
		text = buf.String()
	}
	if prev, ok := l.copies[src]; !ok {
		l.copies[src] = text
	} else if prev != text {
		l.mixed = append(l.mixed, src)
	}
}

// counts 读完后的送达计数：delivery:<id> 与 uuid:<id> 是被吸收的次数，entry:<uuid> 表示这条附件记录送到了。
func (l *deliveryLedger) counts() map[string]int {
	c := l.absorbed
	for _, src := range l.mixed {
		delete(c, sourceKeyPrefix+src)
	}
	for _, key := range l.deliveryOrder {
		uuids := l.byDelivery[key]
		for _, u := range uuids[max(0, len(uuids)-c[key]):] {
			c[entryKeyPrefix+u] = 1
		}
	}
	return c
}

// deliveredRows 对话里每条排队附件是否送达；账上没有它的不出现在结果里（交给前后文判断）。
func deliveredRows(rows []*entry, delivered map[string]int) map[int]bool {
	res := map[int]bool{}
	if len(delivered) == 0 {
		return res
	}
	groups := map[string][]int{}
	var order []string
	for i, r := range rows {
		var key string
		if id := r.deliveryID(); id != "" {
			key = deliveryKeyPrefix + id
		} else if src := r.sourceUUID(); src != "" {
			key = sourceKeyPrefix + src
		}
		if _, ok := delivered[key]; key == "" || !ok {
			continue
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], i)
	}
	for _, key := range order {
		idxs := groups[key]
		if strings.HasPrefix(key, deliveryKeyPrefix) {
			for _, i := range idxs {
				_, ok := delivered[entryKeyPrefix+rows[i].uuid()]
				res[i] = ok
			}
			continue
		}
		n := delivered[key]
		for k, i := range idxs {
			res[i] = k >= len(idxs)-n
		}
	}
	return res
}
