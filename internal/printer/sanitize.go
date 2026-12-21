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
	return stripControls(value, "")
}

// SanitizeMultilineDisplayText is SanitizeDisplayText but keeps newlines so
// multi-line query text stays readable in human output.
func SanitizeMultilineDisplayText(value string) string {
	return stripControls(value, "\n")
}

func stripControls(value, keep string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(keep, r):
			return r
		case r < 0x20, r == 0x7f:
			return -1
		case r >= 0x80 && r <= 0x9f:
			return -1
		default:
			return r
		}
	}, value)
}

var sgrSequence = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// sgrParams are the SGR parameters the color helpers below emit (reset, bold,
// faint, bold reset, and foreground colors). Printf arguments can't be told
// apart from helper output, so only these survive; conceal, reverse, blink,
// and background colors are stripped like any other control.
var sgrParams = map[string]bool{
	"": true, "0": true, "1": true, "2": true, "22": true,
	"30": true, "31": true, "32": true, "33": true, "34": true,
}

func allowedSGR(params string) bool {
	for _, p := range strings.Split(params, ";") {
		if !sgrParams[p] {
			return false
		}
	}
	return true
}

// sanitizeStyledText sanitizes Printf arguments, which may already carry color
// from the helpers below. Allowed SGR sequences, newlines, and tabs are kept;
// every other control is stripped.
func sanitizeStyledText(value string) string {
	var b strings.Builder
	last := 0
	for _, m := range sgrSequence.FindAllStringSubmatchIndex(value, -1) {
		if !allowedSGR(value[m[2]:m[3]]) {
			continue
		}
		b.WriteString(stripControls(value[last:m[0]], "\n\t"))
		b.WriteString(value[m[0]:m[1]])
		last = m[1]
	}
	b.WriteString(stripControls(value[last:], "\n\t"))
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
