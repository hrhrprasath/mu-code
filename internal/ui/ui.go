// Package ui holds terminal presentation concerns: ANSI colours, prompts,
// line input and confirmation.
package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/hrhrprasath/mu-code/internal/config"
)

// ANSI colour sequences.
var (
	Red    = "\x1b[31m"
	Green  = "\x1b[32m"
	Cyan   = "\x1b[36m"
	Yellow = "\x1b[33m"
	Bold   = "\x1b[1m"
	Dim    = "\x1b[2m"
	Reset  = "\x1b[0m"
)

// Prompts shown in the REPL.
const (
	PromptUser      = "\x01\x1b[1m\x1b[32m\x02you>\x01\x1b[0m\x02 "
	PromptAssistant = "\x1b[1m\x1b[36mμ >\x1b[0m"
	PromptConfirm   = "\x1b[1m\x1b[33mRun this?\x1b[0m [y/N] "
)

var inputReader = bufio.NewReader(os.Stdin)

// ReadLine reads one line from stdin, tolerating a final line without a newline.
func ReadLine() (string, error) {
	line, err := inputReader.ReadString('\n')
	if err != nil {
		if len(line) > 0 {
			return strings.TrimRight(line, "\r\n"), nil
		}
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// Confirm prints a preview and asks for approval, auto-approving when configured.
func Confirm(preview string) bool {
	fmt.Println(preview)
	if config.AutoApprove {
		return true
	}
	ans, _ := ReadLine()
	normalized := strings.ToLower(strings.TrimSpace(ans))
	return normalized == "y" || normalized == "yes"
}

// SliceStart returns the first n bytes of s, for compact error messages.
func SliceStart(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
