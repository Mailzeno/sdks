package mailzeno

import (
	"encoding/json"
	"fmt"
)

// TrackingOptions controls per-message open and click tracking.
//
// Use DisableTracking to turn both off, or set Opens and/or Clicks to
// explicit values. A nil *TrackingOptions leaves the server default in place.
type TrackingOptions struct {
	Opens    *bool
	Clicks   *bool
	Disabled bool
}

// DisableTracking returns options that disable open and click tracking.
func DisableTracking() *TrackingOptions {
	return &TrackingOptions{Disabled: true}
}

// Bool returns a pointer to b, for use in TrackingOptions.
func Bool(b bool) *bool { return &b }

func (t *TrackingOptions) MarshalJSON() ([]byte, error) {
	if t == nil {
		return []byte("null"), nil
	}
	if t.Disabled {
		if t.Opens != nil || t.Clicks != nil {
			return nil, fmt.Errorf("mailzeno: tracking cannot be both disabled and configured")
		}
		return []byte("false"), nil
	}
	obj := make(map[string]bool, 2)
	if t.Opens != nil {
		obj["opens"] = *t.Opens
	}
	if t.Clicks != nil {
		obj["clicks"] = *t.Clicks
	}
	return json.Marshal(obj)
}

// Attachment is a file attached to an email.
//
// Set Content to the raw file bytes and the SDK base64-encodes them, or set
// ContentBase64 to already-encoded content. Exactly one of the two is
// required.
type Attachment struct {
	Filename      string
	Content       []byte
	ContentBase64 string
	ContentType   string
}

// SendEmailRequest is a request to send one email, in raw mode (HTML and/or
// Text) or template mode (TemplateID or TemplateKey, with Variables).
// The two modes are mutually exclusive.
type SendEmailRequest struct {
	// From is the sender, optionally with a display name:
	// "Acme <hello@acme.com>".
	From string
	// To holds one or more recipients.
	To      []string
	Subject string

	// HTML and Text are the raw-mode bodies. At least one is required in
	// raw mode.
	HTML string
	Text string

	// TemplateID and TemplateKey select a saved template. Pass at most one.
	TemplateID  string
	TemplateKey string
	// Variables are template variables. Template mode only.
	Variables map[string]any

	Attachments []Attachment
	// Tracking controls open/click tracking for this message.
	Tracking *TrackingOptions
	// SMTPID sends through a specific SMTP configuration.
	SMTPID string
	// IdempotencyKey makes retries safe: repeating a request with the same
	// key does not send a duplicate email. Sent as a header, not in the body.
	IdempotencyKey string
}

// SendEmailResponse is the result of a successful send.
type SendEmailResponse struct {
	Success   bool     `json:"success"`
	MessageID string   `json:"messageId,omitempty"`
	Accepted  []string `json:"accepted,omitempty"`
	Rejected  []string `json:"rejected,omitempty"`
	Response  string   `json:"response,omitempty"`
	Error     string   `json:"error,omitempty"`
	// Raw is the full response body, preserved for callers.
	Raw json.RawMessage `json:"-"`
}
