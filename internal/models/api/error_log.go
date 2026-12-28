package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrorLogSummary returns a log-safe description of a model/transport error.
// It deliberately omits provider response bodies, prompts, answers, reasoning,
// URLs and credentials.
func ErrorLogSummary(err error) string {
	if err == nil {
		return ""
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		code := ""
		var body struct {
			Error struct {
				Code any    `json:"code"`
				Type string `json:"type"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(httpErr.Body), &body) == nil {
			if body.Error.Code != nil {
				code = safeLogToken(fmt.Sprint(body.Error.Code))
			}
			if code == "" && body.Error.Type != "" {
				code = safeLogToken(body.Error.Type)
			}
		}
		if code != "" {
			return fmt.Sprintf("http_status=%d code=%s body_bytes=%d", httpErr.StatusCode, code, len(httpErr.Body))
		}
		return fmt.Sprintf("http_status=%d body_bytes=%d", httpErr.StatusCode, len(httpErr.Body))
	}
	var transportErr *TransportError
	if errors.As(err, &transportErr) {
		return fmt.Sprintf("transport_op=%s cause_type=%T", safeLogToken(transportErr.Op), transportErr.Err)
	}
	return fmt.Sprintf("error_type=%T", err)
}

func safeLogToken(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '=' || r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, s)
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}
