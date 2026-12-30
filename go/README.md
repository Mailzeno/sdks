# MailZeno Go SDK

Official Go SDK for the [MailZeno](https://mailzeno.dev) email API. Send
transactional email with raw HTML/text or reusable templates, attachments,
open/click tracking controls and idempotency support. Standard library only,
with `context.Context` support throughout.

## Install

```bash
go get github.com/Mailzeno/sdks/go
```

Requires Go 1.21 or later.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Mailzeno/sdks/go"
)

func main() {
	client, err := mailzeno.NewClient(os.Getenv("MAILZENO_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	result, err := client.Emails.Send(context.Background(), mailzeno.SendEmailRequest{
		From:    "Acme <hello@acme.com>",
		To:      []string{"user@example.com"},
		Subject: "Welcome to Acme",
		HTML:    "<p>Thanks for signing up.</p>",
		Text:    "Thanks for signing up.",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.MessageID)
}
```

## Template mode

```go
result, err := client.Emails.Send(ctx, mailzeno.SendEmailRequest{
	From:        "Acme <hello@acme.com>",
	To:          []string{"user@example.com"},
	Subject:     "Your receipt",
	TemplateKey: "receipt", // or TemplateID
	Variables:   map[string]any{"name": "Sam", "total": "$42.00"},
})
```

Raw mode (`HTML` / `Text`) and template mode are mutually exclusive.

## Attachments

Pass raw bytes and the SDK base64-encodes them, or supply
`ContentBase64` directly. At most 5 attachments, 3 MB total (decoded).

```go
Attachments: []mailzeno.Attachment{
	{Filename: "receipt.pdf", Content: pdfBytes, ContentType: "application/pdf"},
},
```

## Tracking

Tracking is on by default for HTML email. Disable it per message, or
control opens and clicks separately:

```go
Tracking: mailzeno.DisableTracking(),
// or
Tracking: &mailzeno.TrackingOptions{
	Opens:  mailzeno.Bool(false),
	Clicks: mailzeno.Bool(true),
},
```

## Idempotency

Set `IdempotencyKey` to a unique value per logical send so retries never
send a duplicate email:

```go
IdempotencyKey: "order-1234-receipt",
```

## Configuration

```go
client, err := mailzeno.NewClient(apiKey,
	mailzeno.WithBaseURL("https://api.mailzeno.dev"), // default
	mailzeno.WithTimeout(10*time.Second),          // default, per request
	mailzeno.WithMaxRetries(2),                    // default
	mailzeno.WithHTTPClient(myHTTPClient),         // optional
)
```

Requests retry only on `5xx`, `429` (respecting `Retry-After`) and network
errors, with growing backoff and jitter. Other `4xx` responses fail
immediately.

## Errors

API failures return a typed `*mailzeno.APIError` with the message, HTTP
status, machine-readable code and request ID:

```go
var apiErr *mailzeno.APIError
if errors.As(err, &apiErr) {
	fmt.Println(apiErr.StatusCode, apiErr.Code, apiErr.RequestID, apiErr.Message)
}
```

## Documentation

Full API documentation lives at [docs.mailzeno.dev](https://docs.mailzeno.dev).
The shared contract every MailZeno SDK implements is in
[`../spec/`](../spec/).

## License

MIT — see [../LICENSE](../LICENSE).
