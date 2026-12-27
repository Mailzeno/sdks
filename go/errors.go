package mailzeno

import "fmt"

// APIError is a typed error returned by, or while calling, the MailZeno API.
type APIError struct {
	// Message is the human-readable error message.
	Message string
	// StatusCode is the HTTP status code, when the API responded.
	StatusCode int
	// Code is the machine-readable error code from the API, when present.
	Code string
	// RequestID is the value of the x-request-id response header, when present.
	RequestID string
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.StatusCode != 0 && e.Code != "" {
		return fmt.Sprintf("mailzeno: %s (status %d, code %s)", e.Message, e.StatusCode, e.Code)
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("mailzeno: %s (status %d)", e.Message, e.StatusCode)
	}
	return "mailzeno: " + e.Message
}
