package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/somnifex/wekbgo/internal/models/api"
)

var unsupportedFormatMessage = regexp.MustCompile(
	`(?i)\b(?:unsupported|unknown|unrecognized|does not support)` +
		`(?: (?:parameter|field|argument))?[: '"\x60]+response_format\b` +
		`|\bresponse_format['"\x60 ]+(?:is )?(?:not supported|unsupported)\b`,
)

func responseFormatUnsupported(err error) bool {
	var h *api.HTTPError
	if !errors.As(err, &h) || h.StatusCode != http.StatusBadRequest && h.StatusCode != http.StatusUnprocessableEntity {
		return false
	}
	var body struct {
		Error struct {
			Param   string `json:"param"`
			Code    any    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(h.Body), &body) == nil {
		if body.Error.Param != "" && body.Error.Param != "response_format" {
			return false
		}
		if body.Error.Param == "response_format" && body.Error.Code == "unsupported_parameter" {
			return true
		}
		if body.Error.Message != "" {
			return unsupportedFormatMessage.MatchString(body.Error.Message)
		}
	}
	return unsupportedFormatMessage.MatchString(h.Body)
}

func trimLLMJSON(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\uFEFF"))
}

func cleanLLMJSON(s string) string {
	s = strings.TrimPrefix(trimLLMJSON(s), "```json")
	s = strings.TrimPrefix(s, "```")
	return repairJSONStrings(trimLLMJSON(strings.TrimSuffix(s, "```")), true)
}

// A separate JSON token suggests a missing comma, not quoted prose. A
// number followed immediately by a quote (第"6"条) is not such a token.
var nextJSONToken = regexp.MustCompile(`^([\[{]|(true|false|null|-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?)([ \t\r\n,}\]]|$))`)

func repairObjectQuotes(src string) string { return repairJSONStrings(src, false) }

// Repair only paired quotes in string values and, optionally, raw LF/CR/tab.
// Never add structural delimiters or return a partly repaired document.
func repairJSONStrings(src string, escapeControls bool) string {
	if json.Valid([]byte(src)) {
		return src
	}
	var out strings.Builder
	out.Grow(len(src))
	var stack []byte
	var previous byte
	in, value, inner := false, false, false
	for i := 0; i < len(src); i++ {
		b := src[i]
		if !in {
			switch b {
			case '{', '[':
				stack = append(stack, b)
			case '}', ']':
				if len(stack) == 0 || (b == '}' && stack[len(stack)-1] != '{') || (b == ']' && stack[len(stack)-1] != '[') {
					return src
				}
				stack = stack[:len(stack)-1]
			case '"':
				in = true
				value = false
				if len(stack) > 0 {
					top := stack[len(stack)-1]
					value = top == '{' && previous == ':' || top == '[' && (previous == '[' || previous == ',')
				}
			}
			if !strings.ContainsRune(" \t\r\n", rune(b)) {
				previous = b
			}
			out.WriteByte(b)
			continue
		}

		escaped := b == '\\'
		if escaped {
			i++
			if i == len(src) {
				return src
			}
			b = src[i]
		}
		if escapeControls && value {
			switch b {
			case '\n':
				out.WriteString(`\n`)
				continue
			case '\r':
				out.WriteString(`\r`)
				continue
			case '\t':
				out.WriteString(`\t`)
				continue
			}
		}
		if escaped {
			out.WriteByte('\\')
		} else if b == '"' {
			next := strings.TrimLeft(src[i+1:], " \t\r\n")
			switch {
			case !value, len(next) == 0, strings.ContainsRune(",}]", rune(next[0])):
				if inner {
					return src
				}
				in = false
			case next[0] == ':', !inner && (next[0] == '"' || nextJSONToken.MatchString(next)):
				return src
			default:
				inner = !inner
				out.WriteByte('\\')
			}
		}
		out.WriteByte(b)
	}
	if in || inner || len(stack) != 0 || !json.Valid([]byte(out.String())) {
		return src
	}
	return out.String()
}
