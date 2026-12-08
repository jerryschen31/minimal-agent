package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"sync"

	"github.com/jerryschen31/minimal-agent/mvp5/config"
	"github.com/jerryschen31/minimal-agent/mvp5/model"
	"github.com/jerryschen31/minimal-agent/mvp5/tools/builtin"
)

// ErrEndTurn is returned by a tool's CallTool to end the ReAct turn right after this call: its result is still recorded
// as the tool's message, but the model is not called again for this turn.
// [agent] A "sentinel error", like agent.ErrMaxSteps: callers check it with errors.Is. Used by plan mode's
// propose_plan, where one more model call would only produce an acknowledgement nobody reads.
var ErrEndTurn = errors.New("end turn")

// FileTool is a tool whose calls change files: it can say, from a call's arguments, which paths the call would change.
// [agent] Only the tool knows which of its arguments are paths ("path" for write_file, "source" and "destination" for
// move_file), so it answers this itself. Auto mode's journal hashes those paths before and after the call, so that after
// a crash it can tell whether a cut-off write happened.
type FileTool interface {
	// ChangedPaths returns the absolute paths (symlinks resolved) a call with args would change, checked as the call
	// would check them; a path the call would refuse is an error.
	ChangedPaths(args json.RawMessage) ([]string, error)
}

// Tool interface - Tool is any tool function the model can call (built-in tools for now, an MCP tool later)
// Note that when getting a tools list from an MCP server, the tools will be instantiated as many Tool values, one per listed tool.
type Tool interface {
	GetToolDefinition() model.ToolDef
	CallTool(ctx context.Context, args json.RawMessage) (string, error)
}

// SetupBuiltinTools builds the built-in tools named in cfg.BuiltinTools.
//
// Notes:
//   - cfg.WorkDir, cfg.TraceDir, cfg.StateDir and cfg.DenyPaths make the workspace the file tools share (workDir and
//     below, minus the trace files, auto mode's state folder and deny-listed names).
//   - The workspace and the ignore list are built even when no file tool is enabled, so a bad workDir, traceDir or
//     pattern always fails setup.
//   - "run_command" is set up only when cfg.RunCommands names at least one usable program; otherwise a warning goes to
//     cfg.OutBuffer and the tool is skipped. The reverse (runCommands set, tool not in builtinTools) also warns.
//   - "read_file" and the old spelling "ReadFile" both build the read tool; an unknown name fails setup.
func SetupBuiltinTools(cfg config.Config) ([]Tool, error) {
	deny, err := builtin.NewDenyList(cfg.DenyPaths)
	if err != nil {
		return nil, err
	}
	ignore, err := builtin.NewIgnoreList(cfg.IgnorePaths)
	if err != nil {
		return nil, err
	}
	ws, err := builtin.NewWorkspace(cfg.WorkDir, cfg.TraceDir, cfg.ConfigFile, deny)
	if err != nil {
		return nil, err
	}
	stateDir, err := cfg.ResolveStateDir()
	if err != nil {
		return nil, err
	}
	if err := ws.SetStateDir(stateDir); err != nil {
		return nil, err
	}
	out := cfg.OutBuffer // setup warnings (run_command) go here; nil in a hand-built config means nowhere
	if out == nil {
		out = io.Discard
	}
	tools := []Tool{}
	// add the built-in tools specified in the config
	for _, t := range cfg.BuiltinTools {
		switch t {
		case "read_file", "ReadFile": // the model-facing name, as in deny rules; "ReadFile" is the old spelling, still accepted
			readFile, err := builtin.NewReadFileTool(ws, cfg.ReadFileMaxBytes)
			if err != nil {
				return nil, err
			}
			tools = append(tools, readFile)
		case "list_files":
			listFiles, err := builtin.NewListFilesTool(ws, cfg.MaxSearchFiles, ignore)
			if err != nil {
				return nil, err
			}
			tools = append(tools, listFiles)
		case "search_files":
			searchFiles, err := builtin.NewSearchFilesTool(ws, cfg.MaxSearchFiles, ignore)
			if err != nil {
				return nil, err
			}
			tools = append(tools, searchFiles)
		case "create_directory":
			createDir, err := builtin.NewCreateDirectoryTool(ws)
			if err != nil {
				return nil, err
			}
			tools = append(tools, createDir)
		case "write_file":
			writeFile, err := builtin.NewWriteFileTool(ws)
			if err != nil {
				return nil, err
			}
			tools = append(tools, writeFile)
		case "edit_file":
			editFile, err := builtin.NewEditFileTool(ws)
			if err != nil {
				return nil, err
			}
			tools = append(tools, editFile)
		case "copy_file":
			copyFile, err := builtin.NewCopyFileTool(ws, cfg.CopyFileMaxBytes)
			if err != nil {
				return nil, err
			}
			tools = append(tools, copyFile)
		case "move_file":
			moveFile, err := builtin.NewMoveFileTool(ws)
			if err != nil {
				return nil, err
			}
			tools = append(tools, moveFile)
		case "run_command":
			// no programs listed = nothing to run: skip the tool and say why (a silent skip looks like a broken tool)
			if len(cfg.RunCommands) == 0 {
				fmt.Fprintln(out, `[warning] run_command is in builtinTools but runCommands is empty; run_command is not set up`)
				continue
			}
			runCommand, err := builtin.NewRunCommandTool(ws, cfg.RunCommands, cfg.CommandEnv, cfg.CommandMaxOutputBytes, out)
			if errors.Is(err, builtin.ErrNoCommands) {
				fmt.Fprintln(out, "[warning] none of the runCommands programs can be used; run_command is not set up")
				continue
			}
			if err != nil {
				return nil, err
			}
			tools = append(tools, runCommand)
		// add more built-in tools here as needed
		default:
			return nil, fmt.Errorf("unsupported built-in tool: %s", t)
		}
	}
	if len(cfg.RunCommands) > 0 && !slices.Contains(cfg.BuiltinTools, "run_command") {
		fmt.Fprintln(out, `[warning] runCommands is set but "run_command" is not in builtinTools; the tool is not set up`)
	}
	return tools, nil
}

// SetupToolRegistry creates a tool registry holding the built-in tools followed by the MCP tools.
//
// Notes:
//   - A duplicate or empty tool name across the two lists fails with the error from Register.
func SetupToolRegistry(builtinTools []Tool, mcpTools []Tool) (*ToolRegistry, error) {
	tools := []Tool{}
	// first add the built-in tools (ReadFile Tool to start)
	tools = append(tools, builtinTools...)

	// add the MCP tools specified in the config file
	tools = append(tools, mcpTools...)

	// create a registry from the tools list
	reg, err := NewToolRegistry(tools)
	if err != nil {
		return nil, err
	}
	return reg, nil
}

// tool registry - keeps track of all registered tools that the model can call
type ToolRegistry struct {
	mu       sync.RWMutex         // allows concurrent reads with RLock() - good for frequent-read, rare-write structs (like a tool registry)
	tools    map[string]toolEntry // maps tool names to their corresponding tool entries for O(1) access
	tooldefs []model.ToolDef      // ordered list of registered tool definitions - this is what is sent to the LLM as context - this is better for caching purposes on the model end (order is same each time)
}

// an entry in the tool registry
type toolEntry struct {
	tool Tool
	def  model.ToolDef // captured once, at Register time
}

// NewToolRegistry returns a registry with every tool in tools registered, in order.
//
// Notes:
//   - Stops at the first tool Register refuses (nil, empty name, duplicate name) and returns that error.
func NewToolRegistry(tools []Tool) (*ToolRegistry, error) {
	// initialize an empty tool registry
	reg := &ToolRegistry{
		tools:    make(map[string]toolEntry),
		tooldefs: []model.ToolDef{},
	}
	// then register each tool
	for _, tool := range tools {
		if err := reg.Register(tool); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

// isNilTool reports whether t is nil, including the "typed nil" case.
// [agent] An interface value is a (type, value) pair. `var p *MyTool; var t Tool = p` gives t the
// type *MyTool and the value nil, so `t == nil` is false even though calling a method that
// dereferences the receiver would panic. reflect is the only way to look inside the pair.
// Trade-off: reflect is slower and less obvious than a plain nil check, but this runs only at
// registration (rare), never per request. Downside: a tool that deliberately supports a nil
// receiver would be rejected too; nothing here does.
// func isNilTool(t Tool) bool {
// 	if t == nil {
// 		return true
// 	}
// 	v := reflect.ValueOf(t)
// 	switch v.Kind() {
// 	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
// 		return v.IsNil()
// 	}
// 	return false
// }

// Register adds a new tool to the tool registry. It returns an error if the tool name is empty or if a tool with the
// same name is already registered.
//
// Notes:
//   - Tools that match an existing tool name do NOT overwrite. Lock() is called on writes.
//   - [agent] A nil check catches only a nil interface; a typed nil pointer (e.g. (*MyTool)(nil)) passes and would
//     panic below. Deliberately not handled: nothing here creates one.
//   - The tool's definition is captured once, here, and the sorted definition list is rebuilt.
func (r *ToolRegistry) Register(t Tool) error {
	// if passed Tool is nil, error out
	// [agent] This catches only a nil interface; a typed nil pointer (e.g. (*MyTool)(nil)) passes and would panic below. Deliberately not handled: nothing here creates one.
	if t == nil {
		return fmt.Errorf("cannot register a nil tool")
	}
	toolDef := t.GetToolDefinition()
	toolName := toolDef.Function.Name
	if toolName == "" {
		return fmt.Errorf("tool name cannot be empty")
	}
	// tools that match an existing tool name do NOT overwrite - Lock() is called on writes
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[toolName]; exists {
		return fmt.Errorf("tool with name %q already registered", toolName)
	}
	r.tools[toolName] = toolEntry{
		tool: t,
		def:  toolDef,
	}
	r.rebuildToolDefList()
	return nil
}

// rebuildToolDefList builds / rebuilds the ordered (sorted by name) list of tool definitions for the LLM context,
// assuming that the tool map exists.
//
// Notes:
//   - Since this modifies the registry, ANY method that calls this MUST already hold the write lock (Lock) on the
//     registry.
func (r *ToolRegistry) rebuildToolDefList() {
	r.tooldefs = make([]model.ToolDef, 0, len(r.tools))
	for _, toolEntry := range r.tools {
		r.tooldefs = append(r.tooldefs, toolEntry.def)
	}
	// sort the tool definitions by name to ensure consistent order
	sort.Slice(r.tooldefs, func(i, j int) bool {
		return r.tooldefs[i].Function.Name < r.tooldefs[j].Function.Name
	})
}

// Remove deletes a tool from the registry by name. It returns true if the tool was found and removed, false otherwise.
//
// Notes:
//   - Takes the write lock and rebuilds the sorted definition list when something was removed.
func (r *ToolRegistry) Remove(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[name]; !exists {
		return false
	}
	delete(r.tools, name)
	r.rebuildToolDefList()
	return true
}

// Lookup looks up a tool by name. It returns the tool and true if found, or nil and false otherwise.
//
// Notes:
//   - Takes only the read lock, so lookups can run concurrently.
func (r *ToolRegistry) Lookup(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t.tool, ok
}

// GetToolDefs returns the cached tool definitions, sorted by name.
//
// Notes:
//   - Callers must not modify the returned slice.
func (r *ToolRegistry) GetToolDefs() []model.ToolDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.tooldefs
}
