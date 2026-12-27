# MailZeno SDK Specification

Shared contract implemented by every SDK in this repository. Language SDKs
expose idiomatic names (for example Python `snake_case`) but send exactly the
wire format described here.

## Base URL and authentication

- Canonical base URL: `https://mailzeno.dev`
- Authentication: `Authorization: Bearer <API key>` on every request
- Content type: `application/json`
- SDKs identify themselves with a `User-Agent` header, e.g.
  `mailzeno-python/0.1.0`

## Send an email

`POST /api/v1/emails`

### Request fields

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `from` | string | yes | Sender, optionally with display name: `Acme <hello@acme.com>` |
| `to` | string \| string[] | yes | One recipient or a list of recipients |
| `subject` | string | yes | |
| `html` | string | raw mode | HTML body |
| `text` | string | raw mode | Plain-text body; at least one of `html` / `text` in raw mode |
| `templateId` | string | template mode | ID of a saved template |
| `templateKey` | string | template mode | Key of a saved template (alternative to `templateId`) |
| `variables` | object | no | Template variables (template mode) |
| `attachments` | array | no | Max 5 attachments, max 3 MB each (decoded) |
| `tracking` | `false` \| object | no | `false` disables tracking; or `{ "opens": bool, "clicks": bool }` |
| `smtpId` | string | no | Send through a specific SMTP configuration |

Raw mode (`html` / `text`) and template mode (`templateId` / `templateKey`)
are mutually exclusive.

Each attachment is an object:

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `filename` | string | yes | |
| `content` | string | yes | Base64-encoded file content |
| `contentType` | string | no | MIME type, e.g. `application/pdf` |

### Idempotency

Send an `Idempotency-Key` header with a unique value per logical send to make
retries safe: repeating a request with the same key does not send a duplicate
email.

### Response

```json
{
  "success": true,
  "messageId": "msg_01J...",
  "accepted": ["user@example.com"],
  "rejected": [],
  "response": "250 OK"
}
```

`messageId`, `accepted`, `rejected` and `response` may be absent depending on
the sending configuration. SDKs preserve the full response body for callers.

### Errors

Non-2xx responses use a consistent shape:

```json
{
  "error": "Invalid API key",
  "code": "unauthorized"
}
```

`code` may be absent. Responses may also carry an `x-request-id` header.
SDKs raise a typed error exposing the message, HTTP status, `code` and
request ID.

## Client behaviour

Defaults every SDK shares:

- Timeout: 10 seconds per request
- Retries: 2 (so up to 3 attempts)
- Retry only on `5xx`, `429` and network errors; never retry other `4xx`
- On `429`, respect the `Retry-After` header when present
- Backoff between attempts grows with each retry, with jitter

## Fixtures

Example payloads live in [`fixtures/`](fixtures/) and are used by SDK test
suites:

- `send-raw-request.json`
- `send-template-request.json`
- `send-response.json`
- `error-response.json`
