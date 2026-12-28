package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
)

// ParseGraph parses a complete reply without provider metadata.
func (f *Formater) ParseGraph(ctx context.Context, text string) (*types.GraphData, error) {
	local := *f
	return local.parseGraph(ctx, text, "stop")
}

var (
	graphFence    = regexp.MustCompile("(?s)```([a-zA-Z0-9_+-]*)[ \\t]*\\r?\\n?(.*?)```")
	graphCitation = regexp.MustCompile(`^\[[0-9]+\]$`)
)

// A quoted citation in prose isn't an empty extraction. Only a whole reply
// or a fenced payload can explicitly report an empty graph.
type graphCandidates struct {
	primary, embedded []string
	attempt           bool
}

func (f *Formater) graphCandidates(text string) graphCandidates {
	var c graphCandidates
	seen := make(map[string]bool)
	add := func(dst *[]string, s string) {
		s = trimLLMJSON(s)
		if s != "" && !seen[s] && len(seen) < 24 {
			seen[s] = true
			*dst = append(*dst, s)
		}
	}
	// A JSON root owns its children, including any Markdown in string values.
	// In particular, never retry an inner object as a standalone candidate.
	root := text[0] == '[' || text[0] == '{'
	if root {
		add(&c.primary, text)
	}
	if !root && f.useFences && strings.Contains(text, "```") {
		c.attempt = true
		matches := graphFence.FindAllStringSubmatch(text, 24)
		for _, preferred := range []bool{true, false} {
			for _, match := range matches {
				if (match[1] == "" || strings.EqualFold(match[1], "json")) == preferred {
					add(&c.primary, match[2])
				}
			}
		}
		// The first closing marker may itself be part of a quoted attribute.
		_, body, _ := strings.Cut(text, "```")
		if tag, rest, ok := strings.Cut(body, "\n"); ok && !strings.ContainsAny(tag, "[{\"") {
			body = rest
		}
		if end := strings.LastIndex(body, "```"); end >= 0 {
			body = body[:end]
		}
		if len(matches) <= 1 || strings.HasPrefix(strings.TrimSpace(body), "[") && !strings.Contains(body, "\n```json") {
			add(&c.primary, body)
		}
		return c
	}
	for start := 0; start < 64 && len(c.embedded) < 16; start++ {
		i := strings.IndexAny(text, "[{")
		if i < 0 {
			break
		}
		part := text[i:]
		after := strings.TrimLeft(part[1:], " \t\r\n")
		// A prose bracket such as [注] or {目录} cannot begin a record.
		if after != "" && !strings.ContainsRune(`"{}[]-0123456789ntf`, rune(after[0])) {
			end := strings.IndexByte(after, graphClose(part[0]))
			if end >= 0 && !strings.ContainsAny(after[:end], `"[{,`) {
				text = after[end+1:]
				continue
			}
			// An unclosed prose label can precede a real array on the next line.
			if line, rest, ok := strings.Cut(after, "\n"); ok && !strings.ContainsAny(line, `"[{,`) {
				text = rest
				continue
			}
			c.attempt = true
			break
		}
		end := graphRootEnd(part)
		if end == 0 {
			c.attempt = true
			// Bare quotes can expose a bracket in the string. Try the outer
			// envelope once, never any of the potentially truncated children.
			if last := strings.LastIndexByte(part, graphClose(part[0])); last > 0 {
				add(&c.embedded, part[:last+1])
			}
			add(&c.embedded, part)
			break
		}
		value := part[:end]
		text = part[end:]
		if graphCitation.MatchString(value) {
			continue
		}
		if value != "[]" && value != "{}" {
			c.attempt = true
		}
		// Do not accept the first row of an unwrapped, comma-separated list.
		if rest := strings.TrimSpace(text); strings.HasPrefix(rest, ",") || strings.HasPrefix(rest, "]") || strings.HasPrefix(rest, "}") {
			c.attempt = true
			break
		}
		add(&c.embedded, value)
	}
	return c
}

func graphClose(open byte) byte {
	if open == '[' {
		return ']'
	}
	return '}'
}

func graphRootEnd(s string) int {
	var stack []byte
	quoted := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if quoted && b == '\\' {
			i++
			continue
		}
		if b == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch b {
		case '[', '{':
			stack = append(stack, graphClose(b))
		case ']', '}':
			if len(stack) == 0 || stack[len(stack)-1] != b {
				return 0
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i + 1
			}
		}
	}
	return 0
}

func (f *Formater) parseOutput(ctx context.Context, text, finish string) ([]map[string]any, error) {
	text = trimLLMJSON(text)
	if text == "" {
		return nil, errGraphEmpty
	}
	if f.formatType != FormatTypeJSON {
		return nil, errors.New("unsupported graph format")
	}
	c := f.graphCandidates(text)
	var firstErr error
	empty := false
	for tier, group := range [][]string{c.primary, c.embedded} {
		if tier == 1 && !modelStoppedOnItsOwn(finish) {
			break
		}
		for _, repair := range []bool{false, true} {
			for _, src := range group {
				if repair {
					fixed := repairJSONStrings(src, true)
					if fixed == src {
						continue
					}
					src = fixed
				}
				candidate := *f
				items, err := candidate.decodeGraphItems(ctx, src)
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
				if len(items) > 0 {
					f.stats = candidate.stats
					f.stats.Repaired = repair
					return items, nil
				}
				if tier == 0 {
					empty = true
				}
			}
		}
	}
	if empty && firstErr == nil {
		return nil, nil
	}
	if !c.attempt && !empty {
		return nil, fmt.Errorf("%w (content_bytes=%d)", ErrModelDeclined, len(text))
	}
	if firstErr == nil {
		firstErr = errors.New("no complete graph result")
	}
	return nil, graphJSONError{cause: firstErr, offset: syntaxOffset(firstErr)}
}

func (f *Formater) decodeGraphItems(ctx context.Context, src string) ([]map[string]any, error) {
	// Validate the whole envelope (including trailing tokens). Decoding directly
	// into any with Unmarshal would round numeric identifiers to float64.
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(src), &raw); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(strings.NewReader(src))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		return nil, err
	}
	return f.extractGraphItems(ctx, parsed)
}
