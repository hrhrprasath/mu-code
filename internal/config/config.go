// Package config loads, saves and applies μ-code settings.
//
// Settings live in ~/.mu-code/config.json and are overridden by env vars.
// The resolved values are exported package vars so the rest of the program can
// read them without threading a struct through every call.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

const dirSuffix = ".mu-code"

// Resolved settings (defaults → config file → env vars → CLI flags).
var (
	Model               string
	AIBaseURL           = "http://localhost:11434/v1"
	AutoApprove         = false
	Think               = false
	MaxOutputChars      = 3000
	MaxToolIters        = 12
	MaxDangerousPerTurn = 6
	RepeatedErrorLimit  = 3
	MaxReadsPerTurn     = 5
	ContextTokenBudget  = 6000
	HistoryKeepTurns    = 4
	NumCtx              = 0
	FileTokenLimit      = 4000
	MaxGoalChars        = 300

	Dir  string
	Path string
)

// Config mirrors ~/.mu-code/config.json. Pointer fields distinguish
// "unset" (nil) from an explicit value so config merging is exact.
type Config struct {
	Model               string `json:"model"`
	AIBaseURL           string `json:"ai_base_url"`
	AutoApprove         *bool  `json:"auto_approve"`
	Think               *bool  `json:"think"`
	ToolOutputCharLimit *int   `json:"tool_output_char_limit"`
	MaxToolIters        *int   `json:"max_tool_iters"`
	MaxDangerousPerTurn *int   `json:"max_dangerous_per_turn"`
	RepeatedErrorLimit  *int   `json:"repeated_error_limit"`
	MaxReadsPerTurn     *int   `json:"max_reads_per_turn"`
	ContextTokenBudget  *int   `json:"context_token_budget"`
	HistoryKeepTurns    *int   `json:"history_keep_turns"`
	NumCtx              *int   `json:"num_ctx"`
	FileTokenLimit      *int   `json:"file_token_limit"`
	MaxGoalChars        *int   `json:"max_goal_chars"`
}

// InitPaths resolves the config directory and file location.
func InitPaths() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	Dir = filepath.Join(home, dirSuffix)
	Path = filepath.Join(Dir, "config.json")
}

// Load reads the config file, returning nil when it is missing or invalid.
func Load() *Config {
	b, err := os.ReadFile(Path)
	if err != nil {
		return nil
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil
	}
	return &cfg
}

// Save writes the config file with 0600 permissions.
func Save(cfg *Config) {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(Dir, 0o700); err != nil {
		return
	}
	_ = os.WriteFile(Path, append(b, '\n'), 0o600)
}

// Apply merges non-empty config-file values over the defaults.
func Apply(cfg *Config) {
	if cfg == nil {
		return
	}
	if cfg.AIBaseURL != "" {
		AIBaseURL = cfg.AIBaseURL
	}
	if cfg.Model != "" {
		Model = cfg.Model
	}
	if cfg.AutoApprove != nil {
		AutoApprove = *cfg.AutoApprove
	}
	if cfg.Think != nil {
		Think = *cfg.Think
	}
	if cfg.ToolOutputCharLimit != nil {
		MaxOutputChars = *cfg.ToolOutputCharLimit
	}
	if cfg.MaxToolIters != nil {
		MaxToolIters = *cfg.MaxToolIters
	}
	if cfg.MaxDangerousPerTurn != nil {
		MaxDangerousPerTurn = *cfg.MaxDangerousPerTurn
	}
	if cfg.RepeatedErrorLimit != nil {
		RepeatedErrorLimit = *cfg.RepeatedErrorLimit
	}
	if cfg.MaxReadsPerTurn != nil {
		MaxReadsPerTurn = *cfg.MaxReadsPerTurn
	}
	if cfg.ContextTokenBudget != nil {
		ContextTokenBudget = *cfg.ContextTokenBudget
	}
	if cfg.HistoryKeepTurns != nil {
		HistoryKeepTurns = *cfg.HistoryKeepTurns
	}
	if cfg.NumCtx != nil {
		NumCtx = *cfg.NumCtx
	}
	if cfg.FileTokenLimit != nil {
		FileTokenLimit = *cfg.FileTokenLimit
	}
	if cfg.MaxGoalChars != nil {
		MaxGoalChars = *cfg.MaxGoalChars
	}
}

func envInt(key string, dst *int) {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		*dst = v
	}
}

func envBool(key string, dst *bool) {
	if os.Getenv(key) == "1" {
		*dst = true
	}
}

// ApplyEnvOverrides lets environment variables win over the config file.
func ApplyEnvOverrides() {
	if v := os.Getenv("AI_BASE_URL"); v != "" {
		AIBaseURL = v
	}
	if v := os.Getenv("MODEL"); v != "" {
		Model = v
	}
	envBool("AUTO_APPROVE", &AutoApprove)
	envBool("THINK", &Think)
	envInt("TOOL_OUTPUT_CHAR_LIMIT", &MaxOutputChars)
	envInt("MAX_TOOL_ITERS", &MaxToolIters)
	envInt("MAX_DANGEROUS_PER_TURN", &MaxDangerousPerTurn)
	envInt("REPEATED_ERROR_LIMIT", &RepeatedErrorLimit)
	envInt("MAX_READS_PER_TURN", &MaxReadsPerTurn)
	envInt("CONTEXT_TOKEN_BUDGET", &ContextTokenBudget)
	envInt("HISTORY_KEEP_TURNS", &HistoryKeepTurns)
	envInt("NUM_CTX", &NumCtx)
	envInt("FILE_TOKEN_LIMIT", &FileTokenLimit)
	envInt("MAX_GOAL_CHARS", &MaxGoalChars)
}
