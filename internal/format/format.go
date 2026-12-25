package format

import (
	"strings"
)

type sourceLine struct {
	text   string
	ending string
}

func Source(src string) string {
	lines := splitLines(src)
	var out strings.Builder
	indent := 0
	prevBlank := false
	pendingBlank := false
	inString := false

	for _, source := range lines {
		raw := source.text
		if inString {
			inString, _ = scanString(raw, true)
			out.WriteString(raw)
			if source.ending != "" {
				if inString {
					out.WriteString(source.ending)
				} else {
					out.WriteByte('\n')
				}
			}
			prevBlank = false
			continue
		}

		line := strings.TrimSpace(raw)
		if line == "" {
			if out.Len() > 0 && !prevBlank {
				pendingBlank = true
				prevBlank = true
			}
			continue
		}
		prevBlank = false

		nextInString, stringStart := scanString(raw, false)
		formatLine := line
		if nextInString {
			formatLine = strings.TrimLeft(raw[:stringStart], " \t\r")
		}
		lower := normalizeWords(stripComment(formatLine))

		if isDedentBefore(lower) && indent > 0 {
			indent--
		}

		if out.Len() > 0 && pendingBlank {
			out.WriteByte('\n')
		}
		pendingBlank = false
		out.WriteString(strings.Repeat("    ", indent))
		out.WriteString(formatLine)
		if nextInString {
			out.WriteString(raw[stringStart:])
		}
		if source.ending != "" {
			if nextInString {
				out.WriteString(source.ending)
			} else {
				out.WriteByte('\n')
			}
		}

		if isIndentAfter(lower) {
			indent++
		}
		inString = nextInString
	}
	if out.Len() == 0 {
		return ""
	}
	formatted := out.String()
	if !strings.HasSuffix(formatted, "\n") {
		formatted += "\n"
	}
	return formatted
}

func splitLines(src string) []sourceLine {
	parts := strings.SplitAfter(src, "\n")
	lines := make([]sourceLine, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		line := sourceLine{text: part}
		if strings.HasSuffix(part, "\n") {
			line.ending = "\n"
			line.text = strings.TrimSuffix(part, "\n")
			if strings.HasSuffix(line.text, "\r") {
				line.ending = "\r\n"
				line.text = strings.TrimSuffix(line.text, "\r")
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func scanString(line string, inString bool) (bool, int) {
	stringStart := -1
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '\\' && inString && i+1 < len(line) {
			i++
			continue
		}
		if ch == '#' && !inString {
			break
		}
		if ch == '"' {
			if inString {
				inString = false
				stringStart = -1
			} else {
				inString = true
				stringStart = i
			}
		}
	}
	if !inString {
		return false, -1
	}
	return true, stringStart
}

func stripComment(line string) string {
	inStr := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '\\' && inStr && i+1 < len(line) {
			i++
			continue
		}
		if ch == '"' {
			inStr = !inStr
			continue
		}
		if ch == '#' && !inStr {
			return strings.TrimSpace(line[:i])
		}
	}
	return line
}

func normalizeWords(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func hasPrefixPhrase(lower, phrase string) bool {
	if lower == phrase || strings.HasPrefix(lower, phrase+" ") || strings.HasPrefix(lower, phrase+".") {
		return true
	}
	return false
}

func isDedentBefore(lower string) bool {
	for _, p := range []string{
		"end check",
		"end repeat",
		"end each",
		"end define",
		"end try",
		"stop here",
		"otherwise",
		"on error",
	} {
		if hasPrefixPhrase(lower, p) {
			return true
		}
	}
	return false
}

func isIndentAfter(lower string) bool {
	if hasPrefixPhrase(lower, "please") {
		lower = strings.TrimSpace(strings.TrimPrefix(lower, "please"))
	}
	for _, p := range []string{
		"check if",
		"in case that",
		"otherwise check if",
		"otherwise",
		"repeat while",
		"repeat until",
		"for each",
		"define",
		"try",
		"on error",
	} {
		if hasPrefixPhrase(lower, p) {
			return true
		}
	}
	return false
}
