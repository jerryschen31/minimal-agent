package modeltest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jerryschen31/minimal-agent/mvp5/model"
)

// - Verify the scripted FakeProvider plays replies in order, records the messages and tools of
// every call, and fails loudly (rather than reusing Reply) once the script runs out
func Test_FakeProvider_Script_PlaysRepliesInOrderThenErrors(t *testing.T) {
	p := &FakeProvider{Reply: "unscripted", Script: []model.ChatMessage{
		AssistantToolCall("c1", "read_file", `{"path":"go.mod"}`),
		AssistantText("done"),
	}}
	defs := []model.ToolDef{model.NewToolDef("read_file", "reads a file", nil)}
	ctx := context.Background()

	first, err := p.Chat(ctx, []model.ChatMessage{Msg("user", "u1", "hi")}, defs)
	if err != nil {
		t.Fatalf("call 1: unexpected error: %v", err)
	}
	if len(first.Message.ToolCalls) != 1 || first.Message.ToolCalls[0].ID != "c1" || first.Message.ToolCalls[0].Function.Name != "read_file" {
		t.Errorf("call 1: expected the read_file tool call c1, got %+v", first.Message.ToolCalls)
	}

	second, err := p.Chat(ctx, nil, nil)
	if err != nil {
		t.Fatalf("call 2: unexpected error: %v", err)
	}
	if second.Message.Content != "done" || len(second.Message.ToolCalls) != 0 {
		t.Errorf("call 2: expected final text %q with no tool calls, got %+v", "done", second)
	}

	if _, err := p.Chat(ctx, nil, nil); err == nil || !strings.Contains(err.Error(), "script exhausted") {
		t.Errorf("call 3: expected a 'script exhausted' error, got %v", err)
	}

	if len(p.Calls) != 3 || len(p.ToolDefs) != 3 {
		t.Fatalf("expected 3 recorded calls and 3 recorded tool lists, got %d and %d", len(p.Calls), len(p.ToolDefs))
	}
	if len(p.Calls[0]) != 1 || p.Calls[0][0].ID != "u1" {
		t.Errorf("expected call 1 to record the user message, got %+v", p.Calls[0])
	}
	if len(p.ToolDefs[0]) != 1 || p.ToolDefs[0][0].Function.Name != "read_file" {
		t.Errorf("expected call 1 to record the read_file def, got %+v", p.ToolDefs[0])
	}
	if len(p.ToolDefs[1]) != 0 {
		t.Errorf("expected call 2 to record no tools, got %+v", p.ToolDefs[1])
	}
}

// - Verify an unscripted FakeProvider still returns Reply on every call (the behavior the
// existing tests depend on)
func Test_FakeProvider_NoScript_ReturnsReplyEveryCall(t *testing.T) {
	p := &FakeProvider{Reply: "same"}

	for i := 0; i < 3; i++ {
		got, err := p.Chat(context.Background(), nil, nil)
		if err != nil || got.Message.Role != "assistant" || got.Message.Content != "same" {
			t.Fatalf("call %d: expected assistant %q, got (%+v, %v)", i+1, "same", got, err)
		}
	}
}

// - Verify a gated Chat blocks while the gate is closed, does not hold the mutex while blocked
// (so a concurrent call, e.g. background compaction, isn't stuck behind it), and returns
// ctx.Err() when cancelled
func Test_FakeProvider_Gate_BlocksUntilCancelledThenReturnsCtxErr(t *testing.T) {
	p := &FakeProvider{Reply: "ok", Gate: make(chan struct{}), Waiting: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		_, err := p.Chat(ctx, nil, nil)
		errCh <- err
	}()

	<-p.Waiting // the call is now blocked on the gate
	select {
	case err := <-errCh:
		t.Fatalf("expected Chat to block on the gate, it returned early with %v", err)
	default:
	}

	// the mutex must not be held while blocked; if it were, this Lock would hang the test
	p.mu.Lock()
	calls := len(p.Calls)
	p.mu.Unlock()
	if calls != 1 {
		t.Fatalf("expected 1 recorded call while blocked, got %d", calls)
	}

	cancel()
	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after cancel, got %v", err)
	}
}

// - Verify closing the gate releases a blocked Chat, which then returns the normal reply
func Test_FakeProvider_Gate_ClosingReleasesWithReply(t *testing.T) {
	p := &FakeProvider{Reply: "released", Gate: make(chan struct{}), Waiting: make(chan struct{})}

	type result struct {
		msg string
		err error
	}
	resCh := make(chan result, 1)
	go func() {
		m, err := p.Chat(context.Background(), nil, nil)
		resCh <- result{m.Message.Content, err}
	}()

	<-p.Waiting
	close(p.Gate)
	if r := <-resCh; r.err != nil || r.msg != "released" {
		t.Fatalf("expected (%q, nil) after the gate opened, got (%q, %v)", "released", r.msg, r.err)
	}
}

// - Verify StopReasons pairs with Script by index, and a reply past its end gets no stop reason
func Test_FakeProvider_StopReasons_PairWithScript(t *testing.T) {
	p := &FakeProvider{
		Script:      []model.ChatMessage{AssistantText("cut"), AssistantText("whole")},
		StopReasons: []string{model.StopMaxTokens},
	}
	first, err := p.Chat(context.Background(), nil, nil)
	if err != nil || first.Message.Content != "cut" || first.StopReason != model.StopMaxTokens {
		t.Errorf("call 1: expected %q with stop %q, got %+v (%v)", "cut", model.StopMaxTokens, first, err)
	}
	second, err := p.Chat(context.Background(), nil, nil)
	if err != nil || second.Message.Content != "whole" || second.StopReason != "" {
		t.Errorf("call 2: expected %q with no stop reason, got %+v (%v)", "whole", second, err)
	}
}

// - Verify Usages pairs with Script by index, like StopReasons, and a reply past its end has zero usage
func Test_FakeProvider_Usages_PairWithScript(t *testing.T) {
	u := model.Usage{InputTokens: 10, OutputTokens: 2, Reported: true}
	p := &FakeProvider{Script: []model.ChatMessage{AssistantText("a"), AssistantText("b")}, Usages: []model.Usage{u}}
	first, _ := p.Chat(context.Background(), nil, nil)
	second, _ := p.Chat(context.Background(), nil, nil)
	if first.Usage != u || second.Usage != (model.Usage{}) {
		t.Errorf("usages = %+v, %+v; want %+v then zero", first.Usage, second.Usage, u)
	}
}
