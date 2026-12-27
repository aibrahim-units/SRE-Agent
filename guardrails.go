package main

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrCommandBlocked is returned when a proposed command violates guardrail policy.
	ErrCommandBlocked = errors.New("command blocked by guardrails")
)

var forbiddenShellTokens = []string{";", "&&", "||", "|", "`", "$(", ">", "<", "\n", "\r"}

var forbiddenKeywords = map[string]bool{
	"delete":      true,
	"exec":        true,
	"apply":       true,
	"patch":       true,
	"edit":        true,
	"drain":       true,
	"cordon":      true,
	"taint":       true,
	"secret":      true,
	"secrets":     true,
	"kube-system": true,
	"kube-public": true,
}

var allowedSubcommands = map[string]bool{
	"get":      true,
	"describe": true,
	"logs":     true,
	"rollout":  true,
	"set":      true,
	"scale":    true,
}

// ValidateCommand checks a proposed kubectl command against strict safety rules
// and returns the split argument slice (safe for exec.Command without a shell).
func ValidateCommand(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty command", ErrCommandBlocked)
	}

	for _, tok := range forbiddenShellTokens {
		if strings.Contains(trimmed, tok) {
			return nil, fmt.Errorf("%w: forbidden shell token %q", ErrCommandBlocked, tok)
		}
	}

	args := strings.Fields(trimmed)
	if len(args) < 2 {
		return nil, fmt.Errorf("%w: incomplete command", ErrCommandBlocked)
	}
	if args[0] != "kubectl" {
		return nil, fmt.Errorf("%w: only kubectl is allowed, got %q", ErrCommandBlocked, args[0])
	}

	// Reject any forbidden keyword or namespace anywhere in the arguments.
	subcmd := ""
	for i := 1; i < len(args); i++ {
		arg := args[i]
		lower := strings.ToLower(arg)

		if forbiddenKeywords[lower] {
			return nil, fmt.Errorf("%w: forbidden keyword %q", ErrCommandBlocked, arg)
		}

		// Skip the namespace flag value when locating the kubectl subcommand.
		if (arg == "-n" || arg == "--namespace") && i+1 < len(args) {
			ns := strings.ToLower(args[i+1])
			if forbiddenKeywords[ns] {
				return nil, fmt.Errorf("%w: forbidden namespace %q", ErrCommandBlocked, args[i+1])
			}
			i++
			continue
		}
		if strings.HasPrefix(lower, "--namespace=") {
			ns := strings.TrimPrefix(lower, "--namespace=")
			if forbiddenKeywords[ns] {
				return nil, fmt.Errorf("%w: forbidden namespace %q", ErrCommandBlocked, ns)
			}
			continue
		}
		if subcmd == "" && !strings.HasPrefix(arg, "-") {
			subcmd = lower
		}
	}

	if subcmd == "" || !allowedSubcommands[subcmd] {
		return nil, fmt.Errorf("%w: subcommand %q is not in allowlist", ErrCommandBlocked, subcmd)
	}

	return args, nil
}
