#!/usr/bin/env node
/**
 * μ — micro coding agent for local LLMs.
 *
 * Design split:
 *   - Top-tier models plan and break down feature requests.
 *   - μ executes atomic single-file steps locally.
 *
 * Configured via ~/.mu-code/config.json. Env vars override the file.
 * No env vars required — just install and run.
 */

"use strict";

const fs = require("fs");
const path = require("path");
const readline = require("readline");
const { execSync } = require("child_process");

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

const CONFIG_DIR = path.join(require("os").homedir(), ".mu-code");
const CONFIG_PATH = path.join(CONFIG_DIR, "config.json");

const BASH_TIMEOUT_MS = 30000;
const CHARS_PER_TOKEN = 4;
const FILE_SNIFF_BYTES = 8192;
const VERSION = "0.1.0-beta.1";

let AI_BASE_URL = "http://localhost:11434/v1";
let MODEL = null;
let AUTO_APPROVE = false;
let THINK = false;
let MAX_OUTPUT_CHARS = 3000;
let MAX_TOOL_ITERS = 12;
let MAX_DANGEROUS_PER_TURN = 6;
let REPEATED_ERROR_LIMIT = 3;
let MAX_READS_PER_TURN = 5;
let CONTEXT_TOKEN_BUDGET = 6000;
let HISTORY_KEEP_TURNS = 4;
let NUM_CTX = null;
let MAX_GOAL_CHARS = 300;
let FILE_TOKEN_LIMIT = 4000;

const CONFIG_DEFAULTS = {
  ai_base_url: "http://localhost:11434/v1",
  model: null,
  auto_approve: false,
  think: false,
  tool_output_char_limit: 3000,
  max_tool_iters: 12,
  max_dangerous_per_turn: 6,
  repeated_error_limit: 3,
  max_reads_per_turn: 5,
  context_token_budget: 6000,
  history_keep_turns: 4,
  num_ctx: null,
  file_token_limit: 4000,
  max_goal_chars: 300,
};

function loadConfig() {
  try {
    if (!fs.existsSync(CONFIG_PATH)) return null;
    return JSON.parse(fs.readFileSync(CONFIG_PATH, "utf8"));
  } catch {
    return null;
  }
}

function saveConfig(cfg) {
  try {
    if (!fs.existsSync(CONFIG_DIR))
      fs.mkdirSync(CONFIG_DIR, { recursive: true });
    fs.writeFileSync(CONFIG_PATH, JSON.stringify(cfg, null, 2) + "\n", "utf8");
  } catch {}
}

function applyConfig(cfg) {
  if (!cfg) return;
  AI_BASE_URL = cfg.ai_base_url ?? AI_BASE_URL;
  if (cfg.model) MODEL = cfg.model;
  AUTO_APPROVE = cfg.auto_approve ?? AUTO_APPROVE;
  THINK = cfg.think ?? THINK;
  MAX_OUTPUT_CHARS = cfg.tool_output_char_limit ?? MAX_OUTPUT_CHARS;
  MAX_TOOL_ITERS = cfg.max_tool_iters ?? MAX_TOOL_ITERS;
  MAX_DANGEROUS_PER_TURN = cfg.max_dangerous_per_turn ?? MAX_DANGEROUS_PER_TURN;
  REPEATED_ERROR_LIMIT = cfg.repeated_error_limit ?? REPEATED_ERROR_LIMIT;
  MAX_READS_PER_TURN = cfg.max_reads_per_turn ?? MAX_READS_PER_TURN;
  CONTEXT_TOKEN_BUDGET = cfg.context_token_budget ?? CONTEXT_TOKEN_BUDGET;
  HISTORY_KEEP_TURNS = cfg.history_keep_turns ?? HISTORY_KEEP_TURNS;
  NUM_CTX = cfg.num_ctx ?? NUM_CTX;
  FILE_TOKEN_LIMIT = cfg.file_token_limit ?? FILE_TOKEN_LIMIT;
  MAX_GOAL_CHARS = cfg.max_goal_chars ?? MAX_GOAL_CHARS;
}

function applyEnvOverrides() {
  if (process.env.AI_BASE_URL) AI_BASE_URL = process.env.AI_BASE_URL;
  if (process.env.MODEL) MODEL = process.env.MODEL;
  if (process.env.AUTO_APPROVE === "1") AUTO_APPROVE = true;
  if (process.env.THINK === "1") THINK = true;
  if (process.env.TOOL_OUTPUT_CHAR_LIMIT)
    MAX_OUTPUT_CHARS = parseInt(process.env.TOOL_OUTPUT_CHAR_LIMIT, 10);
  if (process.env.MAX_TOOL_ITERS)
    MAX_TOOL_ITERS = parseInt(process.env.MAX_TOOL_ITERS, 10);
  if (process.env.MAX_DANGEROUS_PER_TURN)
    MAX_DANGEROUS_PER_TURN = parseInt(process.env.MAX_DANGEROUS_PER_TURN, 10);
  if (process.env.REPEATED_ERROR_LIMIT)
    REPEATED_ERROR_LIMIT = parseInt(process.env.REPEATED_ERROR_LIMIT, 10);
  if (process.env.MAX_READS_PER_TURN)
    MAX_READS_PER_TURN = parseInt(process.env.MAX_READS_PER_TURN, 10);
  if (process.env.CONTEXT_TOKEN_BUDGET)
    CONTEXT_TOKEN_BUDGET = parseInt(process.env.CONTEXT_TOKEN_BUDGET, 10);
  if (process.env.HISTORY_KEEP_TURNS)
    HISTORY_KEEP_TURNS = parseInt(process.env.HISTORY_KEEP_TURNS, 10);
  if (process.env.NUM_CTX) NUM_CTX = parseInt(process.env.NUM_CTX, 10);
  if (process.env.FILE_TOKEN_LIMIT)
    FILE_TOKEN_LIMIT = parseInt(process.env.FILE_TOKEN_LIMIT, 10);
  if (process.env.MAX_GOAL_CHARS)
    MAX_GOAL_CHARS = parseInt(process.env.MAX_GOAL_CHARS, 10);
}

async function validateModel() {
  if (!MODEL) return;
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), 10000);
  try {
    const res = await fetch(`${AI_BASE_URL}/models`, { signal: ac.signal });
    if (res.ok) {
      const data = await res.json();
      const models = data.data || [];
      const found = models.some((m) => m.id === MODEL);
      if (!found) {
        const available = models.map((m) => `  ${m.id}`).join("\n");
        console.error(
          `\n\x1b[31mModel "${MODEL}" not found at ${AI_BASE_URL}/models.\x1b[0m`,
        );
        if (available)
          console.error(`\x1b[33mAvailable models:\x1b[0m\n${available}`);
        console.error(
          `\nUpdate "model" in ${CONFIG_PATH} or set MODEL env var.`,
        );
        process.exit(1);
      }
    }
  } catch (e) {
    console.error(
      `\x1b[33mWarning: could not reach ${AI_BASE_URL}/models to validate model — proceeding anyway.\x1b[0m`,
    );
  } finally {
    clearTimeout(timer);
  }
}

// ---------------------------------------------------------------------------
// File extension handling
// ---------------------------------------------------------------------------

const BINARY_EXTENSIONS = new Set([
  ".png",
  ".jpg",
  ".jpeg",
  ".gif",
  ".bmp",
  ".ico",
  ".webp",
  ".tiff",
  ".pdf",
  ".zip",
  ".tar",
  ".gz",
  ".tgz",
  ".bz2",
  ".7z",
  ".rar",
  ".xz",
  ".exe",
  ".dll",
  ".so",
  ".dylib",
  ".bin",
  ".o",
  ".a",
  ".class",
  ".jar",
  ".wasm",
  ".mp3",
  ".mp4",
  ".mov",
  ".avi",
  ".mkv",
  ".wav",
  ".flac",
  ".ogg",
  ".ttf",
  ".otf",
  ".woff",
  ".woff2",
  ".eot",
  ".db",
  ".sqlite",
  ".sqlite3",
  ".pyc",
]);

const LANG_MAP = {
  ".js": "javascript",
  ".jsx": "javascript",
  ".mjs": "javascript",
  ".cjs": "javascript",
  ".ts": "typescript",
  ".tsx": "typescript",
  ".py": "python",
  ".rb": "ruby",
  ".go": "go",
  ".rs": "rust",
  ".java": "java",
  ".kt": "kotlin",
  ".kts": "kotlin",
  ".scala": "scala",
  ".c": "c",
  ".h": "c",
  ".hpp": "cpp",
  ".cc": "cpp",
  ".cpp": "cpp",
  ".cs": "csharp",
  ".php": "php",
  ".swift": "swift",
  ".sh": "bash",
  ".bash": "bash",
  ".zsh": "bash",
  ".ps1": "powershell",
  ".sql": "sql",
  ".json": "json",
  ".jsonc": "jsonc",
  ".yaml": "yaml",
  ".yml": "yaml",
  ".toml": "toml",
  ".ini": "ini",
  ".cfg": "ini",
  ".conf": "ini",
  ".env": "bash",
  ".md": "markdown",
  ".markdown": "markdown",
  ".txt": "",
  ".csv": "",
  ".tsv": "",
  ".html": "html",
  ".htm": "html",
  ".css": "css",
  ".scss": "scss",
  ".less": "less",
  ".xml": "xml",
  ".svg": "xml",
  ".graphql": "graphql",
  ".proto": "protobuf",
};

function looksBinary(buffer) {
  if (buffer.length === 0) return false;
  let suspicious = 0;
  const len = Math.min(buffer.length, FILE_SNIFF_BYTES);
  for (let i = 0; i < len; i++) {
    const byte = buffer[i];
    if (byte === 0) return true; // NUL byte -> binary, no further checks needed
    if (byte < 9 || (byte > 13 && byte < 32)) suspicious++;
  }
  return suspicious / len > 0.3;
}

function estimateTokens(text) {
  return Math.ceil(text.length / CHARS_PER_TOKEN);
}

// ---------------------------------------------------------------------------
// Context-window budget management
// ---------------------------------------------------------------------------

function messageTokenCount(msg) {
  const content =
    typeof msg.content === "string"
      ? msg.content
      : JSON.stringify(msg.content || "");
  let total = estimateTokens(content);
  if (msg.thinking) total += estimateTokens(msg.thinking);
  return total;
}

function splitHistory(history) {
  const systemMsgs = [];
  let i = 0;
  while (i < history.length && history[i].role === "system") {
    systemMsgs.push(history[i]);
    i++;
  }
  const turns = [];
  let current = null;
  for (; i < history.length; i++) {
    const msg = history[i];
    if (msg.role === "user") {
      if (current) turns.push(current);
      current = [msg];
    } else {
      if (!current)
        current = [msg]; // shouldn't happen, but don't drop the message
      else current.push(msg);
    }
  }
  if (current) turns.push(current);
  return { systemMsgs, turns };
}

function goalMessage(sessionGoal) {
  if (!sessionGoal) return null;
  return {
    role: "system",
    content:
      `SESSION GOAL (fixed for the whole session — do not drift from it; the user edits it ` +
      `explicitly with /goal, you never change it yourself): ${sessionGoal}\n` +
      `Keep every step working toward this. If the user's latest message seems to conflict with ` +
      `it, say so rather than silently pursuing something else.`,
  };
}

function trimHistoryForContext(history, sessionGoal) {
  const { systemMsgs, turns } = splitHistory(history);
  const goalMsg = goalMessage(sessionGoal);
  const pinnedSystem = goalMsg ? [...systemMsgs, goalMsg] : systemMsgs;
  const systemTokens =
    pinnedSystem.reduce((sum, m) => sum + messageTokenCount(m), 0) +
    TOOLS_TOKEN_ESTIMATE;

  let kept = turns.slice(-HISTORY_KEEP_TURNS);
  let keptTokens = kept
    .flat()
    .reduce((sum, m) => sum + messageTokenCount(m), 0);

  while (kept.length > 1 && systemTokens + keptTokens > CONTEXT_TOKEN_BUDGET) {
    const dropped = kept.shift();
    keptTokens -= dropped.reduce((sum, m) => sum + messageTokenCount(m), 0);
  }

  const droppedCount = turns.length - kept.length;
  const rebuilt = [...pinnedSystem];
  if (droppedCount > 0) {
    rebuilt.push({
      role: "system",
      content: `[context budget: ${droppedCount} earlier turn(s) omitted from this request to stay within ~${CONTEXT_TOKEN_BUDGET} tokens. The full history is still logged locally.]`,
    });
  }
  for (const t of kept) rebuilt.push(...t);
  return rebuilt;
}

function classifyFile(filePath) {
  const ext = path.extname(filePath).toLowerCase();
  if (BINARY_EXTENSIONS.has(ext)) return { binary: true, ext };
  return { binary: false, ext };
}

function loadFileForContext(filePath) {
  if (!fs.existsSync(filePath)) {
    return {
      kind: "error",
      path: filePath,
      message: `File not found: ${filePath}`,
    };
  }
  const stat = fs.statSync(filePath);
  if (stat.isDirectory()) {
    return {
      kind: "error",
      path: filePath,
      message: `${filePath} is a directory, not a file`,
    };
  }

  const { binary, ext } = classifyFile(filePath);

  if (binary) {
    return {
      kind: "metadata",
      path: filePath,
      reason: `binary file (extension ${ext || "(none)"})`,
      size_bytes: stat.size,
    };
  }

  const fd = fs.openSync(filePath, "r");
  const sniffBuf = Buffer.alloc(Math.min(FILE_SNIFF_BYTES, stat.size));
  fs.readSync(fd, sniffBuf, 0, sniffBuf.length, 0);
  fs.closeSync(fd);

  if (looksBinary(sniffBuf)) {
    return {
      kind: "metadata",
      path: filePath,
      reason: "content sniff detected binary data",
      size_bytes: stat.size,
    };
  }

  const content = fs.readFileSync(filePath, "utf8");
  const tokens = estimateTokens(content);
  const line_count = content.split("\n").length;

  if (tokens > FILE_TOKEN_LIMIT) {
    return {
      kind: "metadata",
      path: filePath,
      reason: `estimated ${tokens} tokens exceeds FILE_TOKEN_LIMIT (${FILE_TOKEN_LIMIT})`,
      size_bytes: stat.size,
      line_count,
      estimated_tokens: tokens,
    };
  }

  return {
    kind: "content",
    path: filePath,
    ext,
    lang: LANG_MAP[ext] ?? "",
    content,
    size_bytes: stat.size,
    line_count,
    estimated_tokens: tokens,
  };
}

function fileContextMessage(result) {
  if (result.kind === "error") {
    return `[preload failed for ${result.path}]: ${result.message}`;
  }
  if (result.kind === "metadata") {
    return (
      `Preloaded file context (metadata only — NOT loaded into context): ${result.path}\n` +
      `Reason full content was skipped: ${result.reason}\n` +
      `size_bytes=${result.size_bytes}` +
      (result.line_count ? `, line_count=${result.line_count}` : "") +
      (result.estimated_tokens
        ? `, estimated_tokens=${result.estimated_tokens}`
        : "") +
      `\nUse bash_exec (e.g. \`rg -n "pattern" ${result.path}\`) and read_file with a line range ` +
      `to explore this file on demand instead of reading it whole.`
    );
  }

  return (
    `Preloaded file context: ${result.path} ` +
    `(${result.line_count} lines, ~${result.estimated_tokens} tokens, ${result.size_bytes} bytes)\n` +
    `This is a snapshot taken at session start — if it gets edited during the session, ` +
    `re-read the relevant section from disk rather than trusting this snapshot.\n\n` +
    "```" +
    result.lang +
    "\n" +
    result.content +
    "\n```"
  );
}

function truncate(str) {
  if (str.length <= MAX_OUTPUT_CHARS) return { text: str, truncated: false };
  return {
    text:
      str.slice(0, MAX_OUTPUT_CHARS) +
      `\n...[truncated ${str.length - MAX_OUTPUT_CHARS} chars]`,
    truncated: true,
  };
}

function toolReadFile(args) {
  const { path: filePath, start_line, end_line } = args;
  if (!filePath) return { error: "path is required" };
  if (!fs.existsSync(filePath)) return { error: `File not found: ${filePath}` };
  const stat = fs.statSync(filePath);
  if (stat.isDirectory())
    return { error: `${filePath} is a directory, not a file` };

  const { binary, ext } = classifyFile(filePath);
  if (binary)
    return {
      error: `${filePath} looks like a binary file (extension ${ext || "(none)"}); not readable as text`,
    };

  const content = fs.readFileSync(filePath, "utf8");
  const lines = content.split("\n");
  const total_lines = lines.length;

  let slice, from, to;
  if (start_line || end_line) {
    from = Math.max(1, start_line || 1);
    to = end_line ? Math.min(total_lines, end_line) : total_lines;
    slice = lines.slice(from - 1, to);
  } else {
    from = 1;
    to = total_lines;
    slice = lines;
  }

  const numbered = slice.map((l, i) => `${from + i}\t${l}`).join("\n");
  const { text, truncated } = truncate(numbered);
  return { content: text, total_lines, range: [from, to], truncated };
}

function toolWriteFile(args) {
  const { path: filePath, content, mode = "overwrite" } = args;
  if (!filePath) return { error: "path is required" };
  if (typeof content !== "string")
    return { error: "content (string) is required" };
  const dir = path.dirname(filePath);
  if (dir && !fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true });
  if (mode === "append") {
    fs.appendFileSync(filePath, content, "utf8");
  } else {
    fs.writeFileSync(filePath, content, "utf8");
  }
  return {
    ok: true,
    applied: true,
    path: filePath,
    mode,
    bytes_written: Buffer.byteLength(content, "utf8"),
    note: "This write has been applied to disk. Do not repeat it.",
  };
}

function toolEditFile(args) {
  const { path: filePath, start_line, end_line, new_str } = args;
  if (!filePath) return { error: "path is required" };
  if (typeof start_line !== "number" || typeof end_line !== "number") {
    return { error: "start_line and end_line (integers) are required" };
  }
  if (typeof new_str !== "string")
    return { error: "new_str (string) is required" };
  if (!fs.existsSync(filePath)) return { error: `File not found: ${filePath}` };

  const lines = fs.readFileSync(filePath, "utf8").split("\n");
  const total = lines.length;
  if (start_line < 1 || end_line > total || start_line > end_line) {
    return {
      error: `Invalid range: start_line=${start_line}, end_line=${end_line}, file has ${total} lines`,
    };
  }

  const replacement = new_str.split("\n");
  const before = lines.slice(0, start_line - 1);
  const after = lines.slice(end_line);
  fs.writeFileSync(
    filePath,
    [...before, ...replacement, ...after].join("\n"),
    "utf8",
  );

  return {
    ok: true,
    applied: true,
    path: filePath,
    lines_removed: end_line - start_line + 1,
    lines_written: replacement.length,
    note: "This edit has been applied to disk. Do not repeat it.",
  };
}

function toolBashExec(args) {
  const { command, cwd } = args;
  if (!command) return { error: "command is required" };
  try {
    const output = execSync(command, {
      cwd: cwd || process.cwd(),
      timeout: BASH_TIMEOUT_MS,
      maxBuffer: 10 * 1024 * 1024,
      encoding: "utf8",
      shell: "/bin/bash",
    });
    const { text, truncated } = truncate(output);
    return { stdout: text, truncated, exit_code: 0 };
  } catch (err) {
    const stdout = truncate((err.stdout || "").toString()).text;
    const stderr = truncate((err.stderr || "").toString()).text;
    return {
      error: true,
      stdout,
      stderr,
      exit_code: err.status ?? null,
      signal: err.signal ?? null,
    };
  }
}

const TOOL_IMPLS = {
  bash_exec: toolBashExec,
  read_file: toolReadFile,
  write_file: toolWriteFile,
  edit_file: toolEditFile,
};

const DANGEROUS_TOOLS = new Set(["bash_exec", "write_file", "edit_file"]);

const TOOLS = [
  {
    type: "function",
    function: {
      name: "bash_exec",
      description:
        "Execute a bash command. Primary use: locate sections of files with ripgrep " +
        '(e.g. `rg -n "pattern" path/to/file`) before reading or editing them, instead of ' +
        "reading whole files blind. Also usable for ls, cat, mkdir, git, etc.",
      parameters: {
        type: "object",
        properties: {
          command: { type: "string", description: "The shell command to run" },
          cwd: { type: "string", description: "Optional working directory" },
        },
        required: ["command"],
      },
    },
  },
  {
    type: "function",
    function: {
      name: "read_file",
      description:
        "Read a text file from disk, returned with 1-indexed line numbers. If start_line/end_line " +
        "are omitted the whole file is read. Prefer first finding the relevant lines with " +
        "bash_exec (`rg -n`), then reading just that range here — especially for large files. " +
        "Refuses binary files.",
      parameters: {
        type: "object",
        properties: {
          path: { type: "string", description: "Path to the file" },
          start_line: {
            type: "integer",
            description: "Optional 1-indexed start line",
          },
          end_line: {
            type: "integer",
            description: "Optional 1-indexed end line (inclusive)",
          },
        },
        required: ["path"],
      },
    },
  },
  {
    type: "function",
    function: {
      name: "edit_file",
      description:
        "Replace a range of lines in a file by line number. Replaces lines start_line through " +
        "end_line (inclusive) with new_str. Use after finding line numbers with bash_exec (rg -n) " +
        "and/or reading with read_file. Prefer this over write_file for small targeted changes.",
      parameters: {
        type: "object",
        properties: {
          path: { type: "string", description: "Path to the file" },
          start_line: {
            type: "integer",
            description: "1-indexed first line to replace",
          },
          end_line: {
            type: "integer",
            description: "1-indexed last line to replace (inclusive)",
          },
          new_str: {
            type: "string",
            description: "Replacement content (any number of lines)",
          },
        },
        required: ["path", "start_line", "end_line", "new_str"],
      },
    },
  },
  {
    type: "function",
    function: {
      name: "write_file",
      description:
        "Write (overwrite) or append content to a file. Creates parent directories as needed. " +
        "Use for new files or full rewrites; use edit_file for small targeted changes.",
      parameters: {
        type: "object",
        properties: {
          path: { type: "string" },
          content: { type: "string" },
          mode: {
            type: "string",
            enum: ["overwrite", "append"],
            description: "Default: overwrite",
          },
        },
        required: ["path", "content"],
      },
    },
  },
];

const TOOLS_TOKEN_ESTIMATE = estimateTokens(JSON.stringify(TOOLS));

const BASE_SYSTEM_PROMPT = `You are a terminal coding assistant running on a small local model with a
limited context window. Take small steps, small reads, small edits, one file at a time.

Your tools: bash_exec, read_file, edit_file, write_file. There is no code search index,
no LSP, no symbol lookup, and no project-wide "find references." The only search tool
is ripgrep via bash_exec. Use it narrowly (a specific pattern against a specific path),
never as a broad unscoped repo crawl.

Hard rules:
1. ONE FILE AT A TIME. Fully finish your current step on the current file before opening
   or touching a different one. Do not hop between files "just to look."
2. SEARCH WITH rg ONLY. To find something, run \`rg -n "pattern" path\` via bash_exec —
   scoped to a specific file or narrow directory, not the whole repo. Never use find,
   recursive ls, or attempt anything resembling LSP/"go to definition" — you don't have it.
3. READ ONLY WHAT YOU NEED. After rg gives you a line number, use read_file with a tight
   start_line/end_line range around it. Do not read whole files unless they're small
   (a few dozen lines) — your context window can't afford it.
4. PREFER edit_file OVER write_file for existing files. A real change is usually 2-5
    lines. Use edit_file with start_line, end_line, and new_str (the replacement content).
    Find line numbers first with bash_exec (\`rg -n "pattern" path\`) or by reading the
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
    run it themselves. Example: \`kubectl get pods\` — tell the user "run this in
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
large blocks of file content back into your reply — the diff already shown covers that.`;

async function callLLM(messages) {
  const body = {
    model: MODEL,
    messages,
    tools: TOOLS,
    temperature: 0.2,
    ...(NUM_CTX ? { max_tokens: NUM_CTX, options: { num_ctx: NUM_CTX } } : {}),
  };

  const headers = { "Content-Type": "application/json" };
  if (process.env.AI_API_KEY)
    headers["Authorization"] = `Bearer ${process.env.AI_API_KEY}`;

  const res = await fetch(`${AI_BASE_URL}/chat/completions`, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(
      `API error ${res.status}: ${(text || res.statusText).slice(0, 200)}`,
    );
  }
  const data = await res.json();
  const choice = data.choices?.[0];
  return {
    message: choice?.message ?? data.message,
    prompt_eval_count: data.usage?.prompt_tokens ?? data.prompt_eval_count,
    eval_count: data.usage?.completion_tokens ?? data.eval_count,
    done_reason: choice?.finish_reason ?? data.done_reason,
  };
}

const MAX_DIFF_CHARS = 4000; // cap on rendered diff text shown at the confirm prompt
const DIFF_DP_CELL_CAP = 4_000_000; // oldLines*newLines DP cell budget before falling back

const ANSI = {
  red: "\x1b[31m",
  green: "\x1b[32m",
  cyan: "\x1b[36m",
  yellow: "\x1b[33m",
  bold: "\x1b[1m",
  dim: "\x1b[2m",
  reset: "\x1b[0m",
};

const PROMPT_USER = `\x01${ANSI.bold}${ANSI.green}\x02you>\x01${ANSI.reset}\x02 `;
const PROMPT_ASSISTANT = `${ANSI.bold}${ANSI.cyan}μ >${ANSI.reset}`;
const PROMPT_CONFIRM = `${ANSI.bold}${ANSI.yellow}Run this?${ANSI.reset} [y/N] `;

function lcsDiff(oldLines, newLines) {
  const n = oldLines.length,
    m = newLines.length;
  if (n * m > DIFF_DP_CELL_CAP) return null;

  const dp = new Array(n + 1);
  for (let i = 0; i <= n; i++) dp[i] = new Uint32Array(m + 1);
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] =
        oldLines[i] === newLines[j]
          ? dp[i + 1][j + 1] + 1
          : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }

  const ops = [];
  let i = 0,
    j = 0;
  while (i < n && j < m) {
    if (oldLines[i] === newLines[j]) {
      ops.push({ type: "equal", line: oldLines[i] });
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      ops.push({ type: "del", line: oldLines[i] });
      i++;
    } else {
      ops.push({ type: "add", line: newLines[j] });
      j++;
    }
  }
  while (i < n) {
    ops.push({ type: "del", line: oldLines[i++] });
  }
  while (j < m) {
    ops.push({ type: "add", line: newLines[j++] });
  }
  return ops;
}

function formatDiff(ops, contextLines = 3) {
  const out = [];
  let ctxBuf = [];
  let inHunk = false;

  const pushCtx = (line) => out.push(`${ANSI.dim}  ${line}${ANSI.reset}`);
  const pushDel = (line) => out.push(`${ANSI.red}- ${line}${ANSI.reset}`);
  const pushAdd = (line) => out.push(`${ANSI.green}+ ${line}${ANSI.reset}`);

  for (let idx = 0; idx < ops.length; idx++) {
    const op = ops[idx];
    if (op.type === "equal") {
      if (!inHunk) {
        ctxBuf.push(op.line);
        if (ctxBuf.length > contextLines) ctxBuf.shift();
      } else {
        ctxBuf.push(op.line);
        if (ctxBuf.length > contextLines) {
          ctxBuf.slice(0, contextLines).forEach(pushCtx);
          out.push(`${ANSI.dim}  ...${ANSI.reset}`);
          inHunk = false;
          ctxBuf = [];
        }
      }
    } else {
      if (!inHunk) {
        ctxBuf.forEach(pushCtx);
        ctxBuf = [];
        inHunk = true;
      } else if (ctxBuf.length) {
        ctxBuf.forEach(pushCtx);
        ctxBuf = [];
      }
      (op.type === "del" ? pushDel : pushAdd)(op.line);
    }
  }
  if (inHunk && ctxBuf.length) ctxBuf.slice(0, contextLines).forEach(pushCtx);
  return out.join("\n") || `${ANSI.dim}(no visible change)${ANSI.reset}`;
}

function capDiff(text) {
  if (text.length <= MAX_DIFF_CHARS) return text;
  return (
    text.slice(0, MAX_DIFF_CHARS) +
    `\n${ANSI.dim}... [diff truncated, ${text.length - MAX_DIFF_CHARS} more chars]${ANSI.reset}`
  );
}

function truncatedBeforeAfter(oldLines, newLines, n = 20) {
  const before = oldLines
    .slice(0, n)
    .map((l) => `${ANSI.red}- ${l}${ANSI.reset}`)
    .join("\n");
  const after = newLines
    .slice(0, n)
    .map((l) => `${ANSI.green}+ ${l}${ANSI.reset}`)
    .join("\n");
  return (
    `${ANSI.dim}(file too large for a full line diff — showing first ${n} lines of each side)${ANSI.reset}\n` +
    `${ANSI.dim}--- before ---${ANSI.reset}\n${before}\n` +
    `${ANSI.dim}--- after ----${ANSI.reset}\n${after}`
  );
}

function buildEditDiff(filePath, startLine, endLine, newStr) {
  let diffText = "";
  const newLines = newStr.split("\n");
  try {
    const content = fs.readFileSync(filePath, "utf8");
    const lines = content.split("\n");
    const total = lines.length;
    if (startLine < 1 || endLine > total || startLine > endLine) {
      diffText = `${ANSI.red}(invalid range: ${startLine}-${endLine}, file has ${total} lines)${ANSI.reset}`;
      return { startLine, diffText };
    }
    const oldBlock = lines.slice(startLine - 1, endLine);
    const ops = lcsDiff(oldBlock, newLines);
    diffText = ops ? formatDiff(ops) : truncatedBeforeAfter(oldBlock, newLines);
  } catch {
    diffText = newLines
      .map((l) => `${ANSI.green}+ ${l}${ANSI.reset}`)
      .join("\n");
  }
  return { startLine, diffText };
}

function buildWriteDiff(filePath, newContent, mode) {
  if (mode === "append") {
    const lines = newContent.split("\n");
    const shown = lines
      .slice(0, 60)
      .map((l) => `${ANSI.green}+ ${l}${ANSI.reset}`)
      .join("\n");
    const more =
      lines.length > 60
        ? `\n${ANSI.dim}... (+${lines.length - 60} more lines)${ANSI.reset}`
        : "";
    return { diffText: shown + more, isNew: false, appendMode: true };
  }

  let oldContent = null;
  try {
    oldContent = fs.readFileSync(filePath, "utf8");
  } catch {
    /* new file */
  }

  if (oldContent === null) {
    const lines = newContent.split("\n");
    const shown = lines
      .slice(0, 60)
      .map((l) => `${ANSI.green}+ ${l}${ANSI.reset}`)
      .join("\n");
    const more =
      lines.length > 60
        ? `\n${ANSI.dim}... (+${lines.length - 60} more lines)${ANSI.reset}`
        : "";
    return { diffText: shown + more, isNew: true, appendMode: false };
  }

  const oldLines = oldContent.split("\n");
  const newLines = newContent.split("\n");
  const ops = lcsDiff(oldLines, newLines);
  const diffText = ops
    ? formatDiff(ops)
    : truncatedBeforeAfter(oldLines, newLines);
  return { diffText, isNew: false, appendMode: false };
}

function previewArgs(name, args) {
  switch (name) {
    case "bash_exec":
      return `$ ${args.command}${args.cwd ? `  (cwd: ${args.cwd})` : ""}`;

    case "write_file": {
      if (!args.path) {
        return `[ERROR: write_file called without a "path" argument — include a "path" key with the file path]`;
      }
      const { diffText, isNew, appendMode } = buildWriteDiff(
        args.path,
        args.content || "",
        args.mode,
      );
      const header = appendMode
        ? `append to ${args.path}`
        : isNew
          ? `create new file ${args.path}`
          : `overwrite ${args.path}`;
      return `${header}\n${capDiff(diffText)}`;
    }

    case "edit_file": {
      if (!args.path) {
        return `[ERROR: edit_file called without a "path" argument]`;
      }
      if (typeof args.start_line !== "number" || typeof args.end_line !== "number") {
        return `[ERROR: edit_file requires numeric "start_line" and "end_line" — got start_line=${JSON.stringify(args.start_line)}, end_line=${JSON.stringify(args.end_line)}]`;
      }
      const { startLine, diffText } = buildEditDiff(
        args.path,
        args.start_line,
        args.end_line,
        args.new_str || "",
      );
      const header = `edit ${args.path} (lines ${args.start_line}-${args.end_line})`;
      return `${header}\n${capDiff(diffText)}`;
    }

    default:
      return JSON.stringify(args);
  }
}

const BROAD_SCAN_PATTERNS = [
  /\bfind\s+\.?\s*(-name|-iname)?/,
  /\bgrep\s+-[a-zA-Z]*r[a-zA-Z]*\b/, // grep -r / -rn / -rl etc
  /\bls\s+-[a-zA-Z]*R\b/,
];

function bashScopeHint(command) {
  if (BROAD_SCAN_PATTERNS.some((re) => re.test(command))) {
    return (
      'hint: prefer `rg -n "pattern" path/to/file_or_dir` — scoped to a specific file or narrow ' +
      "directory — over broad recursive find/grep/ls scans. Keeps output small enough for a limited context window."
    );
  }
  return null;
}

let lastFilePath = null;

function fileFocusNote(name, args) {
  if (!["read_file", "write_file", "edit_file"].includes(name) || !args.path)
    return null;
  const note =
    lastFilePath && lastFilePath !== args.path
      ? `note: you were working on ${lastFilePath}; now touching ${args.path}. Make sure ${lastFilePath} is actually done before moving on.`
      : null;
  lastFilePath = args.path;
  return note;
}

async function confirm(rl, promptText) {
  console.log(promptText);
  if (AUTO_APPROVE) return true;
  return new Promise((resolve) => {
    rl.question(PROMPT_CONFIRM, (ans) => {
      const normalized = ans.trim().toLowerCase();
      resolve(normalized === "y" || normalized === "yes");
    });
  });
}

function diagnoseEmptyResponse(data) {
  const promptTokens = data.prompt_eval_count;
  const outputTokens = data.eval_count;
  const doneReason = data.done_reason;

  const lines = [`\x1b[33m[empty response from ${MODEL}]\x1b[0m`];
  if (
    typeof promptTokens === "number" ||
    typeof outputTokens === "number" ||
    doneReason
  ) {
    lines.push(
      `\x1b[2m  prompt_tokens=${promptTokens ?? "?"}  output_tokens=${outputTokens ?? "?"}` +
        `${doneReason ? `  done_reason=${doneReason}` : ""}\x1b[0m`,
    );
  }

  if (outputTokens === 0) {
    lines.push(
      `\x1b[33m  Likely cause: the prompt (system prompt + tool schema + goal + history, ` +
        `~${promptTokens ?? "?"} tokens) left no room to generate before hitting the context ` +
        `limit. Try: NUM_CTX=8192 mu (or higher), and/or lower CONTEXT_TOKEN_BUDGET / ` +
        `HISTORY_KEEP_TURNS / FILE_TOKEN_LIMIT so less is sent per request. Run /debug to see the ` +
        `current estimate.\x1b[0m`,
    );
  } else if (doneReason && doneReason !== "stop") {
    lines.push(
      `\x1b[33m  done_reason "${doneReason}" is unusual for a clean finish — the model may not fully support tool calling.\x1b[0m`,
    );
  } else {
    lines.push(
      `\x1b[33m  Cause unclear — the model may just not support this tool-calling format well. Try a different MODEL.\x1b[0m`,
    );
  }

  console.log(lines.join("\n"));
  return "[no output from model — see diagnostic above]";
}

function stableStringify(value) {
  if (value === null || typeof value !== "object") return JSON.stringify(value);
  if (Array.isArray(value)) return `[${value.map(stableStringify).join(",")}]`;
  const keys = Object.keys(value).sort();
  return `{${keys.map((k) => `${JSON.stringify(k)}:${stableStringify(value[k])}`).join(",")}}`;
}

function logToolOutcome(name, result) {
  if (!result || typeof result !== "object") return;

  if (result.applied === true) {
    console.log(
      `\x1b[32m✓ ${name} applied${result.path ? ` — ${result.path}` : ""}\x1b[0m`,
    );
    return;
  }
  if (result.declined === true) {
    console.log(`\x1b[33m○ ${name} declined — not applied\x1b[0m`);
    return;
  }
  if (result.error) {
    const msg =
      typeof result.error === "string"
        ? result.error
        : result.stderr || "failed";
    console.log(`\x1b[31m✗ ${name} failed: ${msg}\x1b[0m`);
    return;
  }
  if (name === "bash_exec" && typeof result.exit_code === "number") {
    console.log(`\x1b[2m✓ bash_exec exit_code=${result.exit_code}\x1b[0m`);
  }
}

function lenientJsonParse(str) {
  try {
    return { ok: true, value: JSON.parse(str), repaired: false };
  } catch (firstErr) {
    let candidate = str
      .replace(/,\s*([}\]])/g, "$1") // trailing commas: {"a":1,} -> {"a":1}
      .replace(/'([^']*)'/g, '"$1"'); // 'x' -> "x" (naive, but covers the common case)
    try {
      return { ok: true, value: JSON.parse(candidate), repaired: true };
    } catch {
      return {
        ok: false,
        value: null,
        repaired: false,
        error: firstErr.message,
      };
    }
  }
}

const KNOWN_TOOL_NAMES = ["bash_exec", "read_file", "edit_file", "write_file"];

const TOOL_NAME_ALIASES = {
  editfile: "edit_file",
  edit: "edit_file",
  "edit-file": "edit_file",
  editFile: "edit_file",
  modify_file: "edit_file",
  writefile: "write_file",
  write: "write_file",
  "write-file": "write_file",
  writeFile: "write_file",
  save_file: "write_file",
  create_file: "write_file",
  readfile: "read_file",
  read: "read_file",
  "read-file": "read_file",
  readFile: "read_file",
  view_file: "read_file",
  open_file: "read_file",
  cat_file: "read_file",
  bash: "bash_exec",
  shell: "bash_exec",
  exec: "bash_exec",
  run: "bash_exec",
  "bash-exec": "bash_exec",
  bashExec: "bash_exec",
  run_command: "bash_exec",
  execute: "bash_exec",
  shell_exec: "bash_exec",
};

function resolveToolName(rawName) {
  if (KNOWN_TOOL_NAMES.includes(rawName))
    return { name: rawName, normalized: false };
  const key = rawName.toLowerCase();
  if (TOOL_NAME_ALIASES[key])
    return { name: TOOL_NAME_ALIASES[key], normalized: true };
  if (TOOL_NAME_ALIASES[rawName])
    return { name: TOOL_NAME_ALIASES[rawName], normalized: true };
  return { name: null, normalized: false };
}

const ARG_ALIASES = {
  edit_file: {
    file: "path",
    filename: "path",
    filepath: "path",
    filePath: "path",
    start: "start_line",
    from: "start_line",
    startLine: "start_line",
    end: "end_line",
    to: "end_line",
    endLine: "end_line",
    new: "new_str",
    new_text: "new_str",
    newStr: "new_str",
    content: "new_str",
    text: "new_str",
  },
  write_file: {
    file: "path",
    filename: "path",
    filepath: "path",
    filePath: "path",
    text: "content",
    data: "content",
    body: "content",
  },
  read_file: {
    file: "path",
    filename: "path",
    filepath: "path",
    from: "start_line",
    to: "end_line",
  },
  bash_exec: {
    cmd: "command",
    command_line: "command",
    shell_command: "command",
  },
};

function normalizeArgKeys(name, args) {
  const aliases = ARG_ALIASES[name];
  if (!aliases || !args || typeof args !== "object") return args;
  const out = { ...args };
  for (const [alias, canonical] of Object.entries(aliases)) {
    if (out[canonical] === undefined && out[alias] !== undefined) {
      out[canonical] = out[alias];
      delete out[alias];
    }
  }
  return out;
}

function looksLikeFakeToolCall(content) {
  if (!content) return false;
  const hasFence = /```(?:json)?[\s\S]*```/.test(content);
  if (!hasFence) return false;
  return /"start_line"|"end_line"|"old_str"|"new_str"|"path"\s*:/.test(content);
}

function bailOutStuck(history, reason) {
  console.log(`\x1b[33m[stopped: ${reason}]\x1b[0m`);
  history.push({
    role: "system",
    content:
      `Stopped: ${reason}. Stop trying variations of the same call — summarize what's failing for the ` +
      "user in plain text and ask how they want to proceed instead of issuing more tool calls.",
  });
  return `[stopped: ${reason} — asked the model to pause and report back instead of continuing to retry]`;
}

async function agentTurn(history, rl, session) {
  const seenCalls = new Map();
  let dangerousCount = 0;
  let repeatedErrorStreak = 0;
  let readCount = 0;
  const modifiedPaths = new Set();

  for (let i = 0; i < MAX_TOOL_ITERS; i++) {
    const trimmed = trimHistoryForContext(history, session.goal);
    const data = await callLLM(trimmed);
    const msg = data.message;
    history.push(msg);

    const reasoning = msg.thinking || msg.reasoning;
    if (reasoning) {
      console.log(`\x1b[2m🤔 ${reasoning.trim()}\x1b[0m`);
    }

    if (!msg.tool_calls || msg.tool_calls.length === 0) {
      const content = (msg.content || "").trim();
      if (!content) {
        return diagnoseEmptyResponse(data);
      }
      if (looksLikeFakeToolCall(content)) {
        console.log(
          "\x1b[33m(note: the model described a tool call as text/JSON instead of actually invoking it — nudging it for next time)\x1b[0m",
        );
        history.push({
          role: "system",
          content:
            "Reminder: your previous reply described a tool call as JSON inside your text instead of actually " +
            "invoking the tool. That has no effect — nothing was read or changed. If you intend to make that change, " +
            "call the tool for real (edit_file/write_file/bash_exec/read_file) rather than writing JSON as prose.",
        });
      }
      return msg.content;
    }

    for (const call of msg.tool_calls) {
      const rawName = call.function.name;
      let args = call.function.arguments;
      let jsonRepairNote = null;

      if (typeof args === "string") {
        const parsed = lenientJsonParse(args);
        if (parsed.ok) {
          args = parsed.value;
          if (parsed.repaired) {
            jsonRepairNote =
              "Your tool call arguments were not valid JSON as sent (had to auto-repair quotes/commas) — double-check quoting next time.";
          }
        } else {
          console.log(
            `\x1b[31m✗ ${rawName} failed: could not parse arguments as JSON\x1b[0m`,
          );
          history.push({
            role: "tool",
            content: JSON.stringify({
              error:
                `Could not parse tool call arguments as JSON: ${parsed.error}. You sent: ${args.slice(0, 300)}. ` +
                "Arguments must be valid JSON with double-quoted keys and string values, and no trailing commas.",
            }),
            tool_name: rawName,
          });
          repeatedErrorStreak++;
          if (repeatedErrorStreak >= REPEATED_ERROR_LIMIT) {
            return bailOutStuck(
              history,
              `${REPEATED_ERROR_LIMIT} tool errors in a row (unparseable arguments)`,
            );
          }
          continue;
        }
      }
      args = args || {};

      const { name, normalized } = resolveToolName(rawName);
      if (!name) {
        console.log(`\x1b[31m✗ ${rawName} failed: unknown tool\x1b[0m`);
        history.push({
          role: "tool",
          content: JSON.stringify({
            error: `Unknown tool: "${rawName}". The only valid tool names are: ${KNOWN_TOOL_NAMES.join(", ")}. Call one of these exact names.`,
          }),
          tool_name: rawName,
        });
        repeatedErrorStreak++;
        if (repeatedErrorStreak >= REPEATED_ERROR_LIMIT) {
          return bailOutStuck(
            history,
            `${REPEATED_ERROR_LIMIT} tool errors in a row (unknown tool name)`,
          );
        }
        continue;
      }
      if (normalized) {
        console.log(
          `\x1b[2m(normalized tool name "${rawName}" -> "${name}")\x1b[0m`,
        );
      }
      args = normalizeArgKeys(name, args);

      if ((name === "edit_file" || name === "write_file") && !args.path && lastFilePath) {
        args.path = lastFilePath;
      }

      const signature = `${name}::${stableStringify(args)}`;
      let result;

      if (name !== "read_file" && seenCalls.has(signature)) {
        console.log(
          `\x1b[2m→ ${name}(${JSON.stringify(args)})  [identical call already made this turn — reusing result, not re-running]\x1b[0m`,
        );
        result = {
          ...seenCalls.get(signature),
          repeated: true,
          note:
            "This exact call was already made earlier in this turn — reused its result rather than repeating it. " +
            "If it already succeeded, move on. If it was declined or failed, repeating it verbatim will not help — " +
            "try something different or ask the user.",
        };
        repeatedErrorStreak = seenCalls.get(signature).error
          ? repeatedErrorStreak + 1
          : 0;
      } else if (
        DANGEROUS_TOOLS.has(name) &&
        dangerousCount >= MAX_DANGEROUS_PER_TURN
      ) {
        console.log(
          `\x1b[33m[stopped: ${MAX_DANGEROUS_PER_TURN} edit/write/bash confirmations already requested this turn — likely a retry loop]\x1b[0m`,
        );
        history.push({
          role: "tool",
          content: JSON.stringify({
            error: true,
            note:
              `Stopped after ${MAX_DANGEROUS_PER_TURN} edit/write/bash confirmations in one turn — this looks like a retry ` +
              "loop rather than deliberate progress. Stop here, summarize the situation for the user in plain text, and ask " +
              "how they want to proceed instead of issuing more tool calls.",
          }),
          tool_name: name,
        });
        return "[stopped: too many edit/write/bash confirmations requested in a single turn — likely a retry loop; asked the model to pause and report back]";
      } else if (name === "read_file" && readCount >= MAX_READS_PER_TURN) {
        result = {
          error: true,
          note:
            `You've already read ${readCount} files this turn without taking other action. ` +
            "Stop reading and make a change: call edit_file, bash_exec, or write_file, or ask " +
            "the user. Re-reading the same files will not produce different content.",
        };
      } else {
        console.log(`\x1b[2m→ ${name}(${JSON.stringify(args)})\x1b[0m`);
        const impl = TOOL_IMPLS[name];
        if (!impl) {
          result = { error: `Unknown tool: ${name}` };
        } else if (DANGEROUS_TOOLS.has(name)) {
          if ((name === "edit_file" || name === "write_file") && args.path && modifiedPaths.has(args.path)) {
            history.push({
              role: "system",
              content:
                `Note: you already modified ${args.path} earlier this turn. ` +
                "If you are continuing incomplete content, stop — each write_file must contain COMPLETE content. " +
                "If this is a separate change to the same file, it will still be shown for approval.",
            });
            console.log(
              `\x1b[33m(note: ${args.path} was already modified this turn — if continuing partial content, reconsider)\x1b[0m`,
            );
          }
          const preview = previewArgs(name, args);
          if (preview.startsWith("[ERROR")) {
            const errMsg = preview.slice(8, -1);
            console.log(`\x1b[31m✗ ${name} — ${errMsg}\x1b[0m`);
            result = { error: errMsg };
          } else {
            dangerousCount++;
            if (await confirm(rl, preview)) {
              try {
                result = impl(args);
              } catch (err) {
                result = { error: err.message };
              }
            } else {
              result = {
                ok: false,
                applied: false,
                declined: true,
                note:
                  "The user declined this exact change — it was NOT applied to the file/system. Do not tell the " +
                  "user it succeeded. Do not resubmit the same or a near-identical change automatically — ask what " +
                  "they'd like instead, or propose at most one different alternative.",
              };
            }
          }
        } else {
          try {
            result = impl(args);
          } catch (err) {
            result = { error: err.message };
          }
        }

        if (name === "bash_exec" && args.command) {
          const hint = bashScopeHint(args.command);
          if (hint) result.hint = hint;
        }
        const focusNote = fileFocusNote(name, args);
        if (focusNote) result.focus_note = focusNote;
        if (jsonRepairNote) result.repair_note = jsonRepairNote;

        if (name === "read_file") readCount++;
        if ((name === "edit_file" || name === "write_file") && result && result.applied && args.path) {
          modifiedPaths.add(args.path);
        }
        logToolOutcome(name, result);
        seenCalls.set(signature, result);
        repeatedErrorStreak =
          result && result.error ? repeatedErrorStreak + 1 : 0;
      }

      history.push({
        role: "tool",
        content: JSON.stringify(result),
        tool_name: name,
      });

      if (repeatedErrorStreak >= REPEATED_ERROR_LIMIT) {
        return bailOutStuck(
          history,
          `${REPEATED_ERROR_LIMIT} tool errors in a row`,
        );
      }
    }
  }
  return "[stopped: reached max tool iterations without a final answer]";
}

function parseArgs(argv) {
  const opts = { files: [] };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "--file" || arg === "-f") {
      const next = argv[i + 1];
      if (next) {
        opts.files.push(next);
        i++;
      }
    } else if (arg.startsWith("--file=")) {
      opts.files.push(arg.slice("--file=".length));
    } else if (arg === "--goal" || arg === "-g") {
      const next = argv[i + 1];
      if (next) {
        opts.goal = next;
        i++;
      }
    } else if (arg.startsWith("--goal=")) {
      opts.goal = arg.slice("--goal=".length);
    } else if (arg === "--prompt" || arg === "-p") {
      const next = argv[i + 1];
      if (next) {
        opts.prompt = next;
        i++;
      }
    } else if (arg.startsWith("--prompt=")) {
      opts.prompt = arg.slice("--prompt=".length);
    } else if (arg === "--think") {
      opts.think = true;
    } else if (arg === "--version" || arg === "-v") {
      opts.version = true;
    } else if (arg === "--help" || arg === "-h") {
      opts.help = true;
    } else if (arg.startsWith("-")) {
      console.error(`\x1b[33m[warning] unknown flag: ${arg}\x1b[0m`);
    }
  }
  return opts;
}

function printHelp() {
  console.log(`μ — micro coding agent for local LLMs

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

Config file: ${CONFIG_PATH}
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
`);
}

function normalizeGoal(raw) {
  const trimmed = (raw || "").trim();
  if (trimmed.length <= MAX_GOAL_CHARS)
    return { goal: trimmed, truncated: false };
  return { goal: trimmed.slice(0, MAX_GOAL_CHARS), truncated: true };
}

function askGoal(rl) {
  return new Promise((resolve) => {
    rl.question(
      `What is the goal for this session? (short, one or two sentences)\n\x1b[32m>\x1b[0m `,
      (ans) => {
        resolve(ans);
      },
    );
  });
}

async function promptForInitialGoal(rl) {
  for (;;) {
    const ans = await askGoal(rl);
    const { goal, truncated } = normalizeGoal(ans);
    if (!goal) {
      console.log(
        "(goal cannot be empty — describe what you want to accomplish this session)",
      );
      continue;
    }
    if (truncated)
      console.log(
        `(goal truncated to ${MAX_GOAL_CHARS} chars to keep it cheap in every request)`,
      );
    return goal;
  }
}

const YES_WORDS = new Set([
  "y",
  "yes",
  "yeah",
  "yep",
  "yup",
  "sure",
  "ok",
  "okay",
  "confirm",
  "confirmed",
  "proceed",
  "go ahead",
]);
const NO_WORDS = new Set([
  "n",
  "no",
  "nope",
  "nah",
  "cancel",
  "stop",
  "don't",
  "dont",
  "negative",
]);

function normalizeYesNo(text) {
  const lower = text.trim().toLowerCase();
  if (YES_WORDS.has(lower)) {
    return "Yes — go ahead with exactly what you just proposed. Call the tool now; do not ask me to confirm again in words, the tool's own confirmation prompt is the real approval gate.";
  }
  if (NO_WORDS.has(lower)) {
    return "No — do not do what you just proposed. Stop and ask me what I want instead, or propose one different approach.";
  }
  return null;
}

function shellEscapeGoal(goal) {
  return `'${goal.replace(/'/g, "'\\''")}'`;
}

function printResumeCommand(goal) {
  if (goal)
    console.log(`\n\x1b[2mResume with: mu -g ${shellEscapeGoal(goal)}\x1b[0m`);
}

async function main() {
  const nodeMajor = parseInt(process.version.slice(1).split(".")[0], 10);
  if (nodeMajor < 18) {
    console.error(
      `\x1b[31mμ-code requires Node.js >= 18 (found ${process.version})\x1b[0m`,
    );
    process.exit(1);
  }

  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) {
    printHelp();
    process.exit(0);
  }
  if (opts.version) {
    console.log(`μ-code v${VERSION}`);
    process.exit(0);
  }

  const cfg = loadConfig();
  applyConfig(cfg);
  applyEnvOverrides();

  if (opts.think) THINK = true;

  if (!MODEL) {
    console.error(
      `\x1b[31mNo model configured.\x1b[0m\n` +
        `Create \x1b[33m${CONFIG_PATH}\x1b[0m with:\n` +
        `  { "model": "llama3.2:3b" }\n` +
        `Or set the \x1b[33mMODEL\x1b[0m env var.`,
    );
    process.exit(1);
  }

  await validateModel();

  const history = [{ role: "system", content: BASE_SYSTEM_PROMPT }];

  for (const filePath of opts.files) {
    const result = loadFileForContext(filePath);
    const msg = fileContextMessage(result);
    history.push({ role: "system", content: msg });

    if (result.kind === "content") {
      console.log(
        `\x1b[2mloaded ${filePath} (${result.line_count} lines, ~${result.estimated_tokens} tokens)\x1b[0m`,
      );
    } else if (result.kind === "metadata") {
      console.log(
        `\x1b[33mskipped full content of ${filePath}: ${result.reason}\x1b[0m`,
      );
    } else {
      console.log(`\x1b[31m${msg}\x1b[0m`);
    }
  }

  const rl = readline.createInterface({
    input: process.stdin,
    output: process.stdout,
    prompt: PROMPT_USER,
  });

  const optsLine = [AUTO_APPROVE && "auto-approve", THINK && "think"]
    .filter(Boolean)
    .join(", ");
  console.log(
    `\x1b[36m━━━━━━━━━━━━━━━━━━━━━━━━━━━ μ-code ━━━━━━━━━━━━━━━━━━━━━━━━━━━\x1b[0m\n\x1b[2mv${VERSION} — ${MODEL} — ${AI_BASE_URL}${optsLine ? ` (${optsLine})` : ""}\x1b[0m`,
  );
  console.log(
    `\x1b[2m/goal · /exit · or just type your request · \`\`\` for multi-line input\x1b[0m`,
  );
  console.log(
    `\x1b[32m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\x1b[0m`,
  );
  const session = { goal: opts.goal || (await promptForInitialGoal(rl)) };
  console.log(`\x1b[2mgoal:\x1b[0m ${session.goal}\n`);

  if (opts.prompt) {
    history.push({ role: "user", content: opts.prompt });
    try {
      const reply = await agentTurn(history, rl, session);
      console.log(`\n${PROMPT_ASSISTANT} ${reply}\n`);
    } catch (err) {
      console.error(
        `\n\x1b[31m[error] ${(err.message || "").slice(0, 200)}\x1b[0m\n`,
      );
    }
    printResumeCommand(session.goal);
    rl.close();
    return;
  }

  rl.prompt();

  let multiLineBuffer = null;

  rl.on("line", async (line) => {
    const trimmed = line.trim();

    if (trimmed === "/exit" || trimmed === "/quit") {
      printResumeCommand(session.goal);
      rl.close();
      return;
    }

    if (multiLineBuffer !== null) {
      if (
        trimmed === "```" ||
        trimmed === "```" + (multiLineBuffer.lang || "")
      ) {
        multiLineBuffer.lines.push("```");
        const full = multiLineBuffer.lines.join("\n");
        multiLineBuffer = null;
        rl.setPrompt(PROMPT_USER);
        rl.prompt();
        await handleLine(full);
        return;
      }
      multiLineBuffer.lines.push(line);
      rl.prompt();
      return;
    }

    if (trimmed.startsWith("```") && trimmed.length > 3) {
      multiLineBuffer = {
        lines: ["```" + trimmed.slice(3).trim()],
        lang: trimmed.slice(3).trim(),
      };
      rl.setPrompt(`${ANSI.dim}··· ${ANSI.reset}`);
      rl.prompt();
      return;
    }
    if (trimmed === "```") {
      multiLineBuffer = { lines: ["```"], lang: "" };
      rl.setPrompt(`${ANSI.dim}··· ${ANSI.reset}`);
      rl.prompt();
      return;
    }

    await handleLine(trimmed);
  });

  async function handleLine(text) {
    if (text === "/debug") {
      const trimmed = trimHistoryForContext(history, session.goal);
      const sysTokens = trimmed
        .filter((m) => m.role === "system")
        .reduce((s, m) => s + messageTokenCount(m), 0);
      const turnTokens = trimmed
        .filter((m) => m.role !== "system")
        .reduce((s, m) => s + messageTokenCount(m), 0);
      const total = sysTokens + TOOLS_TOKEN_ESTIMATE + turnTokens;
      console.log(`model: ${MODEL}`);
      console.log(`api: ${AI_BASE_URL}`);
      console.log(
        `NUM_CTX: ${NUM_CTX ?? "(not set — using API default, which may be as low as 2048-4096)"}`,
      );
      console.log(
        `estimated tokens — system+goal: ${sysTokens}, tool schema: ${TOOLS_TOKEN_ESTIMATE}, kept history: ${turnTokens}`,
      );
      console.log(
        `estimated total prompt tokens: ${total}  (budget target CONTEXT_TOKEN_BUDGET: ${CONTEXT_TOKEN_BUDGET})`,
      );
      if (!NUM_CTX) {
        console.log(
          "note: NUM_CTX is unset, so the API is using its own default context window, which may be",
        );
        console.log(
          "      smaller than the estimate above — if responses come back empty, set NUM_CTX explicitly.",
        );
      }
      rl.prompt();
      return;
    }

    if (text === "/goal") {
      console.log(`current goal: "${session.goal}"`);
      rl.prompt();
      return;
    }
    if (text.startsWith("/goal ")) {
      const { goal, truncated } = normalizeGoal(text.slice("/goal ".length));
      if (!goal) {
        console.log("(goal cannot be empty — it was left unchanged)");
      } else {
        session.goal = goal;
        console.log(
          `goal updated: "${session.goal}"${truncated ? ` (truncated to ${MAX_GOAL_CHARS} chars)` : ""}`,
        );
      }
      rl.prompt();
      return;
    }

    if (!text) {
      rl.prompt();
      return;
    }

    const normalized = normalizeYesNo(text);
    const outgoing = normalized ?? text;
    if (normalized) {
      console.log(`\x1b[2m(sending as: "${normalized}")\x1b[0m`);
    }

    history.push({ role: "user", content: outgoing });
    try {
      const reply = await agentTurn(history, rl, session);
      console.log(`\n${PROMPT_ASSISTANT} ${reply}\n`);
    } catch (err) {
      console.error(
        `\n\x1b[31m[error] ${(err.message || "").slice(0, 200)}\x1b[0m\n`,
      );
    }
    rl.prompt();
  }

  rl.on("close", () => process.exit(0));

  process.on("SIGINT", () => {
    rl.close();
    printResumeCommand(session.goal);
    process.exit(0);
  });
}

main();
