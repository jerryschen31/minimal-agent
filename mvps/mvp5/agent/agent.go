package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/jerryschen31/minimal-agent/mvp5/config"
	"github.com/jerryschen31/minimal-agent/mvp5/contextwindow"
	"github.com/jerryschen31/minimal-agent/mvp5/hooks"
	"github.com/jerryschen31/minimal-agent/mvp5/mcpconnect"
	"github.com/jerryschen31/minimal-agent/mvp5/memory"
	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/tools"
	"github.com/jerryschen31/minimal-agent/mvp5/trace"
)

type Agent struct {
	session      *ChatSession
	toolRegistry *tools.ToolRegistry
	mcpConns     []*mcpconnect.McpConnection
	agentMode    string
	runTrace     *trace.Scope // the run's trace scope: started by RunAgent, ended by ShutdownAgent
}

// SetupAgent builds the agent from cfg: provider, memory, context window, tool rules, built-in and MCP tools, tool
// registry, trace recorder and chat session, in that order.
//
// Notes:
//   - In plan mode it then adds the session's planModeDetails and the update_objective tool (setupPlanMode); in auto mode
//     the session's autoModeDetails (setupAutoMode).
//   - Auto mode writes its trace to <stateDir>/traces instead of traceDir (each run's manifest records the trace's run
//     ID), so a run leaves nothing in the working directory.
//   - A Ctrl+C on interrupts (or SIGTERM, which cancels ctx) aborts it: SetupAgent then returns context.Canceled, and
//     the MCP servers that had already connected are kept in agent.mcpConns, so ShutdownAgent closes them. A nil
//     interrupts channel means setup cannot be interrupted by Ctrl+C (tests).
//   - Only the MCP steps get the interruptible setupCtx; stop() cancels it when setup returns, so nothing that lives on
//     may keep it (MCP sessions detach from it; see DECISIONS.md § Deferred for Later, item 15).
//   - A server that fails to connect is skipped and the others still connect; the failures are printed to
//     cfg.OutBuffer with their URLs hidden (safeMCPError), since a connect error can quote a URL that holds a token.
//   - mcpConns is kept on agent even on error: ShutdownAgent closes it, also when a later setup step fails.
func (agent *Agent) SetupAgent(ctx context.Context, cfg config.Config, interrupts <-chan os.Signal) error {
	if err := checkConfig(cfg); err != nil {
		return err
	}
	// agent mode
	agent.agentMode = cfg.AgentMode
	// auto mode: traces go to <stateDir>/traces, next to the runs; each run's manifest names its trace (trace_run_id)
	if cfg.AgentMode == config.ModeAuto {
		dir, err := cfg.ResolveStateDir()
		if err != nil {
			return err
		}
		if dir == "" {
			return errors.New("stateDir is empty: auto mode keeps its runs and traces in the state folder")
		}
		cfg.TraceDir = filepath.Join(dir, "traces")
	}

	// 1. setup LLM provider
	provider, err := model.SetupProvider(cfg)
	if err != nil {
		return err
	}

	// 2. setup memory store for chat history
	chatHistory, err := memory.SetupMemoryStore(cfg)
	if err != nil {
		return err
	}

	// 3. setup context struct for managing active conversation context
	chatContext, err := contextwindow.SetupChatContext(cfg)
	if err != nil {
		return err
	}

	// 3.5 setup the deny and ask rules (approval gates)
	toolRules, err := hooks.NewToolRules(cfg.DenyRules, cfg.AskRules)
	if err != nil {
		return err
	}

	// 4. setup built-in tools -> builtinTools satisfies Tool interface
	builtinTools, err := tools.SetupBuiltinTools(cfg)
	if err != nil {
		return err
	}

	// Ctrl+C during the slow part of setup (connecting MCP servers, listing their tools) cancels setupCtx.
	// Only the MCP steps get setupCtx: stop() cancels it when setup returns, so nothing that lives on may keep it
	// (MCP sessions detach from it; see DECISIONS.md § Deferred for Later, item 15).
	setupCtx, stop := createInterruptWatcher(ctx, interrupts)
	defer stop()

	// 5. connect to MCP servers (if applicable)
	// a server that fails is skipped, the others still connect; the error lists every failed server, one per line.
	// mcpConns is kept even on error: ShutdownAgent closes it, also when a later setup step fails
	mcpConns, err := mcpconnect.SetupMCPConns(setupCtx, cfg)
	agent.mcpConns = mcpConns
	if err := setupCtx.Err(); err != nil { // interrupted: abort instead of starting without the remaining servers
		return err
	}
	if err != nil {
		// print errors on MCP server connect fails - but don't exit. A connect error can quote a server's URL, which can
		// hold a token, so the URLs are hidden, as in info mode
		fmt.Fprintf(cfg.OutBuffer, "MCP servers that failed to connect (continuing without their tools):\n%s\n", safeMCPError(err, cfg.McpServers))
	}

	// 6. setup MCP tools (if applicable) - mcpTools satisfies Tool interface
	mcpTools, err := mcpconnect.SetupMCPTools(setupCtx, mcpConns, cfg.MCPResultMaxBytes)
	if err := setupCtx.Err(); err != nil {
		return err
	}
	if err != nil {
		// print errors on MCP tools setup fails - but don't exit
		fmt.Fprintf(cfg.OutBuffer, "error setting up MCP tools: %s\n", safeMCPError(err, cfg.McpServers))
	}
	// agent.mcpTools = mcpTools

	// 7. setup tool registry
	tools, err := tools.SetupToolRegistry(builtinTools, mcpTools)
	if err != nil {
		return err
	}

	// 8. setup trace recorder
	recorder, err := trace.SetupRecorder(ctx, cfg)
	if err != nil {
		return err
	}

	// 9. setup this chat session
	chatSession, err := setupChatSession(provider, chatHistory, chatContext, tools, recorder, cfg)
	if err != nil {
		return err
	}
	chatSession.Hooks = []hooks.Hook{toolRules}
	agent.session = chatSession

	// 10. plan mode: adds plan mode details into the session and adds update_objective tool to the tool list
	if cfg.AgentMode == config.ModePlan {
		if err := setupPlanMode(chatSession, slices.Concat(builtinTools, mcpTools)); err != nil {
			return err
		}
	}
	// 11. auto mode: adds auto mode details into the session
	if cfg.AgentMode == config.ModeAuto {
		setupAutoMode(chatSession, mcpConns)
	}

	return nil
}

// RunAgent runs the agent in its configured mode and returns when the run ends.
//
// Notes:
//   - intsigChRecv of type <-chan os.Signal only receives OS interrupt signals (e.g., Ctrl+C).
//   - Chat, plan and auto modes are supported; any other agent mode returns an "unsupported agent mode" error. This function
//     needs to be updated to handle headless and oneshot modes.
//   - Records run_start now. run_end is recorded by ShutdownAgent, not here: background work such as auto-compaction
//     can still be running when this function returns, and its events must land before run_end.
//   - Returns ctx's error at once if ctx is already cancelled.
//   - Plan mode can return *ErrRunPlan ("Run now?" answered yes): the trace records it as a success, and the caller
//     runs auto mode next.
func (agent *Agent) RunAgent(ctx context.Context, intsigChRecv <-chan os.Signal) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	// trace the run: run_start now. run_end is recorded by ShutdownAgent, not here: background work such as
	// auto-compaction can still be running when this function returns, and its events must land before run_end.
	agent.runTrace = trace.StartRun(agent.session.Recorder, agent.session.Config)
	// select agent mode
	var err error
	if agent.agentMode == config.ModeChat {
		err = runChatLoop(ctx, intsigChRecv, agent.session)
	} else if agent.agentMode == config.ModePlan {
		err = runPlanMode(ctx, intsigChRecv, agent.session)
	} else if agent.agentMode == config.ModeAuto {
		err = runAutoMode(ctx, intsigChRecv, agent.session)
	} else {
		err = fmt.Errorf("unsupported agent mode: %s", agent.agentMode)
	}
	if _, next := errors.AsType[*ErrRunPlan](err); !next {
		agent.runTrace.Fail(err) // "run this plan next" is plan mode succeeding, not failing
	}
	return err
}

// ShutdownAgent gracefully shuts down the agent, ensuring any in-flight agent processes are completed and MCP servers
// are closed.
//
// Notes:
//   - Order matters: wait for any in-flight background compaction, close the MCP servers, record run_end, then close
//     (flush) the trace recorder, so run_end lands after background work and before the recorder stops accepting events.
//   - A second ShutdownAgent must not write a second run_end, so runTrace is set to nil after it ends.
//   - Safe to call when setup failed part way: it checks that the session and connections exist first.
func (agent *Agent) ShutdownAgent(ctx context.Context) {
	if agent.session != nil {
		// wait for any in-flight background compaction to finish
		agent.session.MsgContext.WaitForCompaction()
	}
	if len(agent.mcpConns) > 0 {
		// close MCP servers
		for _, m := range agent.mcpConns {
			if err := m.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "error closing MCP server: %v\n", err)
			}
		}
	}
	// end the run now that background work is cancelled and drained, and before the recorder stops accepting events
	if agent.runTrace != nil {
		agent.runTrace.End()
		agent.runTrace = nil // a second ShutdownAgent must not write a second run_end
	}
	// close (flush) the event trace recorder
	if agent.session != nil {
		if err := agent.session.Recorder.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "trace: %v\n", err)
		}
	}
}

// checkConfig rejects config values that would make the agent fail later, quietly or on every turn.
//
// Notes:
//   - Shared by SetupAgent and PrintInfo, so info mode doesn't report a config as fine that chat mode refuses.
//   - maxTokens may be 0 (not sent) but not negative; maxTokensField must be empty (by host) or one of the two keys.
//   - runTokenBudget, taskTokenBudget and runTimeoutMinutes may be 0 (no limit) but not negative.
//   - ResponseTimeoutSeconds of 0 would time out every model call at once.
//   - toolTimeoutSeconds and turnTimeoutSeconds must be positive, and the turn's limit at least the tool's.
//   - mcpConnectTimeoutSeconds must be positive: 0 would fail every MCP server at once.
//   - mcpResultMaxBytes is checked here, not per tool: MCP tool setup only warns and skips a tool that fails, so a bad
//     cap would silently drop every MCP tool.
//   - A typo in a safety setting (approval) fails setup rather than silently meaning something else.
//   - Also runs contextwindow.CheckConfig (SetupChatContext runs it too); here so info mode reports it too.
func checkConfig(cfg config.Config) error {
	if cfg.MaxSteps <= 0 {
		return fmt.Errorf("maxSteps must be a positive integer, got %d", cfg.MaxSteps)
	}
	// only plan and auto mode read it; 0 would refuse every plan
	if (cfg.AgentMode == config.ModePlan || cfg.AgentMode == config.ModeAuto) && cfg.MaxPlanTasks <= 0 {
		return fmt.Errorf("maxPlanTasks must be a positive integer in %s mode, got %d", cfg.AgentMode, cfg.MaxPlanTasks)
	}
	// only auto mode reads it; 0 would fail every task without running it
	if cfg.AgentMode == config.ModeAuto && cfg.MaxTaskAttempts <= 0 {
		return fmt.Errorf("maxTaskAttempts must be a positive integer in auto mode, got %d", cfg.MaxTaskAttempts)
	}
	// 0 means "not sent"; a negative limit is a mistake the server would reject on every call
	if cfg.MaxTokens < 0 {
		return fmt.Errorf("maxTokens must not be negative (0 = not sent), got %d", cfg.MaxTokens)
	}
	switch cfg.MaxTokensField {
	case "", config.MaxTokensFieldMaxTokens, config.MaxTokensFieldMaxCompletionTokens:
	default:
		return fmt.Errorf("maxTokensField must be %q, %q or empty (choose by host), got %q",
			config.MaxTokensFieldMaxTokens, config.MaxTokensFieldMaxCompletionTokens, cfg.MaxTokensField)
	}
	// 0 means no limit; a negative budget is a typo, not a meaning
	for _, b := range []struct {
		name string
		v    int
	}{{"runTokenBudget", cfg.RunTokenBudget}, {"taskTokenBudget", cfg.TaskTokenBudget}, {"runTimeoutMinutes", cfg.RunTimeoutMinutes}} {
		if b.v < 0 {
			return fmt.Errorf("%s must not be negative (0 = no limit), got %d", b.name, b.v)
		}
	}
	// 0 would time out every model call at once
	if cfg.ResponseTimeoutSeconds <= 0 {
		return fmt.Errorf("responseTimeoutSeconds must be a positive integer, got %d", cfg.ResponseTimeoutSeconds)
	}
	// the tool timeout bounds every tool call; the turn timeout must leave room for it, or the turn would end at the same
	// moment as the tool and the model would never see the timeout
	if cfg.ToolTimeoutSeconds <= 0 {
		return fmt.Errorf("toolTimeoutSeconds must be a positive integer, got %d", cfg.ToolTimeoutSeconds)
	}
	if cfg.TurnTimeoutSeconds <= 0 {
		return fmt.Errorf("turnTimeoutSeconds must be a positive integer, got %d", cfg.TurnTimeoutSeconds)
	}
	if cfg.TurnTimeoutSeconds < cfg.ToolTimeoutSeconds {
		return fmt.Errorf("turnTimeoutSeconds (%d) must not be less than toolTimeoutSeconds (%d)", cfg.TurnTimeoutSeconds, cfg.ToolTimeoutSeconds)
	}
	// 0 would fail every MCP server at once
	if cfg.McpConnectTimeoutSeconds <= 0 {
		return fmt.Errorf("mcpConnectTimeoutSeconds must be a positive integer, got %d", cfg.McpConnectTimeoutSeconds)
	}
	// checked here, not per tool: MCP tool setup only warns and skips a tool that fails, so a bad cap would silently drop every MCP tool
	if cfg.MCPResultMaxBytes <= 0 {
		return fmt.Errorf("mcpResultMaxBytes must be a positive integer, got %d", cfg.MCPResultMaxBytes)
	}
	// a typo in a safety setting fails setup rather than silently meaning something else
	if cfg.Approval != config.ApprovalAsk && cfg.Approval != config.ApprovalAllowAll {
		return fmt.Errorf("approval must be %q or %q, got %q", config.ApprovalAsk, config.ApprovalAllowAll, cfg.Approval)
	}
	return contextwindow.CheckConfig(cfg) // also run by SetupChatContext; here so info mode reports it too
}

// createSystemMessage builds the system-role chat message that carries the system prompt.
//
// Notes:
//   - Gets a fresh ID and a UTC timestamp on every call.
func createSystemMessage(systemPrompt string) model.ChatMessage {
	return model.ChatMessage{
		Role:      "system",
		Content:   systemPrompt,
		ID:        model.CreateID(),
		Timestamp: time.Now().UTC(),
	}
}
