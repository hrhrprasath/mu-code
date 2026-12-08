---
name: Bug report
about: Report a bug in μ-code so we can fix it
title: "[Bug] "
labels: bug
assignees: ''
---

## Describe the bug

A clear and concise description of what the bug is.

## To reproduce

Steps to reproduce the behavior:

1. Run `mu ...`
2. ...
3. See error

## Expected behavior

What you expected to happen instead.

## Actual behavior

What actually happened. Paste the full error output, including any stack trace.

## Environment

- **μ-code version:** (e.g. `1.0.0`, `mu --version`)
- **Install method:** (release binary, `./scripts/install.sh`, or built from source)
- **OS / arch:** (e.g. macOS 26.5 arm64, Ubuntu 24.04 amd64)
- **Go version:** (only if built from source, e.g. `go1.22.5`)
- **Local model backend:** (e.g. Ollama 0.32.5, llama.cpp, mlx, vLLM)
- **Model used:** (e.g. `llama3.2:3b`)

## Config

```json
{
  "model": "llama3.2:3b",
  "ai_base_url": "http://localhost:11434/v1"
}
```

## Additional context

Add any other relevant context, logs, or files here.
