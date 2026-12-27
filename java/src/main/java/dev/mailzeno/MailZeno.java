package dev.mailzeno;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.concurrent.ThreadLocalRandom;

/**
 * Official Java client for the MailZeno email API.
 *
 * <pre>{@code
 * MailZeno client = MailZeno.builder().apiKey(System.getenv("MAILZENO_API_KEY")).build();
 * SendEmailResult result = client.emails().send(SendEmailRequest.builder()
 *         .from("Acme <hello@acme.com>")
 *         .to("user@example.com")
 *         .subject("Welcome to Acme")
 *         .html("<p>Thanks for signing up.</p>")
 *         .build());
 * }</pre>
 */
public final class MailZeno {

    public static final String DEFAULT_BASE_URL = "https://api.mailzeno.dev";
    static final String VERSION = "0.1.0";

    private final String apiKey;
    private final String baseUrl;
    private final Duration timeout;
    private final int maxRetries;
    private final Duration retryDelay;
    /** Injectable HTTP transport, mainly for testing. */
    public interface Transport {
        Response send(Request request) throws IOException, InterruptedException;

        record Request(String url, java.util.Map<String, String> headers, String body,
                       Duration timeout) {}

        record Response(int statusCode, java.util.Map<String, String> headers, String body) {
            public String header(String name) {
                for (var e : headers.entrySet()) {
                    if (e.getKey().equalsIgnoreCase(name)) return e.getValue();
                }
                return null;
            }
        }
    }

    private final Transport transport;
    private final ObjectMapper mapper = new ObjectMapper();
    private final Emails emails = new Emails();

    private MailZeno(Builder b) {
        if (b.apiKey == null || b.apiKey.isBlank()) {
            throw new IllegalArgumentException("apiKey is required");
        }
        this.apiKey = b.apiKey;
        this.baseUrl = b.baseUrl.replaceAll("/+$", "");
        this.timeout = b.timeout;
        this.maxRetries = b.maxRetries;
        this.retryDelay = b.retryDelay;
        this.transport = b.transport != null ? b.transport : defaultTransport(b.timeout);
    }

    public Emails emails() { return emails; }

    public final class Emails {
        private Emails() {}

        /** Send one email. Retries on 5xx, 429 and network errors. */
        public SendEmailResult send(SendEmailRequest request) {
            String body;
            try {
                body = mapper.writeValueAsString(request.toPayload());
            } catch (IOException e) {
                throw new MailZenoException("failed to encode request", e);
            }

            IOException lastNetworkError = null;
            for (int attempt = 0; attempt <= maxRetries; attempt++) {
                java.util.Map<String, String> headers = new java.util.LinkedHashMap<>();
                headers.put("Authorization", "Bearer " + apiKey);
                headers.put("Content-Type", "application/json");
                headers.put("User-Agent", "mailzeno-java/" + VERSION);
                if (request.idempotencyKey() != null) {
                    headers.put("Idempotency-Key", request.idempotencyKey());
                }

                Transport.Response response;
                try {
                    response = transport.send(new Transport.Request(
                            baseUrl + "/v1/emails", headers, body, timeout));
                } catch (IOException e) {
                    lastNetworkError = e;
                    if (attempt < maxRetries) {
                        sleep(backoff(attempt, null));
                        continue;
                    }
                    throw new MailZenoException("network error: " + e.getMessage(), e);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                    throw new MailZenoException("request interrupted", e);
                }

                int status = response.statusCode();
                if (status >= 200 && status < 300) {
                    try {
                        return SendEmailResult.fromJson(mapper.readTree(response.body()));
                    } catch (IOException e) {
                        throw new MailZenoException("failed to decode response", e);
                    }
                }

                boolean retryable = status >= 500 || status == 429;
                if (retryable && attempt < maxRetries) {
                    sleep(backoff(attempt, response.header("Retry-After")));
                    continue;
                }
                throw toException(response);
            }
            throw new MailZenoException("network error", lastNetworkError);
        }

        private MailZenoException toException(Transport.Response response) {
            String message = "request failed with status " + response.statusCode();
            String code = null;
            try {
                JsonNode node = mapper.readTree(response.body());
                if (node.hasNonNull("error")) message = node.get("error").asText();
                if (node.hasNonNull("code")) code = node.get("code").asText();
            } catch (IOException ignored) {
                // keep the generic message
            }
            String requestId = response.header("x-request-id");
            return new MailZenoException(message, response.statusCode(), code, requestId);
        }

        private Duration backoff(int attempt, String retryAfter) {
            if (retryAfter != null && !retryAfter.isBlank()) {
                try {
                    long seconds = Long.parseLong(retryAfter.trim());
                    return Duration.ofSeconds(Math.min(Math.max(seconds, 0), 30));
                } catch (NumberFormatException ignored) {
                    try {
                        ZonedDateTime when = ZonedDateTime.parse(retryAfter.trim(), DateTimeFormatter.RFC_1123_DATE_TIME);
                        long millis = Duration.between(ZonedDateTime.now(when.getZone()), when).toMillis();
                        return Duration.ofMillis(Math.min(Math.max(millis, 0), 30_000));
                    } catch (RuntimeException ignoredDate) {
                        // fall through to exponential backoff
                    }
                }
            }
            long base = retryDelay.toMillis() * (1L << attempt);
            long jitter = ThreadLocalRandom.current().nextLong(0, 100);
            return Duration.ofMillis(base + jitter);
        }

        private void sleep(Duration duration) {
            try {
                Thread.sleep(duration.toMillis());
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                throw new MailZenoException("request interrupted", e);
            }
        }
    }

    private static Transport defaultTransport(Duration connectTimeout) {
        HttpClient client = HttpClient.newBuilder().connectTimeout(connectTimeout).build();
        return request -> {
            HttpRequest.Builder builder = HttpRequest.newBuilder()
                    .uri(URI.create(request.url()))
                    .timeout(request.timeout())
                    .POST(HttpRequest.BodyPublishers.ofString(request.body()));
            request.headers().forEach(builder::header);
            HttpResponse<String> response = client.send(builder.build(),
                    HttpResponse.BodyHandlers.ofString());
            java.util.Map<String, String> headers = new java.util.LinkedHashMap<>();
            response.headers().map().forEach((k, v) -> headers.put(k, String.join(",", v)));
            return new Transport.Response(response.statusCode(), headers, response.body());
        };
    }

    public static Builder builder() { return new Builder(); }

    public static final class Builder {
        private String apiKey;
        private String baseUrl = DEFAULT_BASE_URL;
        private Duration timeout = Duration.ofSeconds(10);
        private int maxRetries = 2;
        private Duration retryDelay = Duration.ofMillis(500);
        private Transport transport;

        public Builder apiKey(String apiKey) { this.apiKey = apiKey; return this; }
        public Builder baseUrl(String baseUrl) { this.baseUrl = baseUrl; return this; }
        public Builder timeout(Duration timeout) { this.timeout = timeout; return this; }
        public Builder maxRetries(int maxRetries) { this.maxRetries = maxRetries; return this; }
        public Builder retryDelay(Duration retryDelay) { this.retryDelay = retryDelay; return this; }
        /** Inject a custom transport (mainly for testing). */
        public Builder transport(Transport transport) { this.transport = transport; return this; }

        public MailZeno build() { return new MailZeno(this); }
    }
}
