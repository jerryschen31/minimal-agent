[![Last commit](https://img.shields.io/github/last-commit/jerryschen31/minimal-agent/master)](https://github.com/jerryschen31/minimal-agent/commits)
[![Go](https://img.shields.io/badge/Go-%E2%89%A5%201.26.3-00ADD8?logo=go&logoColor=white)](https://go.dev/dl/)

# minimal-agent

Building a minimal AI agent harness that is easily extensible with third-party tools and harness components. Written in Go.

To clone this repo and start the agent:

```sh
git clone https://github.com/jerryschen31/minimal-agent.git
cd minimal-agent
go run .
```
`go run . -h` lists all of the flags.

If you want to use a remote-hosted LLM, make sure you configure API keys for your LLM of choice. If using a local LLM with Ollama, see `config.local.json` for an example configuration.

### **Notes**

[Running thoughts](THOUGHTS.md)<br>
[Running decisions](DECISIONS.md)<br>
[Running session notes](SESSION.md)<br>

### Current Status
 
Chat, plan and auto modes are built, with traces, digests, approval gates, built-in tools, and token and time budgets. Next: orchestrator mode (i.e., autonomous mode with parallel workers as child processes)

### **Code History**

[MVP 1](mvps/mvp1/)<br>
Barebones ReAct agent harness with subagents and MCP tool support. I planned, coding agent wrote Go code (Fable 5.1). It's actually quite impressive what the coding agent can build one-shot.<br>

[MVP 2](mvps/mvp2/learn/)<br>
I designed and coded over many iterations, with a coding agent as thinking partner and pair programmer (Sonnet 5.5). This epic is where I learned the most about Go programming fundamentals.<br>

[dea1a4f](https://github.com/jerryschen31/minimal-agent/tree/dea1a4f00121598ac380dc81eddb79a270b8620c)<br>
MVP 2 code refactored into main codebase<br>

[e5ba43a](https://github.com/jerryschen31/minimal-agent/tree/e5ba43a6b77e8571d24dcd16df0ab085cbc87ab2)<br>
Added an interactive line editor for a better chat prompt UX and added a debug mode<br>

[b6d73eb](https://github.com/jerryschen31/minimal-agent/tree/b6d73ebd7d312245717a2fcd13987dfe87ee275b)<br>
I planned and guided an agent to build an autonomous mode MVP - works well. I'll use this MVP code as a guide for the full build out.<br>

[993b075](https://github.com/jerryschen31/minimal-agent/tree/993b075794ea82d27fd2a97a28dfd05ae32f447d)<br>
Added agent traces and session summary (digest). I planned and guided, and let coding agents do most of the coding.<br>

[a2259f4](https://github.com/jerryschen31/minimal-agent/tree/a2259f4edfd830483313ce842f22c71e0fb7c3a9)<br>
Added deny / ask approval gates.<br>

[f6db324](https://github.com/jerryschen31/minimal-agent/tree/f6db324228e6b6fe0021970b438fbd41fa6136c7)<br>
Added built-in filesystem and run-command tools, with an eye on being extra careful with any tools that edit files. At this point, I'm thinking this harness is becoming less minimal and more opinionated towards being a harness that is useful when a user wants more fine-grained control and visibility into what the LLMs are actually doing.<br>

[f18ab2a](https://github.com/jerryschen31/minimal-agent/tree/f18ab2a82613f8ad6bbfaddd2e391a5c395fe1b6)<br>
MCP server setup and error hardening<br>

[173e50e](https://github.com/jerryschen31/minimal-agent/tree/173e50ea54b3ee02d7a6fdf96f7e860667f91a68)<br>
Plan mode. A conversation with a planner LLM turns a user-written objective file into a formal plan to be followed by agents. [Objective file format](docs/objective-format.md) and [plan file format](docs/plan-format.md), with ([example objective](examples/objective-example.md), [its plan](examples/objective-example.plan.md)).<br>

[da68363](https://github.com/jerryschen31/minimal-agent/tree/da683636e254627f46c2616043416a874b3c7844)<br>
Autonomous mode v1. Go code handles starting same-process worker agents to execute on tasks from the plan file. After a worker agent deems a task is complete, it passes this info to a director LLM, that decides if/when a task is done. [Auto mode](docs/auto-mode.md) runs a plan unattended with optional approvals, run state tracking and post-crash resume.<br>

[f65d227](https://github.com/jerryschen31/minimal-agent/tree/f65d22740e92b18b728dbc86d98acbd91ec8612a)<br>
Added token usage tracking. This will be important once we implement more extensive autonomous mode.<br>

[23f1538](https://github.com/jerryschen31/minimal-agent/tree/23f1538a545019555d9df1add0895721d5957a59)<br>
Plan mode can now be used to update the objective file, which properly updates the plan file.<br>

