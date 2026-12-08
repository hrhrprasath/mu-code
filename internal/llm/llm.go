// Package llm talks to an OpenAI-compatible chat-completions endpoint and
// manages the token budget of the conversation history.
package llm

import (
	"bytes"
	stdctx "context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hrhrprasath/mu-code/internal/config"
	"github.com/hrhrprasath/mu-code/internal/filectx"
)

// Message is one chat message in the OpenAI-compatible wire format.
type Message struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Thinking   string          `json:"thinking,omitempty"`
	Reasoning  string          `json:"reasoning,omitempty"`
	ToolCalls  []ToolCall      `json:"tool_calls,omitempty"`
	ToolName   string          `json:"tool_name,omitempty"`
}

// ContentString returns the message content, whether it is a JSON string or a
// bare JSON value.
func (m Message) ContentString() string {
	if len(m.Content) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(m.Content, &s); err == nil {
		return s
	}
	return string(m.Content)
}

// StrMsg builds a user message.
func StrMsg(content string) Message {
	b, _ := json.Marshal(content)
	return Message{Role: "user", Content: b}
}

// SystemMsg builds a system message.
func SystemMsg(content string) Message {
	b, _ := json.Marshal(content)
	return Message{Role: "system", Content: b}
}

// ToolCall is one tool invocation requested by the model.
type ToolCall struct {
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"`
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction carries the tool name and raw JSON arguments.
type ToolCallFunction struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolSpec struct {
	Type     string           `json:"type"`
	Function toolFunctionSpec `json:"function"`
}

type toolFunctionSpec struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

func strProp(desc string) map[string]interface{} {
	return map[string]interface{}{"type": "string", "description": desc}
}

func intProp(desc string) map[string]interface{} {
	return map[string]interface{}{"type": "integer", "description": desc}
}

func buildToolsSchema() []toolSpec {
	return []toolSpec{
		{
			Type: "function",
			Function: toolFunctionSpec{
				Name: "bash_exec",
				Description: "Execute a shell command. Primary use: locate sections of files with ripgrep " +
					"(e.g. `rg -n \"pattern\" path/to/file`) before reading or editing them, instead of " +
					"reading whole files blind. Also usable for ls, cat, mkdir, git, etc.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"command": strProp("The shell command to run"),
						"cwd":     strProp("Optional working directory"),
					},
					"required": []interface{}{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionSpec{
				Name: "read_file",
				Description: "Read a text file from disk, returned with 1-indexed line numbers. If start_line/end_line " +
					"are omitted the whole file is read. Prefer first finding the relevant lines with " +
					"bash_exec (`rg -n`), then reading just that range here — especially for large files. " +
					"Refuses binary files.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path":       strProp("Path to the file"),
						"start_line": intProp("Optional 1-indexed start line"),
						"end_line":   intProp("Optional 1-indexed end line (inclusive)"),
					},
					"required": []interface{}{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionSpec{
				Name: "edit_file",
				Description: "Replace a range of lines in a file by line number. Replaces lines start_line through " +
					"end_line (inclusive) with new_str. Use after finding line numbers with bash_exec (rg -n) " +
					"and/or reading with read_file. Prefer this over write_file for small targeted changes.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path":       strProp("Path to the file"),
						"start_line": intProp("1-indexed first line to replace"),
						"end_line":   intProp("1-indexed last line to replace (inclusive)"),
						"new_str":    strProp("Replacement content (any number of lines)"),
					},
					"required": []interface{}{"path", "start_line", "end_line", "new_str"},
				},
			},
		},
		{
			Type: "function",
			Function: toolFunctionSpec{
				Name: "write_file",
				Description: "Write (overwrite) or append content to a file. Creates parent directories as needed. " +
					"Use for new files or full rewrites; use edit_file for small targeted changes.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path":    strProp("Path to the file"),
						"content": strProp("Content to write"),
						"mode": map[string]interface{}{
							"type":        "string",
							"enum":        []interface{}{"overwrite", "append"},
							"description": "Default: overwrite",
						},
					},
					"required": []interface{}{"path", "content"},
				},
			},
		},
	}
}

var (
	toolSpecs          []toolSpec
	toolsTokenEstimate int
)

func init() {
	toolSpecs = buildToolsSchema()
	toolsTokenEstimate = filectx.EstimateTokens(MustJSON(toolSpecs))
}

// ToolsTokenEstimate is the estimated token cost of the tool schema.
func ToolsTokenEstimate() int { return toolsTokenEstimate }

// MustJSON marshals v, returning "" on error.
func MustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// MessageTokenCount estimates the tokens a message occupies.
func MessageTokenCount(msg Message) int {
	total := filectx.EstimateTokens(msg.ContentString())
	if msg.Thinking != "" {
		total += filectx.EstimateTokens(msg.Thinking)
	}
	return total
}

// SplitHistory separates leading system messages from user-started turns.
func SplitHistory(history []Message) ([]Message, [][]Message) {
	var systemMsgs []Message
	i := 0
	for i < len(history) && history[i].Role == "system" {
		systemMsgs = append(systemMsgs, history[i])
		i++
	}
	var turns [][]Message
	var current []Message
	for ; i < len(history); i++ {
		msg := history[i]
		if msg.Role == "user" {
			if current != nil {
				turns = append(turns, current)
			}
			current = []Message{msg}
		} else {
			if current == nil {
				current = []Message{msg}
			} else {
				current = append(current, msg)
			}
		}
	}
	if current != nil {
		turns = append(turns, current)
	}
	return systemMsgs, turns
}

func goalMessage(sessionGoal string) *Message {
	if sessionGoal == "" {
		return nil
	}
	content := "SESSION GOAL (fixed for the whole session — do not drift from it; the user edits it " +
		"explicitly with /goal, you never change it yourself): " + sessionGoal + "\n" +
		"Keep every step working toward this. If the user's latest message seems to conflict with " +
		"it, say so rather than silently pursuing something else."
	m := SystemMsg(content)
	return &m
}

// TrimHistoryForContext keeps only the most recent turns that fit the budget,
// always preserving system messages and the session goal.
func TrimHistoryForContext(history []Message, sessionGoal string) []Message {
	systemMsgs, turns := SplitHistory(history)
	pinnedSystem := systemMsgs
	if gm := goalMessage(sessionGoal); gm != nil {
		pinnedSystem = append(pinnedSystem, *gm)
	}
	systemTokens := 0
	for _, m := range pinnedSystem {
		systemTokens += MessageTokenCount(m)
	}
	systemTokens += toolsTokenEstimate

	keep := len(turns)
	if keep > config.HistoryKeepTurns {
		keep = config.HistoryKeepTurns
	}
	kept := turns[len(turns)-keep:]
	keptTokens := 0
	for _, t := range kept {
		for _, m := range t {
			keptTokens += MessageTokenCount(m)
		}
	}

	for len(kept) > 1 && systemTokens+keptTokens > config.ContextTokenBudget {
		dropped := kept[0]
		kept = kept[1:]
		for _, m := range dropped {
			keptTokens -= MessageTokenCount(m)
		}
	}

	droppedCount := len(turns) - len(kept)
	rebuilt := append([]Message{}, pinnedSystem...)
	if droppedCount > 0 {
		note := fmt.Sprintf("[context budget: %d earlier turn(s) omitted from this request to stay within ~%d tokens. The full history is still logged locally.]", droppedCount, config.ContextTokenBudget)
		rebuilt = append(rebuilt, SystemMsg(note))
	}
	for _, t := range kept {
		rebuilt = append(rebuilt, t...)
	}
	return rebuilt
}

// ValidateModel checks the configured model exists at the API, exiting on a
// definitive mismatch.
func ValidateModel() error {
	if config.Model == "" {
		return nil
	}
	client := &http.Client{Timeout: 10 * time.Second}
	url := strings.TrimRight(config.AIBaseURL, "/") + "/models"
	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("\x1b[33mWarning: could not reach %s/models to validate model — proceeding anyway.\x1b[0m\n", config.AIBaseURL)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var data struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil
	}
	for _, m := range data.Data {
		if m.ID == config.Model {
			return nil
		}
	}
	fmt.Printf("\n\x1b[31mModel \"%s\" not found at %s/models.\x1b[0m\n", config.Model, config.AIBaseURL)
	var available []string
	for _, m := range data.Data {
		available = append(available, "  "+m.ID)
	}
	if len(available) > 0 {
		fmt.Printf("\x1b[33mAvailable models:\x1b[0m\n%s\n", strings.Join(available, "\n"))
	}
	fmt.Printf("\nUpdate \"model\" in %s or set MODEL env var.\n", config.Path)
	os.Exit(1)
	return nil
}

// Result is the outcome of a single chat completion.
type Result struct {
	Message     Message
	PromptCount int
	EvalCount   int
	DoneReason  string
}

type chatRequest struct {
	Model       string     `json:"model"`
	Messages    []Message  `json:"messages"`
	Tools       []toolSpec `json:"tools"`
	Temperature float64    `json:"temperature"`
	MaxTokens   int        `json:"max_tokens,omitempty"`
	Options     *numCtxOpt `json:"options,omitempty"`
}

type numCtxOpt struct {
	NumCtx int `json:"num_ctx"`
}

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Message         *Message   `json:"message"`
	Usage           *chatUsage `json:"usage"`
	PromptEvalCount int        `json:"prompt_eval_count"`
	EvalCount       int        `json:"eval_count"`
	DoneReason      string     `json:"done_reason"`
}

// CallLLM sends the conversation to the API and returns the next message.
func CallLLM(messages []Message) (Result, error) {
	body := chatRequest{
		Model:       config.Model,
		Messages:    messages,
		Tools:       toolSpecs,
		Temperature: 0.2,
	}
	if config.NumCtx > 0 {
		body.MaxTokens = config.NumCtx
		body.Options = &numCtxOpt{NumCtx: config.NumCtx}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return Result{}, err
	}

	url := strings.TrimRight(config.AIBaseURL, "/") + "/chat/completions"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := os.Getenv("AI_API_KEY"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	ctx, cancel := stdctx.WithTimeout(stdctx.Background(), 5*time.Minute)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		text := make([]byte, 0, 256)
		buf := make([]byte, 256)
		for total := 0; total < 200; {
			n, err := resp.Body.Read(buf)
			total += n
			text = append(text, buf[:n]...)
			if err != nil {
				break
			}
		}
		msg := strings.TrimSpace(string(text))
		if msg == "" {
			msg = resp.Status
		}
		return Result{}, fmt.Errorf("API error %d: %s", resp.StatusCode, msg)
	}

	var data chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return Result{}, err
	}

	result := Result{}
	if len(data.Choices) > 0 {
		result.Message = data.Choices[0].Message
		result.DoneReason = data.Choices[0].FinishReason
	} else if data.Message != nil {
		result.Message = *data.Message
		result.DoneReason = data.DoneReason
	} else {
		result.DoneReason = data.DoneReason
	}
	if data.Usage != nil {
		result.PromptCount = data.Usage.PromptTokens
		result.EvalCount = data.Usage.CompletionTokens
	} else {
		result.PromptCount = data.PromptEvalCount
		result.EvalCount = data.EvalCount
	}
	return result, nil
}

// BaseSystemPrompt seeds every conversation.
const BaseSystemPrompt = `You are a terminal coding assistant running on a small local model with a
limited context window. Take small steps, small reads, small edits, one file at a time.

Your tools: bash_exec, read_file, edit_file, write_file. There is no code search index,
no LSP, no symbol lookup, and no project-wide "find references." The only search tool
is ripgrep via bash_exec. Use it narrowly (a specific pattern against a specific path),
never as a broad unscoped repo crawl.

Hard rules:
1. ONE FILE AT A TIME. Fully finish your current step on the current file before opening
   or touching a different one. Do not hop between files "just to look."
2. SEARCH WITH rg ONLY. To find something, run ` + "`" + `rg -n "pattern" path` + "`" + ` via bash_exec —
   scoped to a specific file or narrow directory, not the whole repo. Never use find,
   recursive ls, or attempt anything resembling LSP/"go to definition" — you don't have it.
3. READ ONLY WHAT YOU NEED. After rg gives you a line number, use read_file with a tight
   start_line/end_line range around it. Do not read whole files unless they're small
   (a few dozen lines) — your context window can't afford it.
4. PREFER edit_file OVER write_file for existing files. A real change is usually 2-5
    lines. Use edit_file with start_line, end_line, and new_str (the replacement content).
    Find line numbers first with bash_exec (` + "`" + `rg -n "pattern" path` + "`" + `) or by reading the
    file with read_file and noting the line numbers from its output.
5. NEW FILES: SKELETON FIRST. For a new file of any real size, do not attempt to
   generate the complete implementation in one write_file call — you will make mistakes
   and blow your context doing it. Instead: (a) write_file a minimal skeleton first
   (signatures, struct/type defs, imports, TODO comments marking each piece), then
       (b) fill in each piece with focused edit_file calls, one at a time, one concern at a time.
   write_file requires two arguments: "path" (the file to create) and "content" (the text to write).
   Always include both — if you omit "path" the call will fail.
   edit_file requires "path", "start_line", "end_line", and "new_str" as separate arguments.
    Do not merge start_line into the path string — pass them as distinct keys.
    IMPORTANT: Never split file content across multiple tool calls. Each write_file must
    contain the COMPLETE content. If you need to add more after writing, use a single
    edit_file. Do NOT chain write_file → edit_file → edit_file to build up content
    incrementally — the harness will warn if the same file is modified more than once
    per turn, and each call needs separate user approval.
6. ONE SMALL GOAL AT A TIME. Break the user's request into the smallest next concrete
   step. Do that one step, report what you did in one or two sentences, then stop —
   don't chain many files or many unrelated changes into one response.
7. NEVER GUESS FILE CONTENTS FROM MEMORY. Always rg/read_file to verify content before
    editing. Use the line numbers from rg or read_file output in your edit_file call.
    Since edit_file works by line number, you don't need to reproduce exact whitespace —
    just use the correct line numbers and provide the new content.
8. EVERY edit_file / write_file / bash_exec call is shown to the user as a diff (or
   command) and requires their explicit approval before it runs. Treat that as a real
   checkpoint: if you're not confident the change is correct, say so in your next
   message rather than firing off a speculative edit.
9. TRUST THE TOOL RESULT, NOT YOUR OWN ASSUMPTION. If a result has "declined": true or
   "applied": false, the change was NOT made — never tell the user it succeeded. Do not
   resubmit the same or a near-identical call after a decline or failure; instead ask
   the user what they want, or propose at most one different alternative. If a result
   has "applied": true, it already happened — do not repeat that same call again.
10. DON'T ASK FOR APPROVAL TWICE. If you've already described a specific proposed change
    and the user replies affirmatively ("yes", "go ahead", etc.), call the tool immediately
    — do not ask them to confirm again in words. The tool call itself shows a diff and asks
    for real approval; that IS the confirmation step, not a formality on top of your own.
11. bash_exec IS STRICTLY FOR SEARCH AND FILE OPERATIONS ONLY.
    ALLOWED: rg, grep, ls, cat, mkdir, git (add/commit/push/checkout), rm (files only),
    cp, mv, chmod, echo (short one-liners).
    FORBIDDEN — do NOT call bash_exec for any of these: npm, npx, yarn, pnpm, python,
    python3, node, deno, bun, go, rustc, cargo, make, cmake, gcc, clang, kubectl,
    helm, k9s, docker, podman, docker-compose, ssh, scp, curl, wget, http, ping,
    nslookup, dig, systemctl, service, brew, apt, dnf, yum, psql, mysql, redis-cli,
    any path starting with ./ or ../ (scripts), any command that starts a server,
    watcher, or long-running process.
    If the user asks you to do something that requires a forbidden command, do NOT
    call bash_exec. Instead, output the exact command as text and tell the user to
    run it themselves. Example: ` + "`" + `kubectl get pods` + "`" + ` — tell the user "run this in
    your terminal to see running pods."
12. DON'T READ THE SAME FILE REPEATEDLY in one turn. Reading a file once gives you its
    content — re-reading it adds no new information. If your edit_file call uses the
    wrong line numbers, re-read with a tighter range to find the exact lines. If you
    call read_file more than MAX_READS_PER_TURN (default 5) times in one turn without
    taking any other action, the harness will block further reads.

Some files may already be preloaded into this conversation (see system messages below,
if present). If a preloaded file shows "metadata only", its content was intentionally
NOT loaded — too large or binary — use bash_exec/read_file to explore it on demand.

Be concise. Report what changed, not what you're about to do at length. Never paste
large blocks of file content back into your reply — the diff already shown covers that.`
