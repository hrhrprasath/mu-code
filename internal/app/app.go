// Package app wires the CLI, the REPL and the session loop together.
package app

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/hrhrprasath/mu-code/internal/agent"
	"github.com/hrhrprasath/mu-code/internal/config"
	"github.com/hrhrprasath/mu-code/internal/filectx"
	"github.com/hrhrprasath/mu-code/internal/llm"
	"github.com/hrhrprasath/mu-code/internal/ui"
)

// Version is stamped at build time with -ldflags "-X .../internal/app.Version=vX".
var Version = "dev"

// ---------------------------------------------------------------------------
// CLI parsing
// ---------------------------------------------------------------------------

type cliOpts struct {
	files   []string
	goal    string
	prompt  string
	think   bool
	version bool
	help    bool
}

func parseArgs(argv []string) cliOpts {
	var opts cliOpts
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		switch {
		case arg == "--file" || arg == "-f":
			if i+1 < len(argv) {
				opts.files = append(opts.files, argv[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--file="):
			opts.files = append(opts.files, arg[len("--file="):])
		case arg == "--goal" || arg == "-g":
			if i+1 < len(argv) {
				opts.goal = argv[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--goal="):
			opts.goal = arg[len("--goal="):]
		case arg == "--prompt" || arg == "-p":
			if i+1 < len(argv) {
				opts.prompt = argv[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--prompt="):
			opts.prompt = arg[len("--prompt="):]
		case arg == "--think":
			opts.think = true
		case arg == "--version" || arg == "-v":
			opts.version = true
		case arg == "--help" || arg == "-h":
			opts.help = true
		case strings.HasPrefix(arg, "-"):
			fmt.Printf("\x1b[33m[warning] unknown flag: %s\x1b[0m\n", arg)
		}
	}
	return opts
}

func printHelp() {
	fmt.Printf(`μ — micro coding agent for local LLMs

Usage:
  mu [options] [--file <path>]...

Examples:
  mu
  mu -g "fix lint errors"
  mu -g "add tests" -p "write tests for main.go"

Options:
  -f, --file <path>   Preload a file into the conversation context (repeatable).
  -g, --goal <text>   Set the session goal directly (skip the interactive prompt).
  -p, --prompt <text> Run a single prompt non-interactively and exit.
  --think              Enable extended reasoning mode (reasoning-capable models only).
  -v, --version        Show version.
  -h, --help           Show this help.

In-session commands:
  /goal                Show the current session goal.
  /goal <new text>     Update the session goal.
  /debug               Show prompt token breakdown and config.
  /exit, /quit         Quit.

Config file: %s
Example config.json:
  {
    "model": "llama3.2:3b",
    "ai_base_url": "http://localhost:11434/v1",
    "num_ctx": 8192,
    "auto_approve": false,
    "think": false
  }

All fields are optional. Env vars (MODEL, AI_BASE_URL, AUTO_APPROVE, etc.)
override the config file when set.
`, config.Path)
}

// ---------------------------------------------------------------------------
// Goal handling
// ---------------------------------------------------------------------------

func normalizeGoal(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) <= config.MaxGoalChars {
		return trimmed, false
	}
	return trimmed[:config.MaxGoalChars], true
}

func promptForInitialGoal() (string, error) {
	for {
		fmt.Printf("What is the goal for this session? (short, one or two sentences)\n\x1b[32m>\x1b[0m ")
		ans, err := ui.ReadLine()
		if err != nil {
			return "", err
		}
		goal, truncated := normalizeGoal(ans)
		if goal == "" {
			fmt.Println("(goal cannot be empty — describe what you want to accomplish this session)")
			continue
		}
		if truncated {
			fmt.Printf("(goal truncated to %d chars to keep it cheap in every request)\n", config.MaxGoalChars)
		}
		return goal, nil
	}
}

// ---------------------------------------------------------------------------
// Yes/no normalization
// ---------------------------------------------------------------------------

var yesWords = map[string]bool{
	"y": true, "yes": true, "yeah": true, "yep": true, "yup": true,
	"sure": true, "ok": true, "okay": true, "confirm": true,
	"confirmed": true, "proceed": true, "go ahead": true,
}

var noWords = map[string]bool{
	"n": true, "no": true, "nope": true, "nah": true, "cancel": true,
	"stop": true, "don't": true, "dont": true, "negative": true,
}

func normalizeYesNo(text string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	if yesWords[lower] {
		return "Yes — go ahead with exactly what you just proposed. Call the tool now; do not ask me to confirm again in words, the tool's own confirmation prompt is the real approval gate."
	}
	if noWords[lower] {
		return "No — do not do what you just proposed. Stop and ask me what I want instead, or propose one different approach."
	}
	return ""
}

func shellEscapeGoal(goal string) string {
	return "'" + strings.ReplaceAll(goal, "'", `'\''`) + "'"
}

func printResumeCommand(goal string) {
	if goal != "" {
		fmt.Printf("\n\x1b[2mResume with: mu -g %s\x1b[0m\n", shellEscapeGoal(goal))
	}
}

// ---------------------------------------------------------------------------
// Entry point
// ---------------------------------------------------------------------------

// Run starts μ-code and blocks until the session ends.
func Run() {
	config.InitPaths()
	opts := parseArgs(os.Args[1:])
	if opts.help {
		printHelp()
		return
	}
	if opts.version {
		fmt.Printf("μ-code v%s\n", Version)
		return
	}

	config.Apply(config.Load())
	config.ApplyEnvOverrides()

	if opts.think {
		config.Think = true
	}

	if config.Model == "" {
		fmt.Printf("\x1b[31mNo model configured.\x1b[0m\n")
		fmt.Printf("Create \x1b[33m%s\x1b[0m with:\n", config.Path)
		fmt.Printf("  { \"model\": \"llama3.2:3b\" }\n")
		fmt.Printf("Or set the \x1b[33mMODEL\x1b[0m env var.\n")
		os.Exit(1)
	}

	llm.ValidateModel()

	history := []llm.Message{llm.SystemMsg(llm.BaseSystemPrompt)}

	for _, filePath := range opts.files {
		result := filectx.LoadFileForContext(filePath)
		msg := filectx.Message(result)
		history = append(history, llm.SystemMsg(msg))

		switch result.Kind {
		case "content":
			fmt.Printf("\x1b[2mloaded %s (%d lines, ~%d tokens)\x1b[0m\n", filePath, result.LineCount, result.EstimatedTokens)
		case "metadata":
			fmt.Printf("\x1b[33mskipped full content of %s: %s\x1b[0m\n", filePath, result.Reason)
		default:
			fmt.Printf("\x1b[31m%s\x1b[0m\n", msg)
		}
	}

	var optsLine []string
	if config.AutoApprove {
		optsLine = append(optsLine, "auto-approve")
	}
	if config.Think {
		optsLine = append(optsLine, "think")
	}
	extra := ""
	if len(optsLine) > 0 {
		extra = " (" + strings.Join(optsLine, ", ") + ")"
	}
	fmt.Printf("\x1b[36m━━━━━━━━━━━━━━━━━━━━━━━━━━━ μ-code ━━━━━━━━━━━━━━━━━━━━━━━━━━━\x1b[0m\n")
	fmt.Printf("\x1b[2mv%s — %s — %s%s\x1b[0m\n", Version, config.Model, config.AIBaseURL, extra)
	fmt.Printf("\x1b[2m/goal · /exit · or just type your request · \x1b[0m\x1b[2m```\x1b[0m\x1b[2m for multi-line input\x1b[0m\n")
	fmt.Printf("\x1b[32m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\x1b[0m\n")

	s := agent.Session{Goal: opts.goal}
	if s.Goal == "" {
		goal, err := promptForInitialGoal()
		if err != nil {
			if err == io.EOF {
				fmt.Println()
				printResumeCommand("")
				return
			}
			fmt.Printf("\n\x1b[31m[error] %s\x1b[0m\n\n", ui.SliceStart(err.Error(), 200))
			return
		}
		s.Goal = goal
	}
	fmt.Printf("\x1b[2mgoal:\x1b[0m %s\n\n", s.Goal)

	if opts.prompt != "" {
		history = append(history, llm.StrMsg(opts.prompt))
		reply, err := agent.Turn(&history, s)
		if err != nil {
			fmt.Printf("\n\x1b[31m[error] %s\x1b[0m\n\n", ui.SliceStart(err.Error(), 200))
		} else {
			fmt.Printf("\n%s %s\n\n", ui.PromptAssistant, reply)
		}
		printResumeCommand(s.Goal)
		return
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		fmt.Println()
		printResumeCommand(s.Goal)
		os.Exit(0)
	}()

	var multiLine *multiLineState

	for {
		if multiLine != nil {
			fmt.Printf("%s··· %s", ui.Dim, ui.Reset)
		} else {
			fmt.Print(ui.PromptUser)
		}

		line, err := ui.ReadLine()
		if err != nil {
			fmt.Println()
			printResumeCommand(s.Goal)
			return
		}
		trimmed := strings.TrimSpace(line)

		if trimmed == "/exit" || trimmed == "/quit" {
			printResumeCommand(s.Goal)
			return
		}

		if multiLine != nil {
			if trimmed == "```" || trimmed == "```"+multiLine.lang {
				multiLine.lines = append(multiLine.lines, "```")
				full := strings.Join(multiLine.lines, "\n")
				multiLine = nil
				handleLine(full, &s)
				continue
			}
			multiLine.lines = append(multiLine.lines, line)
			continue
		}

		if strings.HasPrefix(trimmed, "```") && len(trimmed) > 3 {
			multiLine = &multiLineState{
				lines: []string{"```" + strings.TrimSpace(trimmed[3:])},
				lang:  strings.TrimSpace(trimmed[3:]),
			}
			continue
		}
		if trimmed == "```" {
			multiLine = &multiLineState{lines: []string{"```"}, lang: ""}
			continue
		}

		handleLine(trimmed, &s)
	}
}

type multiLineState struct {
	lines []string
	lang  string
}

func handleLine(text string, s *agent.Session) {
	if text == "/debug" {
		trimmedHistory := llm.TrimHistoryForContext(currentHistory(), s.Goal)
		sysTokens := 0
		turnTokens := 0
		for _, m := range trimmedHistory {
			if m.Role == "system" {
				sysTokens += llm.MessageTokenCount(m)
			} else {
				turnTokens += llm.MessageTokenCount(m)
			}
		}
		total := sysTokens + llm.ToolsTokenEstimate() + turnTokens
		fmt.Printf("model: %s\n", config.Model)
		fmt.Printf("api: %s\n", config.AIBaseURL)
		if config.NumCtx > 0 {
			fmt.Printf("NUM_CTX: %d\n", config.NumCtx)
		} else {
			fmt.Println("NUM_CTX: (not set — using API default, which may be as low as 2048-4096)")
		}
		fmt.Printf("estimated tokens — system+goal: %d, tool schema: %d, kept history: %d\n", sysTokens, llm.ToolsTokenEstimate(), turnTokens)
		fmt.Printf("estimated total prompt tokens: %d  (budget target CONTEXT_TOKEN_BUDGET: %d)\n", total, config.ContextTokenBudget)
		if config.NumCtx == 0 {
			fmt.Println("note: NUM_CTX is unset, so the API is using its own default context window, which may be")
			fmt.Println("      smaller than the estimate above — if responses come back empty, set NUM_CTX explicitly.")
		}
		return
	}

	if text == "/goal" {
		fmt.Printf("current goal: %q\n", s.Goal)
		return
	}
	if strings.HasPrefix(text, "/goal ") {
		goal, truncated := normalizeGoal(text[len("/goal "):])
		if goal == "" {
			fmt.Println("(goal cannot be empty — it was left unchanged)")
		} else {
			s.Goal = goal
			msg := fmt.Sprintf("goal updated: %q", s.Goal)
			if truncated {
				msg += fmt.Sprintf(" (truncated to %d chars)", config.MaxGoalChars)
			}
			fmt.Println(msg)
		}
		return
	}

	if text == "" {
		return
	}

	normalized := normalizeYesNo(text)
	outgoing := text
	if normalized != "" {
		outgoing = normalized
		fmt.Printf("\x1b[2m(sending as: %q)\x1b[0m\n", normalized)
	}

	sessionHistory := &interactiveHistory
	*sessionHistory = append(*sessionHistory, llm.StrMsg(outgoing))
	reply, err := agent.Turn(sessionHistory, *s)
	if err != nil {
		fmt.Printf("\n\x1b[31m[error] %s\x1b[0m\n\n", ui.SliceStart(err.Error(), 200))
	} else {
		fmt.Printf("\n%s %s\n\n", ui.PromptAssistant, reply)
	}
}

var interactiveHistory []llm.Message

func currentHistory() []llm.Message {
	return interactiveHistory
}
