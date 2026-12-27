# MailZeno Java SDK

Official Java SDK for the [MailZeno](https://mailzeno.dev) email API.
Requires Java 17+.

## Install

Maven:

```xml
<dependency>
  <groupId>dev.mailzeno</groupId>
  <artifactId>mailzeno-java</artifactId>
  <version>0.1.0</version>
</dependency>
```

Gradle:

```groovy
implementation 'dev.mailzeno:mailzeno-java:0.1.0'
```

## Quick start

```java
import dev.mailzeno.MailZeno;
import dev.mailzeno.SendEmailRequest;
import dev.mailzeno.SendEmailResult;

MailZeno client = MailZeno.builder()
        .apiKey(System.getenv("MAILZENO_API_KEY"))
        .build();

SendEmailResult result = client.emails().send(SendEmailRequest.builder()
        .from("Acme <hello@acme.com>")
        .to("user@example.com")
        .subject("Welcome to Acme")
        .html("<p>Thanks for signing up.</p>")
        .build());

System.out.println(result.messageId());
```

## Templates, attachments and tracking

```java
import dev.mailzeno.SendEmailRequest.Attachment;
import dev.mailzeno.SendEmailRequest.TrackingOptions;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;

client.emails().send(SendEmailRequest.builder()
        .from("Acme <hello@acme.com>")
        .to("user@example.com")
        .subject("Your invoice")
        .templateKey("invoice")
        .variables(Map.of("name", "Harsh"))
        .attachment(Attachment.ofBytes("invoice.pdf",
                Files.readAllBytes(Path.of("invoice.pdf")), "application/pdf"))
        .tracking(new TrackingOptions(true, false)) // or .disableTracking()
        .idempotencyKey("invoice-42")
        .build());
```

Raw mode (`html`/`text`) and template mode (`templateId`/`templateKey`) are
mutually exclusive. Attachments are limited to 5 files of 3 MB each (decoded).

## Configuration

```java
MailZeno client = MailZeno.builder()
        .apiKey(System.getenv("MAILZENO_API_KEY"))
        .baseUrl("https://api.mailzeno.dev") // default
        .timeout(Duration.ofSeconds(10))      // per request
        .maxRetries(2)                        // 5xx, 429 and network errors
        .build();
```

Retries respect the `Retry-After` header on `429` responses. Other `4xx`
responses are never retried.

## Errors

Non-2xx responses raise `MailZenoException` with `statusCode()`, `code()`
and `requestId()` accessors.

## License

MIT — see [LICENSE](../LICENSE).
