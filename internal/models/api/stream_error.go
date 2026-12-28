package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

const (
	StreamErrorRateLimit = "rate_limit"
	StreamErrorTransient = "transient"
	StreamErrorPermanent = "permanent"
	StreamErrorCanceled  = "canceled"
)

// StreamErrorDetails preserves structured fields from a provider SSE error.
type StreamErrorDetails struct {
	Message string `json:"message"`
	Status  any    `json:"status,omitempty"`
	Code    any    `json:"code,omitempty"`
	Type    string `json:"type,omitempty"`
	Param   any    `json:"param,omitempty"`
}

func (e *StreamErrorDetails) Error() string {
	message := e.Message
	if message == "" {
		message = "unknown error"
	}
	return "API stream error: " + message
}

// StatusCode normalizes numeric provider statuses without losing the raw field.
func (e StreamErrorDetails) StatusCode() int {
	for _, value := range []any{e.Status, e.Code} {
		status, err := strconv.Atoi(fmt.Sprint(value))
		if err == nil && status >= 100 && status < 600 {
			return status
		}
	}
	return 0
}

// ClassifyStreamError keeps unknown provider errors permanent so a missing
// vendor field can never turn a bad request into a billed fallback attempt.
func ClassifyStreamError(details StreamErrorDetails, cause error) string {
	if errors.Is(cause, context.Canceled) {
		return StreamErrorCanceled
	}
	if errors.Is(cause, ErrBudget) {
		return StreamErrorPermanent
	}
	var provider *StreamErrorDetails
	if errors.As(cause, &provider) {
		details = *provider
	}
	var httpErr *HTTPError
	if errors.As(cause, &httpErr) {
		var envelope struct {
			Error *StreamErrorDetails `json:"error"`
		}
		if json.Unmarshal([]byte(httpErr.Body), &envelope) == nil && envelope.Error != nil {
			details = *envelope.Error
		}
		details.Status = httpErr.StatusCode
	}
	var rateLimit, transient, permanent bool
	for _, value := range []any{details.Code, details.Type, details.Status} {
		switch strings.ToLower(strings.TrimSpace(fmt.Sprint(value))) {
		case "canceled", "cancelled", "cancellation_error", "request_canceled", "request_cancelled":
			return StreamErrorCanceled
		case "insufficient_quota", "budget_exceeded", "budget_limit_exceeded", "billing_hard_limit_reached", "billing_not_active", "insufficient_balance",
			"invalid_api_key", "authentication_error", "authentication", "unauthenticated", "permission_error", "permission_denied", "unauthorized", "forbidden",
			"invalid_request", "invalid_request_error", "invalid_argument", "validation_error", "context_length_exceeded":
			permanent = true
		case "rate_limit", "rate_limit_error", "rate_limit_exceeded", "too_many_requests", "resource_exhausted":
			rateLimit = true
		case "overloaded_error", "overloaded", "server_error", "internal_error", "internal_server_error", "api_error", "internal", "unavailable", "service_unavailable", "deadline_exceeded", "request_timeout":
			transient = true
		}
	}
	status := details.StatusCode()
	if permanent || status >= 400 && status < 500 && status != 408 && status != 429 {
		return StreamErrorPermanent
	}
	if rateLimit || status == 429 {
		return StreamErrorRateLimit
	}
	if transient || status == 408 || status >= 500 && status < 600 {
		return StreamErrorTransient
	}
	if errors.Is(cause, context.DeadlineExceeded) || errors.Is(cause, io.EOF) || errors.Is(cause, io.ErrUnexpectedEOF) {
		return StreamErrorTransient
	}
	var transport *TransportError
	if errors.As(cause, &transport) {
		return StreamErrorTransient
	}
	var network net.Error
	if errors.As(cause, &network) {
		return StreamErrorTransient
	}
	return StreamErrorPermanent
}
