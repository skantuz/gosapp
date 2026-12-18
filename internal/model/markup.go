package model

import "strings"

// SpanStyle describes formatting flags for a styled text run.
type SpanStyle uint8

const (
	StylePlain  SpanStyle = 0
	StyleBold   SpanStyle = 1 << iota
	StyleItalic
	StyleStrike
	StyleCode
	StyleCodeBlock
	StyleLink
	StyleMention
)

// TextSpan is a single formatted segment parsed from WhatsApp text markup.
type TextSpan struct {
	Text  string
	Style SpanStyle
}

// ParseMarkup parses WhatsApp inline formatting (*bold*, _italic_, ~strike~,
// `code`, ```code block```) into a flat slice of styled spans.
func ParseMarkup(input string) []TextSpan {
	if input == "" {
		return nil
	}
	var spans []TextSpan
	emit := func(text string, style SpanStyle) {
		if text == "" {
			return
		}
		if len(spans) > 0 && spans[len(spans)-1].Style == style {
			spans[len(spans)-1].Text += text
			return
		}
		spans = append(spans, TextSpan{Text: text, Style: style})
	}

	i := 0
	n := len(input)
	for i < n {
		// Triple backtick code block
		if strings.HasPrefix(input[i:], "```") {
			if end := strings.Index(input[i+3:], "```"); end > 0 {
				emit(input[i+3:i+3+end], StyleCodeBlock)
				i = i + 3 + end + 3
				continue
			}
		}

		// Inline delimiters: *, _, ~, `
		ch := input[i]
		var style SpanStyle
		switch ch {
		case '*':
			style = StyleBold
		case '_':
			style = StyleItalic
		case '~':
			style = StyleStrike
		case '`':
			style = StyleCode
		}
		if style != StylePlain && isDelimiterStart(input, i) {
			if end := findClosing(input, i+1, ch); end > i+1 {
				emit(input[i+1:end], style)
				i = end + 1
				continue
			}
		}

		// URLs (http:// or https://)
		if strings.HasPrefix(input[i:], "https://") || strings.HasPrefix(input[i:], "http://") {
			end := i
			for end < n && !isSpace(input[end]) {
				end++
			}
			// Trim trailing punctuation commonly attached to URLs
			urlEnd := end
			for urlEnd > i && strings.ContainsRune(".,);:!?", rune(input[urlEnd-1])) {
				urlEnd--
			}
			emit(input[i:urlEnd], StyleLink)
			if urlEnd < end {
				emit(input[urlEnd:end], StylePlain)
			}
			i = end
			continue
		}

		// Plain character
		emit(input[i:i+1], StylePlain)
		i++
	}
	return spans
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isDelimiterStart(s string, idx int) bool {
	if idx > 0 {
		prev := s[idx-1]
		if !isSpace(prev) && prev != '(' && prev != '[' && prev != '"' && prev != '\'' {
			return false
		}
	}
	if idx+1 >= len(s) || isSpace(s[idx+1]) {
		return false
	}
	return true
}

func findClosing(s string, start int, delim byte) int {
	for j := start; j < len(s); j++ {
		if s[j] == '\n' {
			return -1
		}
		if s[j] == delim && j > start && !isSpace(s[j-1]) {
			if j+1 == len(s) || isSpace(s[j+1]) || strings.ContainsRune(".,!?;:)]\"'", rune(s[j+1])) {
				return j
			}
		}
	}
	return -1
}
