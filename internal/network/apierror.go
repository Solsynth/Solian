package network

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"solian/locales"
)

// APIError is a request the server answered with a non-2xx status. Code
// and Message hold the server's ApiError payload when the body carried
// one (`{"code": "...", "message": "..."}`); pages can branch on Status
// instead of matching text, and Retryable/Temporary avoid retrying a 4xx.
type APIError struct {
	Status  int
	Code    string
	Message string
	Path    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	status := strings.TrimSpace(strconv.Itoa(e.Status) + " " + http.StatusText(e.Status))
	return locales.ServerAnswered(status)
}

// DecodeError is a 2xx answer whose JSON body did not decode into dst.
// Retrying it would only fail again.
type DecodeError struct {
	Path string
	Err  error
}

func (e *DecodeError) Error() string {
	return locales.ReadFailed(e.Path, e.Err.Error())
}

func (e *DecodeError) Unwrap() error { return e.Err }

// Temporary says whether retrying err may succeed: transport failures,
// 429 and 5xx answers are; other 4xx answers, canceled contexts and
// undecodable bodies are not.
func Temporary(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var decodeErr *DecodeError
	if errors.As(err, &decodeErr) {
		return false
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500
	}
	return true
}

// newAPIError reads the server's ApiError payload from body when there is
// one, and falls back to the HTTP status line when the body is not JSON.
func newAPIError(resp *http.Response, body []byte, path string) *APIError {
	apiErr := &APIError{Status: resp.StatusCode, Path: path}
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil {
		apiErr.Code = payload.Code
		apiErr.Message = payload.Message
	}
	return apiErr
}
