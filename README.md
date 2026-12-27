# MailZeno SDKs

Official SDKs for the [MailZeno](https://mailzeno.dev) email API. Send
transactional email with raw HTML/text or reusable templates, attachments,
open/click tracking controls and idempotency support — from your language of
choice.

## Languages

| Language | Package | Status |
| --- | --- | --- |
| Python | `mailzeno` (PyPI) | Available — see [`python/`](python/) |
| Go | `github.com/Mailzeno/sdks/go` | Available — see [`go/`](go/) |
| PHP | `mailzeno/mailzeno` (Packagist) | Available — see [`php/`](php/) |
| Java | `dev.mailzeno:mailzeno-java` (Maven Central) | Available — see [`java/`](java/) |

A TypeScript client, [`@mailzeno/client`](https://www.npmjs.com/package/@mailzeno/client),
is published separately.

## Python quick start

```bash
pip install mailzeno
```

```python
from mailzeno import MailZeno

client = MailZeno(api_key="mz_live_...")

result = client.emails.send(
    from_="Acme <hello@acme.com>",
    to="user@example.com",
    subject="Welcome to Acme",
    html="<p>Thanks for signing up.</p>",
)

print(result.message_id)
```

Template mode, attachments, tracking opt-out, retries and error handling are
covered in the [Python README](python/README.md).

## Go quick start

```bash
go get github.com/Mailzeno/sdks/go
```

```go
client, err := mailzeno.NewClient(os.Getenv("MAILZENO_API_KEY"))
if err != nil {
	log.Fatal(err)
}

result, err := client.Emails.Send(ctx, mailzeno.SendEmailRequest{
	From:    "Acme <hello@acme.com>",
	To:      []string{"user@example.com"},
	Subject: "Welcome to Acme",
	HTML:    "<p>Thanks for signing up.</p>",
})
```

Template mode, attachments, tracking opt-out, retries and error handling are
covered in the [Go README](go/README.md).

## PHP quick start

```bash
composer require mailzeno/mailzeno
```

```php
$client = new MailZeno\MailZeno(getenv('MAILZENO_API_KEY'));

$result = $client->emails->send(new MailZeno\SendEmailRequest(
    from: 'Acme <hello@acme.com>',
    to: 'user@example.com',
    subject: 'Welcome to Acme',
    html: '<p>Thanks for signing up.</p>',
));
```

Template mode, attachments, tracking opt-out, retries and error handling are
covered in the [PHP README](php/README.md).

## Java quick start

```xml
<dependency>
  <groupId>dev.mailzeno</groupId>
  <artifactId>mailzeno-java</artifactId>
  <version>0.1.0</version>
</dependency>
```

```java
MailZeno client = MailZeno.builder()
        .apiKey(System.getenv("MAILZENO_API_KEY"))
        .build();

SendEmailResult result = client.emails().send(SendEmailRequest.builder()
        .from("Acme <hello@acme.com>")
        .to("user@example.com")
        .subject("Welcome to Acme")
        .html("<p>Thanks for signing up.</p>")
        .build());
```

Template mode, attachments, tracking opt-out, retries and error handling are
covered in the [Java README](java/README.md).

## Shared specification

Every SDK in this repository implements the same API contract, documented in
[`spec/`](spec/) with request/response fixtures, so behaviour stays consistent
across languages:

- Base URL: `https://api.mailzeno.dev`
- Endpoint: `POST /v1/emails`
- Authentication: `Authorization: Bearer <API key>`
- Retries on `5xx`, `429` (respecting `Retry-After`) and network errors

## Documentation

Full API documentation lives at [docs.mailzeno.dev](https://docs.mailzeno.dev).

## License

MIT — see [LICENSE](LICENSE).
