package k8s

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrCommandBlocked is returned when a proposed command violates guardrail policy.
var ErrCommandBlocked = errors.New("command blocked by guardrails")

const maxCommandLength = 300

var forbiddenShellTokens = []string{";", "&&", "||", "|", "`", "$(", ">", "<", "\n", "\r", "/var/run/secrets"}

var forbiddenKeywords = map[string]bool{
	"delete":             true,
	"exec":               true,
	"apply":              true,
	"patch":              true,
	"edit":               true,
	"drain":              true,
	"cordon":             true,
	"taint":              true,
	"secret":             true,
	"secrets":            true,
	"configmap":          true,
	"configmaps":         true,
	"cm":                 true,
	"serviceaccount":     true,
	"serviceaccounts":    true,
	"sa":                 true,
	"role":               true,
	"roles":              true,
	"rolebinding":        true,
	"rolebindings":       true,
	"clusterrole":        true,
	"clusterroles":       true,
	"clusterrolebinding": true,
	"env":                true,
	"printenv":           true,
	"export":             true,
	"kube-system":        true,
	"kube-public":        true,
	"kube-node-lease":    true,
	"sre-agent-secrets":  true,
	"[redacted]":         true,
}

var forbiddenFlagPrefixes = []string{
	"--token",
	"--password",
	"--kubeconfig",
	"--as",
	"--client-certificate",
	"--client-key",
	"--show-managed-fields",
	"-o=yaml",
	"-o=json",
	"--output=yaml",
	"--output=json",
	"-oyaml",
	"-ojson",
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
// and returns the split argument slice.
func ValidateCommand(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty command", ErrCommandBlocked)
	}
	if len(trimmed) > maxCommandLength {
		return nil, fmt.Errorf("%w: command exceeds max length %d", ErrCommandBlocked, maxCommandLength)
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) || (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) || r == 0xFEFF {
			return nil, fmt.Errorf("%w: forbidden control or invisible character", ErrCommandBlocked)
		}
	}

	lowerRaw := strings.ToLower(trimmed)
	for _, tok := range forbiddenShellTokens {
		if strings.Contains(lowerRaw, tok) {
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

	subcmd := ""
	for i := 1; i < len(args); i++ {
		arg := args[i]
		lower := strings.ToLower(arg)

		// Block credential/impersonation/raw-dump flags.
		for _, prefix := range forbiddenFlagPrefixes {
			if lower == prefix || strings.HasPrefix(lower, prefix+"=") {
				return nil, fmt.Errorf("%w: forbidden flag %q", ErrCommandBlocked, arg)
			}
		}
		if (lower == "-o" || lower == "--output") && i+1 < len(args) {
			fmtVal := strings.ToLower(args[i+1])
			if fmtVal == "yaml" || fmtVal == "json" || fmtVal == "go-template" || strings.HasPrefix(fmtVal, "jsonpath") {
				return nil, fmt.Errorf("%w: forbidden output format %q", ErrCommandBlocked, args[i+1])
			}
		}

		// Block forbidden resource names/types including type/name forms (e.g. secret/db-creds).
		if forbiddenKeywords[lower] {
			return nil, fmt.Errorf("%w: forbidden keyword %q", ErrCommandBlocked, arg)
		}
		if slashIdx := strings.IndexByte(lower, '/'); slashIdx > 0 {
			resType := lower[:slashIdx]
			if forbiddenKeywords[resType] {
				return nil, fmt.Errorf("%w: forbidden resource %q", ErrCommandBlocked, arg)
			}
		}

		if (arg == "-n" || arg == "--namespace") && i+1 < len(args) {
			ns := strings.ToLower(args[i+1])
			if forbiddenKeywords[ns] {
				return nil, fmt.Errorf("%w: forbidden namespace %q", ErrCommandBlocked, args[i+1])
			}
			i++
			continue
		}
		if strings.HasPrefix(lower, "--namespace=") || strings.HasPrefix(lower, "-n=") {
			ns := strings.TrimPrefix(strings.TrimPrefix(lower, "--namespace="), "-n=")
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
