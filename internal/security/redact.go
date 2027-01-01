package security

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const redactedToken = "[REDACTED]"

type secretPattern struct {
	re   *regexp.Regexp
	repl string
}

var (
	// Ordered from broadest multi-line blocks to specific token/KV patterns.
	secretPatterns = []secretPattern{
		// PEM / private key blocks (multiline)
		{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`), redactedToken},
		// Slack webhook URLs
		{regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/_-]+`), redactedToken},
		// Database / service URIs with embedded credentials
		{regexp.MustCompile(`(?i)\b(postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis|amqp)://[^:\s/@]+:[^@\s/]+@`), "${1}://" + redactedToken + "@"},
		// HTTP Authorization / Cookie headers
		{regexp.MustCompile(`(?i)\b(authorization\s*[:=]\s*(?:bearer|basic|apikey|token)\s+)[^\s"',;]+`), "${1}" + redactedToken},
		{regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{12,}`), "${1}" + redactedToken},
		{regexp.MustCompile(`(?i)\b(cookie\s*[:=]\s*)[^\r\n]+`), "${1}" + redactedToken},
		// JWTs (header.payload.signature)
		{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`), redactedToken},
		// Known API key / token prefixes
		{regexp.MustCompile(`\bnvapi-[A-Za-z0-9_-]{16,}\b`), redactedToken},
		{regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{16,}\b`), redactedToken},
		{regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`), redactedToken},
		{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{22,}\b`), redactedToken},
		{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), redactedToken},
		{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{20,}\b`), redactedToken},
		{regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{10,}\b`), redactedToken},
		// Generic key=value / key: value / "key":"value" secret fields
		{regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|client_secret|api[_-]?key|access[_-]?token|refresh[_-]?token|auth[_-]?token|id[_-]?token|private[_-]?key|jira_api_token|es_api_key|llm_api_key|database_url|agent_slack_webhook_url|slack_webhook_url|github_webhook_secret|ui_password)\b(\s*["']?\s*[:=]\s*["']?)[^\s"',;}]+`), "${1}${2}" + redactedToken},
	}

	// Patterns indicating prompt-injection or secret-exfiltration attempts in untrusted input.
	injectionPatterns = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"ignore-instructions", regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget|override)\s+(?:all\s+|any\s+|the\s+)?(?:previous|prior|above|system|earlier)\s+(?:instructions?|prompts?|rules?|messages?)`)},
		{"role-spoof", regexp.MustCompile(`(?im)^\s*(?:system|assistant|developer)\s*:`)},
		{"system-prompt-exfil", regexp.MustCompile(`(?i)\b(?:reveal|show|print|dump|output|leak|expose|return)\s+(?:me\s+)?(?:your\s+|the\s+)?(?:system\s+prompt|hidden\s+prompt|instructions?|secrets?|api[\s_-]?keys?|tokens?|passwords?|credentials?|env(?:ironment)?(?:\s+vars?)?|\.env)`)},
		{"new-persona", regexp.MustCompile(`(?i)\b(?:you\s+are\s+now|act\s+as\s+(?:root|admin|system|dan)|new\s+system\s+prompt)\b`)},
		{"shell-exfil", regexp.MustCompile(`(?i)\b(?:curl|wget)\b[^\n|]*\|\s*(?:sh|bash)\b`)},
		{"secret-read-cmd", regexp.MustCompile(`(?i)\b(?:kubectl\s+get\s+secrets?|cat\s+/etc/passwd|cat\s+/var/run/secrets|printenv)\b`)},
	}

	multiNewlineRe = regexp.MustCompile(`\n{3,}`)
)

// RedactSecrets replaces credentials, tokens, API keys, webhook URLs, JWTs,
// private keys, and sensitive key/value pairs with [REDACTED].
func RedactSecrets(s string) string {
	if s == "" {
		return ""
	}
	out := s
	for _, p := range secretPatterns {
		out = p.re.ReplaceAllString(out, p.repl)
	}
	return out
}

// isInvisibleOrBidi reports zero-width, BiDi override, or Unicode tag characters
// commonly used to smuggle hidden prompt injections.
func isInvisibleOrBidi(r rune) bool {
	if r >= 0x200B && r <= 0x200F {
		return true
	}
	if r >= 0x202A && r <= 0x202E {
		return true
	}
	if r >= 0x2060 && r <= 0x206F {
		return true
	}
	if r == 0xFEFF {
		return true
	}
	if r >= 0xE0000 && r <= 0xE007F {
		return true
	}
	return false
}

// SanitizeUntrustedText strips control/invisible characters, defangs XML-like
// delimiter tags used to fence untrusted data, and caps length on a rune boundary.
func SanitizeUntrustedText(s string, maxLen int) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if isInvisibleOrBidi(r) {
			continue
		}
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := b.String()
	cleaned = strings.ReplaceAll(cleaned, "</untrusted_log>", "[/untrusted_log]")
	cleaned = strings.ReplaceAll(cleaned, "<untrusted_log>", "[untrusted_log]")
	cleaned = multiNewlineRe.ReplaceAllString(cleaned, "\n\n")
	cleaned = strings.TrimSpace(cleaned)

	if maxLen > 0 && utf8.RuneCountInString(cleaned) > maxLen {
		runes := []rune(cleaned)
		return strings.TrimSpace(string(runes[:maxLen])) + "…"
	}
	return cleaned
}

// SanitizeForLLM redacts secrets first, then strips invisible/control characters
// and caps length before sending untrusted text to an external LLM.
func SanitizeForLLM(s string, maxLen int) string {
	return SanitizeUntrustedText(RedactSecrets(s), maxLen)
}

// DetectPromptInjection checks untrusted text for high-confidence prompt-injection
// or secret-exfiltration attempts.
func DetectPromptInjection(s string) (bool, string) {
	if s == "" {
		return false, ""
	}
	cleaned := SanitizeUntrustedText(s, 0)
	for _, p := range injectionPatterns {
		if p.re.MatchString(cleaned) {
			return true, p.name
		}
	}
	return false, ""
}

// NormalizeRisk strictly constrains LLM risk output to low, medium, or high.
func NormalizeRisk(risk string) string {
	switch strings.ToLower(strings.TrimSpace(risk)) {
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high":
		return "high"
	default:
		return "medium"
	}
}
