package trace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
	"time"

	"github.com/jerryschen31/minimal-agent/mvp5/config"
	"github.com/jerryschen31/minimal-agent/mvp5/model"
)

// Version is the event format version written into an event's EventData field.
const Version = 1

type EventType string

const (
	RunStart       EventType = "run_start"
	TaskStart      EventType = "task_start"
	ModelRequest   EventType = "model_request"
	ModelResponse  EventType = "model_response"
	ModelError     EventType = "model_error"
	ToolRequested  EventType = "tool_requested"
	ToolVetoed     EventType = "tool_vetoed"
	ToolFinished   EventType = "tool_finished"
	Compaction     EventType = "compaction"
	ContextCleared EventType = "context_cleared"
	TaskEnd        EventType = "task_end"
	RunEnd         EventType = "run_end"
	// TODO: add more event types as needed
)

// Event represents a single event in the agent trace. Every agent event is recorded using this structure.
type Event struct {
	TimeStamp  time.Time       `json:"ts"`
	RunID      string          `json:"run_id"`
	ScopeID    string          `json:"scope_id,omitempty"`
	Counter    uint64          `json:"counter"`
	EventType  EventType       `json:"event_type"`
	EventData  json.RawMessage `json:"event_data"` // the payload as JSON bytes: a snapshot taken in Record, then redacted
	Redactions []string        `json:"redactions,omitempty"`
}

// RunStartData is the EventData for a RunStart event.
type RunStartData struct {
	TraceVersion int    `json:"trace_version"` // set from Version; the format of every event in this file
	AgentName    string `json:"agent_name"`
	AgentVersion string `json:"agent_version"`
	GitCommit    string `json:"git_commit,omitempty"` // runtime/debug.ReadBuildInfo -> vcs.revision; empty for `go run`
	PID          int    `json:"pid"`                  // os.Getpid
	ParentPID    int    `json:"parent_pid"`           // os.Getppid: the launching process (usually a shell); not a reliable agent-to-agent link
	Hostname     string `json:"hostname,omitempty"`   // os.Hostname; on error leave empty, tracing must not fail a run
	Mode         string `json:"mode"`                 // cfg.AgentMode: chat | headless | oneshot
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	WorkDir      string `json:"work_dir"`

	MaxSteps     int               `json:"max_steps"`
	MaxTokens    int               `json:"max_tokens"`              // 0 = unspecified
	SystemPrompt string            `json:"system_prompt,omitempty"` // full text; goes through redaction like any other string
	McpServers   map[string]string `json:"mcp_servers,omitempty"`   // server name -> type only; never command, args, env or headers (tokens)
	DenyRules    []string          `json:"deny_rules,omitempty"`    // the deny rules in force, as written: the defaults, unless a config file replaced them; empty = no rules
	AskRules     []string          `json:"ask_rules,omitempty"`     // the ask rules in force, as written (same rules as deny_rules)
	Approval     string            `json:"approval,omitempty"`      // "ask" | "allow-all" as configured; in chat, allow-all applies only if the user confirmed it at startup (see allowed_by_config vetoes)

	// context window settings, so a reader can tell why messages were dropped or summarized
	ContextWindowMessages int     `json:"context_window_messages"`
	ContextStrategy       string  `json:"context_strategy"`
	AutoCompact           bool    `json:"auto_compact"`
	AutoCompactThreshold  float64 `json:"auto_compact_threshold"`
	SummarizerPrompt      string  `json:"summarizer_prompt,omitempty"` // full text; goes through redaction like any other string
}

// GetRunStartData builds the run_start payload from the config and the running process.
//
// Notes:
//   - A hostname error just leaves the field empty: tracing must not fail a run.
//   - GitCommit comes from the build info (vcs.revision, with "+dirty" appended when vcs.modified is true); the Go
//     toolchain records it for `go build` but not for `go run`, so it is empty then.
//   - McpServers records name and transport type only (an unparsable one is "invalid"): a server's command, args,
//     env, url and headers commonly hold tokens.
func GetRunStartData(cfg config.Config) RunStartData {
	d := RunStartData{
		TraceVersion: Version,
		AgentName:    cfg.AgentName,
		AgentVersion: cfg.AgentVersion,
		PID:          os.Getpid(),
		ParentPID:    os.Getppid(),
		Mode:         cfg.AgentMode,
		Provider:     cfg.Provider,
		Model:        cfg.Model,
		WorkDir:      cfg.WorkDir,
		MaxSteps:     cfg.MaxSteps,
		MaxTokens:    cfg.MaxTokens,
		SystemPrompt: cfg.SystemPrompt,
		DenyRules:    cfg.DenyRules,
		AskRules:     cfg.AskRules,
		Approval:     cfg.Approval,

		ContextWindowMessages: cfg.ContextWindowMessages,
		ContextStrategy:       cfg.ContextStrategy,
		AutoCompact:           cfg.AutoCompact,
		AutoCompactThreshold:  cfg.AutoCompactThreshold,
		SummarizerPrompt:      cfg.SummarizerPrompt,
	}

	// tracing must not fail a run, so a hostname error just leaves the field empty
	if host, err := os.Hostname(); err == nil {
		d.Hostname = host
	}

	d.GitCommit = GitCommit()

	// name and transport type only: a server's command, args, env, url and headers commonly hold tokens
	if len(cfg.McpServers) > 0 {
		d.McpServers = make(map[string]string, len(cfg.McpServers))
		for name, server := range cfg.McpServers {
			kind, err := server.TransportType()
			if err != nil {
				kind = "invalid"
			}
			d.McpServers[name] = kind
		}
	}
	return d
}

// GitCommit returns the git commit this binary was built from, with "+dirty" when it had uncommitted changes; "" when
// unknown.
//
// Notes:
//   - From the build info (vcs.revision, vcs.modified). The Go toolchain records it for `go build` but not for `go run`
//     or `go test`, so it is empty then.
//   - Also used by auto mode's run manifest.
func GitCommit() string {
	commit := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				commit = setting.Value
			case "vcs.modified":
				if setting.Value == "true" {
					commit += "+dirty" // built with uncommitted changes
				}
			}
		}
	}
	return commit
}

// RunEndData is the EventData for a RunEnd event.
type RunEndData struct {
	Status     string `json:"status"`          // "ok" | "canceled" | "error"
	Error      string `json:"error,omitempty"` // the error text when Status is "error"
	DurationMS int64  `json:"duration_ms"`     // wall-clock time from run_start to run_end
}

// GetRunEndData builds the run_end payload.
//
// Notes: none.
func GetRunEndData(status, err string, durationMS int64) RunEndData {
	return RunEndData{
		Status:     status,
		Error:      err,
		DurationMS: durationMS,
	}
}

// TaskStartData is the EventData for a TaskStart event: one chat message (or one autonomous objective task).
type TaskStartData struct {
	Input string `json:"input"` // the user's message; goes through redaction like any other string
}

// GetTaskStartData builds the task_start payload from the user's input.
//
// Notes: none.
func GetTaskStartData(input string) TaskStartData {
	return TaskStartData{
		Input: input,
	}
}

// TaskEndData is the EventData for a TaskEnd event.
type TaskEndData struct {
	Status     string `json:"status"`          // "ok" | "canceled" | "error"
	Error      string `json:"error,omitempty"` // the error text when Status is "error"
	DurationMS int64  `json:"duration_ms"`
}

// GetTaskEndData builds the task_end payload.
//
// Notes: none.
func GetTaskEndData(status, err string, durationMS int64) TaskEndData {
	return TaskEndData{
		Status:     status,
		Error:      err,
		DurationMS: durationMS,
	}
}

// CompactionData is the EventData for a Compaction event: the context was summarized and old messages were replaced by one summary.
// The model call it makes is a separate model_request / model_response pair.
type CompactionData struct {
	Trigger        string `json:"trigger"` // "manual" (/compact) | "auto" (context reached the threshold)
	Status         string `json:"status"`  // "ok" | "canceled" | "error"
	Error          string `json:"error,omitempty"`
	MessagesBefore int    `json:"messages_before"`
	MessagesAfter  int    `json:"messages_after"`       // for an auto compaction this can include messages a later turn added meanwhile
	SummaryID      string `json:"summary_id,omitempty"` // the ID of the summary message that replaced the old messages; empty on failure
	DurationMS     int64  `json:"duration_ms"`
}

// ContextClearedData is the EventData for a ContextCleared event: /clear emptied the model's context.
// Chat history, the durable record, is not touched.
type ContextClearedData struct {
	MessagesDropped int `json:"messages_dropped"` // how many messages the context held before it was cleared
}

// GetContextClearedData builds the context_cleared payload from the number of messages dropped.
//
// Notes: none.
func GetContextClearedData(dropped int) ContextClearedData {
	return ContextClearedData{MessagesDropped: dropped}
}

// MessageRecord is one message as it was sent to the model.
type MessageRecord struct {
	ID         string           `json:"id,omitempty"`
	Role       string           `json:"role"`
	Type       string           `json:"type,omitempty"`
	Content    string           `json:"content,omitempty"`
	Reasoning  string           `json:"reasoning,omitempty"` // new: thinking / summary blocks, joined
	ToolCalls  []ToolCallRecord `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

// ModelRequestData is the EventData for a ModelRequest event: what is new in one call to the model.
// Messages holds only the messages this turn has added so far (the user's message, then each assistant reply and
// tool result), so a later step repeats the earlier ones of the same turn. The system prompt and earlier turns were
// sent too but are not repeated here: ContextMessages counts them, and they are recorded by run_start and the
// earlier events of the trace.
type ModelRequestData struct {
	Provider        string          `json:"provider"`
	Model           string          `json:"model"`
	Step            int             `json:"step,omitempty"`   // 1-based ReAct step; 0 (omitted) for calls outside the loop (/summary, compaction)
	ContextMessages int             `json:"context_messages"` // how many messages at the front of the request are not repeated in Messages
	Messages        []MessageRecord `json:"messages"`
	ToolNames       []string        `json:"tool_names,omitempty"`
	MaxTokens       int             `json:"max_tokens,omitempty"` // the output limit sent with the call; 0 (omitted) = none sent
}

// GetModelRequestData builds the model_request payload.
//
// Notes:
//   - msgs are the messages to record; contextMessages is how many more were sent in front of them and are only
//     counted.
//   - ToolNames lists the names of the tool definitions sent.
//   - MaxTokens is cfg.MaxTokens, so a cut-off reply (stop_reason max_tokens) can be read next to its limit.
func GetModelRequestData(cfg config.Config, step, contextMessages int, msgs []model.ChatMessage, toolDefs []model.ToolDef) ModelRequestData {
	d := ModelRequestData{
		Provider:        cfg.Provider,
		Model:           cfg.Model,
		Step:            step,
		ContextMessages: contextMessages,
		Messages:        make([]MessageRecord, len(msgs)),
		MaxTokens:       cfg.MaxTokens,
	}
	for i, m := range msgs {
		d.Messages[i] = messageRecord(m)
	}
	for _, t := range toolDefs {
		d.ToolNames = append(d.ToolNames, t.Function.Name)
	}
	return d
}

// messageRecord converts a chat message into the record stored in a trace event.
//
// Notes:
//   - Tool calls become ToolCallRecords with the call ID, name and arguments string (long file bodies cut by
//     shortenArguments).
func messageRecord(m model.ChatMessage) MessageRecord {
	r := MessageRecord{ID: m.ID, Role: m.Role, Type: m.Type, Content: m.Content, ToolCallID: m.ToolCallID}
	for _, tc := range m.ToolCalls {
		r.ToolCalls = append(r.ToolCalls, ToolCallRecord{CallID: tc.ID, Name: tc.Function.Name, Arguments: shortenArguments(tc.Function.Arguments)})
	}
	return r
}

// ToolCallRecord is one tool call the model asked for, as it appears in a ModelResponseData.
type ToolCallRecord struct {
	CallID    string `json:"call_id"` // ties this to the tool_requested / tool_finished events
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // a string, not json.RawMessage: models sometimes emit invalid JSON
}

// ModelResponseData is the EventData for a ModelResponse event: everything the model produced in one call.
type ModelResponseData struct {
	Message    MessageRecord `json:"message"`
	StopReason string        `json:"stop_reason,omitempty"` // model.StopEnd / StopToolCalls / StopMaxTokens, or the provider's own word
	Usage      model.Usage   `json:"usage"`                 // Reported false: the provider sent no usage (older traces lack the key, which reads the same)
	DurationMS int64         `json:"duration_ms"`
}

// GetModelResponseData builds the model_response payload from one call's Response.
//
// Notes:
//   - StopReason and Usage are copied as the provider reported them; a provider that sends no usage gives Usage.Reported false.
func GetModelResponseData(resp model.Response, elapsed time.Duration) ModelResponseData {
	return ModelResponseData{Message: messageRecord(resp.Message), StopReason: resp.StopReason, Usage: resp.Usage, DurationMS: elapsed.Milliseconds()}
}

// ToolRequestedData is the EventData for a ToolRequested event: the model asked for this tool call. It is recorded for
// every call the model makes, including ones that then fail validation (unknown tool, bad arguments).
type ToolRequestedData struct {
	CallID    string `json:"call_id"` // the same ID as in the model_response tool_calls and the matching tool_finished
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // a string, not json.RawMessage: models sometimes emit invalid JSON
}

// GetToolRequestedData builds the tool_requested payload from the model's tool call.
//
// Notes:
//   - The arguments go through shortenArguments, so a written file's text is not copied into the trace.
func GetToolRequestedData(call model.ToolCall) ToolRequestedData {
	return ToolRequestedData{CallID: call.ID, Name: call.Function.Name, Arguments: shortenArguments(call.Function.Arguments)}
}

// Decisions recorded in a tool_vetoed event: what happened after a hook vetoed a call.
const (
	VetoDenied          = "denied"            // not asked (a deny rule, or an ask rule with nobody to ask): the veto stands; the reason says which
	VetoDeniedByUser    = "denied_by_user"    // asked, and the user said no (n, Enter, anything but y/yes, or Ctrl+C)
	VetoAllowedByUser   = "allowed_by_user"   // asked, and the user allowed it once: the tool may run despite the veto
	VetoAllowedByConfig = "allowed_by_config" // an ask rule matched and approval is allow-all: the tool runs without asking
)

// ToolVetoedData is the EventData for a ToolVetoed event: a BeforeTool hook vetoed this call, and what happened next.
// One event per veto, between the call's tool_requested and tool_finished. A call no hook vetoes gets none.
// [agent] Recorded for every veto, not only overrides, so the trace tells a policy denial apart from a tool failure
// (both end in a failed tool_finished) and shows whether a person was asked.
type ToolVetoedData struct {
	CallID   string `json:"call_id"`
	Name     string `json:"name"`
	Reason   string `json:"reason"`            // the hook's veto text, e.g. `denied by rule "*push*"` or `needs approval by rule "*delete*"`
	Decision string `json:"decision"`          // VetoDenied | VetoDeniedByUser | VetoAllowedByUser | VetoAllowedByConfig
	WaitMS   int64  `json:"wait_ms,omitempty"` // time spent waiting for the user's answer; 0 when not asked
}

// GetToolVetoedData builds the tool_vetoed payload from the call, the hook's veto error, the decision and the time
// spent waiting for the user.
//
// Notes:
//   - decision is one of the Veto* constants; wait is 0 when the user was not asked.
func GetToolVetoedData(call model.ToolCall, reason error, decision string, wait time.Duration) ToolVetoedData {
	return ToolVetoedData{CallID: call.ID, Name: call.Function.Name, Reason: reason.Error(), Decision: decision, WaitMS: wait.Milliseconds()}
}

// ToolFinishedData is the EventData for a ToolFinished event: what the agent got back from one tool call.
type ToolFinishedData struct {
	CallID     string `json:"call_id"`
	Name       string `json:"name"`
	Content    string `json:"content"` // exactly what the model is sent back, including "error: ..." text and any truncation note the tool added
	Failed     bool   `json:"failed"`  // unknown tool, bad arguments, a tool error or a tool panic
	DurationMS int64  `json:"duration_ms"`
}

// GetToolFinishedData builds the tool_finished payload from the call, the content sent back to the model, whether it
// failed and how long it took.
//
// Notes: none.
func GetToolFinishedData(call model.ToolCall, content string, failed bool, elapsed time.Duration) ToolFinishedData {
	return ToolFinishedData{CallID: call.ID, Name: call.Function.Name, Content: content, Failed: failed, DurationMS: elapsed.Milliseconds()}
}

// ModelErrorData is the EventData for a ModelError event: a model call that produced no response.
type ModelErrorData struct {
	Error      string `json:"error"`                 // the error text; passes through redaction (URLs can carry keys)
	HTTPStatus int    `json:"http_status,omitempty"` // 0 when there was no HTTP response (network failure, timeout)
	Canceled   bool   `json:"canceled,omitempty"`    // the context was cancelled (Ctrl+C), not a provider failure
	DurationMS int64  `json:"duration_ms"`           // time spent before the call failed
}

// GetModelErrorData builds the model_error payload.
//
// Notes:
//   - HTTPStatus stays 0 until model.Provider returns a typed error that carries it.
//   - Canceled is set when err wraps context.Canceled (Ctrl+C), so a cancellation is told apart from a provider
//     failure.
func GetModelErrorData(err error, elapsed time.Duration) ModelErrorData {
	return ModelErrorData{
		Error:      err.Error(),
		Canceled:   errors.Is(err, context.Canceled),
		DurationMS: elapsed.Milliseconds(),
	}
}
