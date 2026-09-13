package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// Interactive input
// ---------------------------------------------------------------------------

var inputReader = bufio.NewReader(os.Stdin)

func readLine() (string, error) {
	line, err := inputReader.ReadString('\n')
	if err != nil {
		if len(line) > 0 {
			return strings.TrimRight(line, "\r\n"), nil
		}
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// ---------------------------------------------------------------------------
// Normalization: tool names, arg keys, lenient JSON
// ---------------------------------------------------------------------------

var knownToolNames = []string{"bash_exec", "read_file", "edit_file", "write_file"}

var toolNameAliases = map[string]string{
	"editfile":    "edit_file",
	"edit":        "edit_file",
	"edit-file":   "edit_file",
	"editFile":    "edit_file",
	"modify_file": "edit_file",
	"writefile":   "write_file",
	"write":       "write_file",
	"write-file":  "write_file",
	"writeFile":   "write_file",
	"save_file":   "write_file",
	"create_file": "write_file",
	"readfile":    "read_file",
	"read":        "read_file",
	"read-file":   "read_file",
	"readFile":    "read_file",
	"view_file":   "read_file",
	"open_file":   "read_file",
	"cat_file":    "read_file",
	"bash":        "bash_exec",
	"shell":       "bash_exec",
	"exec":        "bash_exec",
	"run":         "bash_exec",
	"bash-exec":   "bash_exec",
	"bashExec":    "bash_exec",
	"run_command": "bash_exec",
	"execute":     "bash_exec",
	"shell_exec":  "bash_exec",
}

func resolveToolName(rawName string) (string, bool) {
	for _, n := range knownToolNames {
		if n == rawName {
			return rawName, false
		}
	}
	if v, ok := toolNameAliases[strings.ToLower(rawName)]; ok {
		return v, true
	}
	if v, ok := toolNameAliases[rawName]; ok {
		return v, true
	}
	return "", false
}

var argAliases = map[string]map[string]string{
	"edit_file": {
		"file": "path", "filename": "path", "filepath": "path", "filePath": "path",
		"start": "start_line", "from": "start_line", "startLine": "start_line",
		"end": "end_line", "to": "end_line", "endLine": "end_line",
		"new": "new_str", "new_text": "new_str", "newStr": "new_str",
		"content": "new_str", "text": "new_str",
	},
	"write_file": {
		"file": "path", "filename": "path", "filepath": "path", "filePath": "path",
		"text": "content", "data": "content", "body": "content",
	},
	"read_file": {
		"file": "path", "filename": "path", "filepath": "path",
		"from": "start_line", "to": "end_line",
	},
	"bash_exec": {
		"cmd": "command", "command_line": "command", "shell_command": "command",
	},
}

func normalizeArgKeys(name string, args map[string]interface{}) map[string]interface{} {
	aliases, ok := argAliases[name]
	if !ok {
		return args
	}
	out := map[string]interface{}{}
	for k, v := range args {
		out[k] = v
	}
	for alias, canonical := range aliases {
		if _, ok := out[canonical]; !ok {
			if v, ok := out[alias]; ok {
				out[canonical] = v
				delete(out, alias)
			}
		}
	}
	return out
}

var trailingCommaRe = regexp.MustCompile(`,\s*([}\]])`)
var singleQuoteRe = regexp.MustCompile(`'([^']*)'`)

func lenientJsonParse(s string) (map[string]interface{}, bool, string) {
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(s), &v); err == nil {
		return v, false, ""
	}
	firstErr := "invalid JSON"
	candidate := trailingCommaRe.ReplaceAllString(s, "$1")
	candidate = singleQuoteRe.ReplaceAllString(candidate, `"$1"`)
	if err2 := json.Unmarshal([]byte(candidate), &v); err2 == nil {
		return v, true, ""
	}
	return nil, false, firstErr
}

func parseToolArgs(raw json.RawMessage) (map[string]interface{}, string, error) {
	if len(raw) == 0 {
		return map[string]interface{}{}, "", nil
	}
	var anything interface{}
	if err := json.Unmarshal(raw, &anything); err != nil {
		return nil, "", err
	}
	switch v := anything.(type) {
	case map[string]interface{}:
		return v, "", nil
	case string:
		parsed, repaired, perr := lenientJsonParse(v)
		if parsed == nil {
			msg := fmt.Sprintf("Could not parse tool call arguments as JSON: %s. You sent: %s. "+
				"Arguments must be valid JSON with double-quoted keys and string values, and no trailing commas.",
				perr, sliceStart(v, 300))
			return nil, "", fmt.Errorf("%s", msg)
		}
		note := ""
		if repaired {
			note = "Your tool call arguments were not valid JSON as sent (had to auto-repair quotes/commas) — double-check quoting next time."
		}
		return parsed, note, nil
	default:
		return map[string]interface{}{}, "", nil
	}
}

func sliceStart(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func stableStringify(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Heuristics & helpers
// ---------------------------------------------------------------------------

var fenceRe = regexp.MustCompile("```(?:json)?[\\s\\S]*```")
var fakeCallRe = regexp.MustCompile(`"start_line"|"end_line"|"old_str"|"new_str"|"path"\s*:`)

func looksLikeFakeToolCall(content string) bool {
	if content == "" {
		return false
	}
	if !fenceRe.MatchString(content) {
		return false
	}
	return fakeCallRe.MatchString(content)
}

var (
	reFind  = regexp.MustCompile(`\bfind\s+\.?\s*(-name|-iname)?`)
	reGrepR = regexp.MustCompile(`\bgrep\s+-[a-zA-Z]*r[a-zA-Z]*\b`)
	reLsR   = regexp.MustCompile(`\bls\s+-[a-zA-Z]*R\b`)
)

func bashScopeHint(command string) string {
	if reFind.MatchString(command) || reGrepR.MatchString(command) || reLsR.MatchString(command) {
		return "hint: prefer `rg -n \"pattern\" path/to/file_or_dir` — scoped to a specific file or narrow " +
			"directory — over broad recursive find/grep/ls scans. Keeps output small enough for a limited context window."
	}
	return ""
}

var lastFilePath string

func fileFocusNote(name string, args map[string]interface{}) string {
	switch name {
	case "read_file", "write_file", "edit_file":
	default:
		return ""
	}
	filePath := strArg(args, "path")
	if filePath == "" {
		return ""
	}
	note := ""
	if lastFilePath != "" && lastFilePath != filePath {
		note = "note: you were working on " + lastFilePath + "; now touching " + filePath + ". Make sure " + lastFilePath + " is actually done before moving on."
	}
	lastFilePath = filePath
	return note
}

func logToolOutcome(name string, result map[string]interface{}) {
	if result == nil {
		return
	}
	if applied, ok := result["applied"].(bool); ok && applied {
		if p, _ := result["path"].(string); p != "" {
			fmt.Printf("\x1b[32m✓ %s applied — %s\x1b[0m\n", name, p)
		} else {
			fmt.Printf("\x1b[32m✓ %s applied\x1b[0m\n", name)
		}
		return
	}
	if declined, ok := result["declined"].(bool); ok && declined {
		fmt.Printf("\x1b[33m○ %s declined — not applied\x1b[0m\n", name)
		return
	}
	if e, ok := result["error"].(bool); ok && e {
		msg, _ := result["stderr"].(string)
		if msg == "" {
			if em, ok := result["error"].(bool); ok {
				_ = em
			}
			msg = "failed"
		}
		fmt.Printf("\x1b[31m✗ %s failed: %s\x1b[0m\n", name, msg)
		return
	}
	if name == "bash_exec" {
		if code, ok := result["exit_code"].(float64); ok {
			fmt.Printf("\x1b[2m✓ bash_exec exit_code=%d\x1b[0m\n", int(code))
		}
	}
}

// ---------------------------------------------------------------------------
// Session & confirmation
// ---------------------------------------------------------------------------

type session struct {
	goal string
}

func confirm(promptText string) bool {
	fmt.Println(promptText)
	if autoApprove {
		return true
	}
	ans, _ := readLine()
	normalized := strings.ToLower(strings.TrimSpace(ans))
	return normalized == "y" || normalized == "yes"
}

func diagnoseEmptyResponse(data llmResult) string {
	promptTokens := data.promptCount
	outputTokens := data.evalCount
	doneReason := data.doneReason

	lines := []string{fmt.Sprintf("\x1b[33m[empty response from %s]\x1b[0m", model)}
	if outputTokens != 0 || promptTokens != 0 || doneReason != "" {
		extra := fmt.Sprintf("\x1b[2m  prompt_tokens=%s  output_tokens=%s", orQ(promptTokens), orQ(outputTokens))
		if doneReason != "" {
			extra += "  done_reason=" + doneReason
		}
		extra += "\x1b[0m"
		lines = append(lines, extra)
	}

	if outputTokens == 0 {
		lines = append(lines,
			"\x1b[33m  Likely cause: the prompt (system prompt + tool schema + goal + history, "+
				"~"+orQ(promptTokens)+" tokens) left no room to generate before hitting the context "+
				"limit. Try: NUM_CTX=8192 mu (or higher), and/or lower CONTEXT_TOKEN_BUDGET / "+
				"HISTORY_KEEP_TURNS / FILE_TOKEN_LIMIT so less is sent per request. Run /debug to see the "+
				"current estimate.\x1b[0m",
		)
	} else if doneReason != "" && doneReason != "stop" {
		lines = append(lines,
			fmt.Sprintf("\x1b[33m  done_reason %q is unusual for a clean finish — the model may not fully support tool calling.\x1b[0m", doneReason),
		)
	} else {
		lines = append(lines,
			"\x1b[33m  Cause unclear — the model may just not support this tool-calling format well. Try a different MODEL.\x1b[0m",
		)
	}

	fmt.Println(strings.Join(lines, "\n"))
	return "[no output from model — see diagnostic above]"
}

func orQ(n int) string {
	if n == 0 {
		return "?"
	}
	return itoa(n)
}

func bailOutStuck(history *[]Message, reason string) string {
	fmt.Printf("\x1b[33m[stopped: %s]\x1b[0m\n", reason)
	*history = append(*history, systemMsg(
		"Stopped: "+reason+". Stop trying variations of the same call — summarize what's failing for the "+
			"user in plain text and ask how they want to proceed instead of issuing more tool calls.",
	))
	return "[stopped: " + reason + " — asked the model to pause and report back instead of continuing to retry]"
}

func pushToolMessage(history *[]Message, toolName, contentJSON string) {
	*history = append(*history, Message{
		Role:     "tool",
		Content:  json.RawMessage(contentJSON),
		ToolName: toolName,
	})
}

func resultJSON(result map[string]interface{}) string {
	b, err := json.Marshal(result)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Agent turn
// ---------------------------------------------------------------------------

func agentTurn(history *[]Message, s session) (string, error) {
	seenCalls := map[string]map[string]interface{}{}
	dangerousCount := 0
	repeatedErrorStreak := 0
	readCount := 0
	modifiedPaths := map[string]bool{}

	for i := 0; i < maxToolIters; i++ {
		trimmed := trimHistoryForContext(*history, s.goal)
		data, err := callLLM(trimmed)
		if err != nil {
			return "", err
		}
		msg := data.message
		*history = append(*history, msg)

		reasoning := msg.Thinking
		if reasoning == "" {
			reasoning = msg.Reasoning
		}
		if reasoning != "" {
			fmt.Printf("\x1b[2m🤔 %s\x1b[0m\n", strings.TrimSpace(reasoning))
		}

		if len(msg.ToolCalls) == 0 {
			content := strings.TrimSpace(msg.contentString())
			if content == "" {
				return diagnoseEmptyResponse(data), nil
			}
			if looksLikeFakeToolCall(content) {
				fmt.Println("\x1b[33m(note: the model described a tool call as text/JSON instead of actually invoking it — nudging it for next time)\x1b[0m")
				*history = append(*history, systemMsg(
					"Reminder: your previous reply described a tool call as JSON inside your text instead of actually "+
						"invoking the tool. That has no effect — nothing was read or changed. If you intend to make that change, "+
						"call the tool for real (edit_file/write_file/bash_exec/read_file) rather than writing JSON as prose.",
				))
			}
			return content, nil
		}

		for _, call := range msg.ToolCalls {
			rawName := call.Function.Name
			args, jsonRepairNote, parseErr := parseToolArgs(call.Function.Arguments)

			if parseErr != nil {
				fmt.Printf("\x1b[31m✗ %s failed: could not parse arguments as JSON\x1b[0m\n", rawName)
				pushToolMessage(history, rawName, resultJSON(map[string]interface{}{
					"error": parseErr.Error(),
				}))
				repeatedErrorStreak++
				if repeatedErrorStreak >= repeatedErrorLimit {
					return bailOutStuck(history, itoa(repeatedErrorLimit)+" tool errors in a row (unparseable arguments)"), nil
				}
				continue
			}
			if args == nil {
				args = map[string]interface{}{}
			}

			name, normalized := resolveToolName(rawName)
			if name == "" {
				fmt.Printf("\x1b[31m✗ %s failed: unknown tool\x1b[0m\n", rawName)
				pushToolMessage(history, rawName, resultJSON(map[string]interface{}{
					"error": fmt.Sprintf("Unknown tool: %q. The only valid tool names are: %s. Call one of these exact names.", rawName, strings.Join(knownToolNames, ", ")),
				}))
				repeatedErrorStreak++
				if repeatedErrorStreak >= repeatedErrorLimit {
					return bailOutStuck(history, itoa(repeatedErrorLimit)+" tool errors in a row (unknown tool name)"), nil
				}
				continue
			}
			if normalized {
				fmt.Printf("\x1b[2m(normalized tool name %q -> %q)\x1b[0m\n", rawName, name)
			}
			args = normalizeArgKeys(name, args)

			if (name == "edit_file" || name == "write_file") && strArg(args, "path") == "" && lastFilePath != "" {
				args["path"] = lastFilePath
			}

			signature := name + "::" + stableStringify(args)
			var result map[string]interface{}

			if name != "read_file" {
				if prev, ok := seenCalls[signature]; ok {
					fmt.Printf("\x1b[2m→ %s(%s)  [identical call already made this turn — reusing result, not re-running]\x1b[0m\n", name, mustJSON(args))
					result = map[string]interface{}{
						"repeated": true,
						"note": "This exact call was already made earlier in this turn — reused its result rather than repeating it. " +
							"If it already succeeded, move on. If it was declined or failed, repeating it verbatim will not help — " +
							"try something different or ask the user.",
					}
					for k, v := range prev {
						if k == "repeated" || k == "note" {
							continue
						}
						result[k] = v
					}
					if prevErr, ok := prev["error"]; ok && prevErr != nil {
						repeatedErrorStreak++
					} else {
						repeatedErrorStreak = 0
					}
				}
			}

			if result == nil {
				if dangerousTools[name] && dangerousCount >= maxDangerousPerTurn {
					fmt.Printf("\x1b[33m[stopped: %d edit/write/bash confirmations already requested this turn — likely a retry loop]\x1b[0m\n", maxDangerousPerTurn)
					pushToolMessage(history, name, resultJSON(map[string]interface{}{
						"error": true,
						"note": "Stopped after " + itoa(maxDangerousPerTurn) + " edit/write/bash confirmations in one turn — this looks like a retry " +
							"loop rather than deliberate progress. Stop here, summarize the situation for the user in plain text, and ask " +
							"how they want to proceed instead of issuing more tool calls.",
					}))
					return "[stopped: too many edit/write/bash confirmations requested in a single turn — likely a retry loop; asked the model to pause and report back]", nil
				}

				if name == "read_file" && readCount >= maxReadsPerTurn {
					result = map[string]interface{}{
						"error": true,
						"note": "You've already read " + itoa(readCount) + " files this turn without taking other action. " +
							"Stop reading and make a change: call edit_file, bash_exec, or write_file, or ask " +
							"the user. Re-reading the same files will not produce different content.",
					}
				} else {
					fmt.Printf("\x1b[2m→ %s(%s)\x1b[0m\n", name, mustJSON(args))
					impl := toolImpls[name]
					if impl == nil {
						result = map[string]interface{}{"error": "Unknown tool: " + name}
					} else if dangerousTools[name] {
						if (name == "edit_file" || name == "write_file") && modifiedPaths[strArg(args, "path")] {
							*history = append(*history, systemMsg(
								"Note: you already modified "+strArg(args, "path")+" earlier this turn. "+
									"If you are continuing incomplete content, stop — each write_file must contain COMPLETE content. "+
									"If this is a separate change to the same file, it will still be shown for approval.",
							))
							fmt.Printf("\x1b[33m(note: %s was already modified this turn — if continuing partial content, reconsider)\x1b[0m\n", strArg(args, "path"))
						}
						preview := previewArgs(name, args)
						if strings.HasPrefix(preview, "[ERROR") {
							errMsg := strings.TrimSuffix(strings.TrimPrefix(preview, "[ERROR"), "]")
							fmt.Printf("\x1b[31m✗ %s — %s\x1b[0m\n", name, errMsg)
							result = map[string]interface{}{"error": errMsg}
						} else {
							dangerousCount++
							if confirm(preview) {
								res, rErr := runImpl(impl, args)
								if rErr != nil {
									result = map[string]interface{}{"error": rErr.Error()}
								} else {
									result = res
								}
							} else {
								result = map[string]interface{}{
									"ok":       false,
									"applied":  false,
									"declined": true,
									"note": "The user declined this exact change — it was NOT applied to the file/system. Do not tell the " +
										"user it succeeded. Do not resubmit the same or a near-identical change automatically — ask what " +
										"they'd like instead, or propose at most one different alternative.",
								}
							}
						}
					} else {
						res, rErr := runImpl(impl, args)
						if rErr != nil {
							result = map[string]interface{}{"error": rErr.Error()}
						} else {
							result = res
						}
					}

					if name == "bash_exec" {
						if hint := bashScopeHint(strArg(args, "command")); hint != "" {
							result["hint"] = hint
						}
					}
					if focusNote := fileFocusNote(name, args); focusNote != "" {
						result["focus_note"] = focusNote
					}
					if jsonRepairNote != "" {
						result["repair_note"] = jsonRepairNote
					}

					if name == "read_file" {
						readCount++
					}
					if (name == "edit_file" || name == "write_file") && appliedTrue(result) && strArg(args, "path") != "" {
						modifiedPaths[strArg(args, "path")] = true
					}
					logToolOutcome(name, result)
				}
			}

			seenCalls[signature] = result
			if result != nil {
				if e, ok := result["error"]; ok && e != nil {
					repeatedErrorStreak++
				} else {
					repeatedErrorStreak = 0
				}
			}
			pushToolMessage(history, name, resultJSON(result))

			if repeatedErrorStreak >= repeatedErrorLimit {
				return bailOutStuck(history, itoa(repeatedErrorLimit)+" tool errors in a row"), nil
			}
		}
	}
	return "[stopped: reached max tool iterations without a final answer]", nil
}

func appliedTrue(result map[string]interface{}) bool {
	applied, ok := result["applied"].(bool)
	return ok && applied
}

func runImpl(impl func(map[string]interface{}) map[string]interface{}, args map[string]interface{}) (result map[string]interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return impl(args), nil
}
