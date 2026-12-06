package trakt

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/go-resty/resty/v2"
)

// APIError is returned when the Trakt API responds with a non-2xx status code.
type APIError struct {
	StatusCode int
	Status     string
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("trakt: HTTP %d: %s", e.StatusCode, e.Message)
	}

	return "trakt: HTTP " + e.Status
}

// checkResponse converts a non-2xx resty.Response into an *APIError.
//
// Trakt documents no general JSON error shape: most errors carry an empty or plain-text body. The
// OAuth endpoints are the exception and answer {"error": "...", "error_description": "..."}, which
// is used for the message when present.
func checkResponse(resp *resty.Response) error {
	if resp.IsSuccess() {
		return nil
	}

	apiErr := &APIError{
		StatusCode: resp.StatusCode(),
		Status:     resp.Status(),
	}

	var body struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}

	raw := strings.TrimSpace(string(resp.Body()))

	switch {
	case json.Unmarshal(resp.Body(), &body) == nil && body.Error != "":
		apiErr.Message = body.Error
		if body.ErrorDescription != "" {
			apiErr.Message += ": " + body.ErrorDescription
		}
	case raw != "" && !looksLikeJSON(raw) && !strings.HasPrefix(raw, "<"):
		apiErr.Message = raw
	}

	return apiErr
}

func looksLikeJSON(s string) bool {
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}
