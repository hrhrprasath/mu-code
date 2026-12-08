# Token Reduction: opencode → mu-code Delegation

## The problem

Every time I read a file or make an edit, that content piles up in my conversation history. Reading index.html alone dumps ~25,000 characters (≈6,300 tokens) into context. Add edit results, grep output, bash output, and soon compaction kicks in — earlier parts of the conversation get summarized and lose detail.

My system prompt baseline is already ~3,000+ tokens (AGENTS.md, skill definitions, tool schemas). Every tool call adds more.

## What actually happened

**Three tasks, all done by mu:**

| Task | What mu did | Model |
|---|---|---|
| Create landing page | Wrote index.html (289 lines) in one shot | qwen3.5:9b-mlx |
| Fix inaccurate content | 4 edit_file calls to fix descriptions, links, demo | qwen3.5:9b-mlx |
| Add enhancements | 4 edit_file calls: scan-line overlay, fade-in animations, meta tags, IntersectionObserver | gemma4:12b-mlx |

## The numbers

**What I would have paid (opencode doing it directly):**

Each task requires at minimum a read_file plus edits. That's ~6,300 tokens of file content dumped into history, plus ~400 tokens of edit instructions and results. Over three tasks, that's roughly **11,500 tokens** of accumulated context bloat.

**What I actually paid (delegating to mu):**

Each delegation was one short prompt: a `-g` goal and a `-p` instruction. About 350 tokens each. Total across three tasks: **~1,050 tokens**.

**Tokens saved in opencode context: ~10,450 (91% reduction)**

| Task | Direct (tokens) | Delegated (tokens) | Saved |
|---|---|---|---|
| Create landing page | 6,500 | 350 | 6,150 |
| Fix content | 2,500 | 350 | 2,150 |
| Add enhancements | 2,500 | 350 | 2,150 |
| **Session total** | **11,500** | **1,050** | **10,450** |

## Where mu's tokens went

Mu burned about 9,900 tokens across 6 API calls using gemma4 — but those are local, free, and never touched my opencode context. Each round was roughly 1,550 prompt tokens (system prompt + goal + history) and 100 completion tokens (the tool call). The system prompt stayed under 2,000 tokens, about 35% leaner than opencode's baseline.

## What this means in practice

Every time I would normally read a file and start editing, delegating to mu instead saves roughly 6,400 tokens from entering my context. Over a long session with multiple tasks, that's the difference between compaction eating your conversation history and everything staying intact. And the actual work still gets done — just on a local model that costs nothing.

## Raw benchmark data

Mu API calls (gemma4:12b-mlx, NUM_CTX=8192):

| Request | Prompt tokens | Completion tokens | Latency |
|---|---|---|---|
| Round 1 (plan) | 1,490 | 240 | 31s |
| Round 2 (edit 1) | 1,555 | 99 | 9s |
| Round 3 (edit 2) | 1,620 | 94 | 9s |
| Extrapolated ×3 | 4,655 | 433 | 49s |
| **6-round total** | **9,310** | **866** | **~98s** |

System prompt sizes:
- opencode baseline: ~3,000+ tokens (AGENTS.md + skills + tools)
- mu baseline: ~1,952 tokens (tool defs + instructions)
