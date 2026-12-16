package printer

import (
	"regexp"
	"strings"
)

// SanitizeDisplayText strips ASCII C0 controls, DEL, and C1 controls from text
// that will be written to a terminal. API and database fields such as names,
// query text, and error messages can contain attacker-controlled escape
// sequences (CSI/OSC).
func SanitizeDisplayText(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x20, r == 0x7f:
			return -1
		case r >= 0x80 && r <= 0x9f:
			return -1
		default:
			return r
		}
	}, value)
}

// SanitizeMultilineDisplayText sanitizes each line of value while preserving
// newline separators so multi-line query text stays readable in human output.
func SanitizeMultilineDisplayText(value string) string {
	if value == "" || !strings.Contains(value, "\n") {
		return SanitizeDisplayText(value)
	}
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		lines[i] = SanitizeDisplayText(line)
	}
	return strings.Join(lines, "\n")
}

var sgrSequence = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// sanitizeStyledText is SanitizeMultilineDisplayText for strings that may
// already carry color from the helpers below: SGR color sequences are kept,
// every other control is stripped. The helpers sanitize their own input, so
// API data they wrap cannot contribute SGR sequences.
func sanitizeStyledText(value string) string {
	matches := sgrSequence.FindAllStringIndex(value, -1)
	if matches == nil {
		return SanitizeMultilineDisplayText(value)
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		b.WriteString(SanitizeMultilineDisplayText(value[last:m[0]]))
		b.WriteString(value[m[0]:m[1]])
		last = m[1]
	}
	b.WriteString(SanitizeMultilineDisplayText(value[last:]))
	return b.String()
}

func sanitizeArgs(args []interface{}) []interface{} {
	out := make([]interface{}, len(args))
	for i, arg := range args {
		switch v := arg.(type) {
		case string:
			out[i] = sanitizeStyledText(v)
		case error:
			out[i] = sanitizeStyledText(v.Error())
		default:
			out[i] = arg
		}
	}
	return out
}
