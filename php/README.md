# MailZeno PHP SDK

Official PHP SDK for the [MailZeno](https://mailzeno.dev) email API.
Requires PHP 8.1+ with ext-curl.

## Install

```bash
composer require mailzeno/mailzeno
```

## Quick start

```php
<?php

use MailZeno\MailZeno;
use MailZeno\SendEmailRequest;

$client = new MailZeno(getenv('MAILZENO_API_KEY'));

$result = $client->emails->send(new SendEmailRequest(
    from: 'Acme <hello@acme.com>',
    to: 'user@example.com',
    subject: 'Welcome to Acme',
    html: '<p>Thanks for signing up.</p>',
));

echo $result->messageId;
```

## Template mode

```php
$result = $client->emails->send(new SendEmailRequest(
    from: 'Acme <hello@acme.com>',
    to: ['user@example.com'],
    subject: 'Your receipt',
    templateKey: 'receipt',
    variables: ['name' => 'Sam', 'total' => '$42.00'],
));
```

Use `templateId` instead of `templateKey` to reference a template by ID.

## Attachments

Raw content is base64-encoded for you; pass `base64: true` for
pre-encoded content. Max 5 attachments, 3 MB total (decoded).

```php
use MailZeno\Attachment;

attachments: [
    new Attachment('receipt.pdf', file_get_contents('receipt.pdf'), 'application/pdf'),
]
```

## Tracking

Open/click tracking is on by default for HTML email. Disable it per
message, or control each switch:

```php
use MailZeno\TrackingOptions;

tracking: false,                                        // both off
tracking: new TrackingOptions(opens: true, clicks: false),
```

## Idempotency

Pass a unique key per logical send to make retries safe:

```php
idempotencyKey: 'order-123-receipt',
```

## Configuration

```php
$client = new MailZeno(
    apiKey: getenv('MAILZENO_API_KEY'),
    baseUrl: 'https://api.mailzeno.dev',   // default
    timeoutSeconds: 10.0,              // per request
    maxRetries: 2,                     // 5xx / 429 / network only
);
```

On `429` the SDK respects the `Retry-After` header. Other `4xx`
responses are never retried.

## Errors

API and network failures throw `MailZeno\MailZenoException` with the
message, HTTP `status`, machine-readable `errorCode` and `requestId`
when available. Invalid requests throw `InvalidArgumentException`
before any network call.

## Documentation

Full API documentation lives at [docs.mailzeno.dev](https://docs.mailzeno.dev).
The shared contract for every SDK is in [`../spec/`](../spec/).

## License

MIT — see [LICENSE](../LICENSE).
