package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

const (
	configDirSuffix = ".mu-code"
	bashTimeoutMS   = 30000
	charsPerToken   = 4
	fileSniffBytes  = 8192
	maxBufferBytes  = 10 * 1024 * 1024
	maxDiffChars    = 4000
	diffDPCellCap   = 4_000_000
)

var (
	aiBaseURL           = "http://localhost:11434/v1"
	model               string
	autoApprove         = false
	think               = false
	maxOutputChars      = 3000
	maxToolIters        = 12
	maxDangerousPerTurn = 6
	repeatedErrorLimit  = 3
	maxReadsPerTurn     = 5
	contextTokenBudget  = 6000
	historyKeepTurns    = 4
	numCtx              = 0
	fileTokenLimit      = 4000
	maxGoalChars        = 300

	configDir  string
	configPath string

	version = "dev"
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

func initPaths() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	configDir = filepath.Join(home, configDirSuffix)
	configPath = filepath.Join(configDir, "config.json")
}

func loadConfig() *Config {
	b, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil
	}
	return &cfg
}

func saveConfig(cfg *Config) {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return
	}
	_ = os.WriteFile(configPath, append(b, '\n'), 0o600)
}

func applyConfig(cfg *Config) {
	if cfg == nil {
		return
	}
	if cfg.AIBaseURL != "" {
		aiBaseURL = cfg.AIBaseURL
	}
	if cfg.Model != "" {
		model = cfg.Model
	}
	if cfg.AutoApprove != nil {
		autoApprove = *cfg.AutoApprove
	}
	if cfg.Think != nil {
		think = *cfg.Think
	}
	if cfg.ToolOutputCharLimit != nil {
		maxOutputChars = *cfg.ToolOutputCharLimit
	}
	if cfg.MaxToolIters != nil {
		maxToolIters = *cfg.MaxToolIters
	}
	if cfg.MaxDangerousPerTurn != nil {
		maxDangerousPerTurn = *cfg.MaxDangerousPerTurn
	}
	if cfg.RepeatedErrorLimit != nil {
		repeatedErrorLimit = *cfg.RepeatedErrorLimit
	}
	if cfg.MaxReadsPerTurn != nil {
		maxReadsPerTurn = *cfg.MaxReadsPerTurn
	}
	if cfg.ContextTokenBudget != nil {
		contextTokenBudget = *cfg.ContextTokenBudget
	}
	if cfg.HistoryKeepTurns != nil {
		historyKeepTurns = *cfg.HistoryKeepTurns
	}
	if cfg.NumCtx != nil {
		numCtx = *cfg.NumCtx
	}
	if cfg.FileTokenLimit != nil {
		fileTokenLimit = *cfg.FileTokenLimit
	}
	if cfg.MaxGoalChars != nil {
		maxGoalChars = *cfg.MaxGoalChars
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

func applyEnvOverrides() {
	if v := os.Getenv("AI_BASE_URL"); v != "" {
		aiBaseURL = v
	}
	if v := os.Getenv("MODEL"); v != "" {
		model = v
	}
	envBool("AUTO_APPROVE", &autoApprove)
	envBool("THINK", &think)
	envInt("TOOL_OUTPUT_CHAR_LIMIT", &maxOutputChars)
	envInt("MAX_TOOL_ITERS", &maxToolIters)
	envInt("MAX_DANGEROUS_PER_TURN", &maxDangerousPerTurn)
	envInt("REPEATED_ERROR_LIMIT", &repeatedErrorLimit)
	envInt("MAX_READS_PER_TURN", &maxReadsPerTurn)
	envInt("CONTEXT_TOKEN_BUDGET", &contextTokenBudget)
	envInt("HISTORY_KEEP_TURNS", &historyKeepTurns)
	envInt("NUM_CTX", &numCtx)
	envInt("FILE_TOKEN_LIMIT", &fileTokenLimit)
	envInt("MAX_GOAL_CHARS", &maxGoalChars)
}
