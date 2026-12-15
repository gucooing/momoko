package agentrun

import (
	"context"
	"testing"

	v1 "momoko/api/gen/v1"
	"momoko/pkg/agentproc"
)

// fakeSession 只给 Run.History 用：最新一页的记录是固定的，更早的一页也是。
type fakeSession struct{ history, older []*v1.AgentEvent }

func (f *fakeSession) ID() string                                  { return "s" }
func (f *fakeSession) Send(context.Context, Input) (string, error) { return "", nil }
func (f *fakeSession) History(_ context.Context, before string) (Page, error) {
	if before != "" {
		return Page{Events: f.older}, nil
	}
	return Page{Events: f.history, Older: "p2"}, nil
}
func (f *fakeSession) Interrupt(context.Context) error { return nil }
func (f *fakeSession) Respond(context.Context, string, *v1.RespondAgentRequestRequest) error {
	return nil
}
func (f *fakeSession) Message(in Input) *v1.AgentUserMessage {
	return &v1.AgentUserMessage{Id: in.ID, Text: in.Text}
}
func (f *fakeSession) Process() *agentproc.Process { return nil }
func (f *fakeSession) Done() <-chan struct{}       { return nil }
func (f *fakeSession) Close()                      {}

func user(id, local, text string) *v1.AgentEvent {
	return &v1.AgentEvent{Body: &v1.AgentEvent_User{User: &v1.AgentUserMessage{Id: id, LocalId: local, Text: text}}}
}

func text(id, s string) *v1.AgentEvent {
	return &v1.AgentEvent{Body: &v1.AgentEvent_Text{Text: &v1.AgentText{Id: id, Text: s}}}
}

func users(events []*v1.AgentEvent) []string {
	var out []string
	for _, e := range events {
		if u := e.GetUser(); u != nil {
			out = append(out, u.Id)
		}
	}
	return out
}

// Agent 另给了 id（Codex 用这一轮的 id），这一轮已经记进它自己的记录：不再补，用户消息只有一条。
func TestHistoryWrittenWithAgentID(t *testing.T) {
	r := &Run{
		session: &fakeSession{history: []*v1.AgentEvent{user("turn1", "", "hi"), text("t1", "Hi!")}},
		recent:  []*v1.AgentEvent{user("local1", "", "hi"), user("turn1", "local1", "hi"), text("t1", "Hi!")},
	}
	page, err := r.History(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	events := page.Events
	if got := users(events); len(got) != 1 || got[0] != "turn1" || len(events) != 2 {
		t.Fatalf("users = %v, events = %d", got, len(events))
	}
}

// Agent 还没记下这一轮：补上，发出时那条换成 Agent 给 id 的那条。
func TestHistoryNotWrittenYet(t *testing.T) {
	r := &Run{
		session: &fakeSession{history: []*v1.AgentEvent{user("turn0", "", "earlier")}},
		recent:  []*v1.AgentEvent{user("local1", "", "hi"), user("turn1", "local1", "hi"), text("t1", "Hi!")},
	}
	page, err := r.History(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	events := page.Events
	if got := users(events); len(got) != 2 || got[0] != "turn0" || got[1] != "turn1" {
		t.Fatalf("users = %v", got)
	}
}

// Agent 用的就是发出时的 id（Claude Code）：照旧。
func TestHistorySameID(t *testing.T) {
	r := &Run{
		session: &fakeSession{history: []*v1.AgentEvent{user("m1", "", "hi")}},
		recent:  []*v1.AgentEvent{user("m1", "", "hi"), text("t1", "Hi!")},
	}
	page, _ := r.History(context.Background(), "")
	events := page.Events
	if got := users(events); len(got) != 1 || len(events) != 1 {
		t.Fatalf("users = %v, events = %d", got, len(events))
	}
}

// 更早的一页原样给：还在跑的这一轮只接在最新一页后面。
func TestHistoryOlderPage(t *testing.T) {
	r := &Run{
		session: &fakeSession{history: []*v1.AgentEvent{user("turn2", "", "now")}, older: []*v1.AgentEvent{user("turn1", "", "before")}},
		recent:  []*v1.AgentEvent{user("local3", "", "hi"), text("t3", "Hi!")},
	}
	newest, _ := r.History(context.Background(), "")
	if got := users(newest.Events); len(got) != 2 || got[1] != "local3" || newest.Older != "p2" {
		t.Fatalf("newest = %v, older = %q", got, newest.Older)
	}
	older, _ := r.History(context.Background(), newest.Older)
	if got := users(older.Events); len(got) != 1 || got[0] != "turn1" {
		t.Fatalf("older = %v", got)
	}
}
