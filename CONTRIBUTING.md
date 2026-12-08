# Contributing to μ-code

Thanks for your interest! μ-code is stable (v1.0) and contributions are welcome.

## Bugs & feature requests

Open an issue at https://github.com/hrhrprasath/mu-code/issues

## Pull requests

1. Keep changes focused — one concern per PR.
2. Run `gofmt -l .` (must be empty), `go vet ./...`, and `go test ./...` before submitting.
3. Update the README if your change affects user-facing behavior.
4. Match the existing code style: Go stdlib only, no third-party dependencies, minimal comments.

## Development

μ-code is a Go module (`go.mod`) with a conventional layout: `cmd/mu` is the
entrypoint and every concern lives in its own package under `internal/`
(`app`, `agent`, `llm`, `tools`, `diff`, `filectx`, `config`, `ui`).

```bash
go build -o mu ./cmd/mu  # build for your platform
./mu --help              # smoke-test
go test ./...            # run unit tests
```

## Release pipeline

Tagging `vX.Y.Z` triggers the GitHub Actions workflow (`.github/workflows/build.yml`),
which cross-compiles native binaries for linux/darwin/windows and attaches them to the
Release. No manual release steps needed.