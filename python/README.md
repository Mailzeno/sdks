# MailZeno Python SDK

Official Python SDK for the [MailZeno](https://mailzeno.dev) email API.

## Install

```bash
pip install mailzeno
```

Requires Python 3.9+.

## Quick start

```python
from mailzeno import MailZeno

client = MailZeno(api_key="mz_live_...")

result = client.emails.send(
    from_="Acme <hello@acme.com>",
    to="user@example.com",
    subject="Welcome to Acme",
    html="<p>Thanks for signing up.</p>",
    text="Thanks for signing up.",
)

print(result.success, result.message_id)
```

## Templates

```python
result = client.emails.send(
    from_="Acme <hello@acme.com>",
    to=["user@example.com"],
    subject="Your receipt",
    template_key="receipt",          # or template_id="..."
    variables={"name": "Sam", "total": "$42.00"},
)
```

## Attachments

Up to 5 attachments, 3 MB total (decoded). `content` is base64, or raw `bytes` and the
SDK encodes it:

```python
client.emails.send(
    from_="Acme <hello@acme.com>",
    to="user@example.com",
    subject="Invoice",
    html="<p>Your invoice is attached.</p>",
    attachments=[
        {"filename": "invoice.pdf", "content": pdf_bytes,
         "content_type": "application/pdf"},
    ],
)
```

## Tracking and idempotency

```python
client.emails.send(
    ...,
    tracking=False,                  # or {"opens": True, "clicks": False}
    idempotency_key="order-1234-confirmation",
)
```

## Async

```python
from mailzeno import AsyncMailZeno

async with AsyncMailZeno(api_key="mz_live_...") as client:
    result = await client.emails.send(
        from_="Acme <hello@acme.com>",
        to="user@example.com",
        subject="Welcome",
        html="<p>Hello</p>",
    )
```

## Configuration

```python
client = MailZeno(
    api_key="mz_live_...",
    base_url="https://api.mailzeno.dev",  # default
    timeout=10.0,                     # seconds, default
    max_retries=2,                    # default; retries 5xx / 429 / network
)
```

Retries respect the `Retry-After` header on `429` responses. Other `4xx`
responses are never retried.

## Errors

API and network failures raise `MailZenoError` with `message`, `status`,
`code` and `request_id` attributes:

```python
from mailzeno import MailZenoError

try:
    client.emails.send(...)
except MailZenoError as error:
    print(error.status, error.code, error.message)
```

Invalid arguments (for example too many attachments, or combining a template
with `html`) raise `ValueError` before any request is made.

## Documentation

Full API documentation: [docs.mailzeno.dev](https://docs.mailzeno.dev)

## License

MIT — see the [repository LICENSE](../LICENSE).
