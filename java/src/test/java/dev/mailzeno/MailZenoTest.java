package dev.mailzeno;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;

import static org.junit.jupiter.api.Assertions.*;

class MailZenoTest {

    private final ObjectMapper mapper = new ObjectMapper();
    private final List<JsonNode> bodies = new ArrayList<>();
    private final List<Map<String, String>> headers = new ArrayList<>();
    private final AtomicInteger calls = new AtomicInteger();
    private int[] statuses = {200};
    private String retryAfter;
    private boolean failNetworkOnce;

    private MailZeno client() {
        MailZeno.Transport transport = request -> {
            int call = calls.getAndIncrement();
            bodies.add(mapper.readTree(request.body()));
            headers.add(request.headers());
            if (failNetworkOnce && call == 0) throw new IOException("connection reset");
            int status = statuses[Math.min(call, statuses.length - 1)];
            Map<String, String> responseHeaders = retryAfter == null
                    ? Map.of("x-request-id", "req_123")
                    : Map.of("x-request-id", "req_123", "Retry-After", retryAfter);
            String body = status < 300
                    ? "{\"success\":true,\"messageId\":\"msg_1\",\"accepted\":[\"user@example.com\"],\"rejected\":[]}"
                    : "{\"error\":\"Invalid API key\",\"code\":\"unauthorized\"}";
            return new MailZeno.Transport.Response(status, responseHeaders, body);
        };
        return MailZeno.builder().apiKey("mz_test").transport(transport)
                .retryDelay(Duration.ofMillis(10)).build();
    }

    private SendEmailRequest.Builder raw() {
        return SendEmailRequest.builder()
                .from("Acme <hello@acme.com>").to("user@example.com")
                .subject("Welcome").html("<p>Hi</p>");
    }

    @Test
    void rawSendHeadersAndPayload() {
        SendEmailResult result = client().emails().send(raw().idempotencyKey("key-1").build());
        assertTrue(result.success());
        assertEquals("msg_1", result.messageId());
        assertEquals("Bearer mz_test", headers.get(0).get("Authorization"));
        assertEquals("key-1", headers.get(0).get("Idempotency-Key"));
        assertTrue(headers.get(0).get("User-Agent").startsWith("mailzeno-java/"));
        assertEquals("user@example.com", bodies.get(0).get("to").asText());
        assertEquals("<p>Hi</p>", bodies.get(0).get("html").asText());
    }

    @Test
    void templateAttachmentsAndTrackingOff() {
        client().emails().send(SendEmailRequest.builder()
                .from("a@acme.com").to("user@example.com").subject("Hi")
                .templateKey("welcome").variables(Map.of("name", "Harsh"))
                .attachment(SendEmailRequest.Attachment.ofBytes("a.txt", "hello".getBytes(StandardCharsets.UTF_8), "text/plain"))
                .disableTracking()
                .build());
        JsonNode body = bodies.get(0);
        assertEquals("welcome", body.get("templateKey").asText());
        assertEquals("Harsh", body.get("variables").get("name").asText());
        assertEquals("aGVsbG8=", body.get("attachments").get(0).get("content").asText());
        assertFalse(body.get("tracking").asBoolean());
    }

    @Test
    void trackingOptionsObject() {
        client().emails().send(raw().tracking(new SendEmailRequest.TrackingOptions(true, false)).build());
        assertTrue(bodies.get(0).get("tracking").get("opens").asBoolean());
        assertFalse(bodies.get(0).get("tracking").get("clicks").asBoolean());
    }

    @Test
    void validationRejectsMutualExclusion() {
        assertThrows(IllegalArgumentException.class, () -> raw().templateId("t1").build());
        assertEquals(0, calls.get());
    }

    @Test
    void attachmentsOverTotalLimitRejected() {
        byte[] twoMb = new byte[2 * 1024 * 1024];
        IllegalArgumentException e = assertThrows(IllegalArgumentException.class, () -> raw()
                .attachment(SendEmailRequest.Attachment.ofBytes("a.bin", twoMb))
                .attachment(SendEmailRequest.Attachment.ofBytes("b.bin", twoMb))
                .build());
        assertTrue(e.getMessage().contains("3 MB total limit"));
        assertEquals(0, calls.get());
    }

    @Test
    void attachmentsWithinTotalLimitAccepted() {
        byte[] oneMb = new byte[1024 * 1024];
        client().emails().send(raw()
                .attachment(SendEmailRequest.Attachment.ofBytes("a.bin", oneMb))
                .attachment(SendEmailRequest.Attachment.ofBytes("b.bin", oneMb))
                .build());
        assertEquals(2, bodies.get(0).get("attachments").size());
    }

    @Test
    void clientErrorTypedNoRetry() {
        statuses = new int[]{401};
        MailZenoException e = assertThrows(MailZenoException.class,
                () -> client().emails().send(raw().build()));
        assertEquals(401, e.statusCode());
        assertEquals("unauthorized", e.code());
        assertEquals("req_123", e.requestId());
        assertEquals(1, calls.get());
    }

    @Test
    void serverErrorRetries() {
        statuses = new int[]{500, 200};
        assertTrue(client().emails().send(raw().build()).success());
        assertEquals(2, calls.get());
    }

    @Test
    void networkErrorRetries() {
        failNetworkOnce = true;
        assertTrue(client().emails().send(raw().build()).success());
        assertEquals(2, calls.get());
    }

    @Test
    void rateLimitRespectsRetryAfter() {
        statuses = new int[]{429, 200};
        retryAfter = "1";
        long start = System.nanoTime();
        assertTrue(client().emails().send(raw().build()).success());
        assertTrue(Duration.ofNanos(System.nanoTime() - start).toMillis() >= 900);
        assertEquals(2, calls.get());
    }

    @Test
    void retriesExhaustedThrows() {
        statuses = new int[]{500, 500, 500};
        MailZenoException e = assertThrows(MailZenoException.class,
                () -> client().emails().send(raw().build()));
        assertEquals(500, e.statusCode());
        assertEquals(3, calls.get());
    }

    @Test
    void emptyApiKeyRejected() {
        assertThrows(IllegalArgumentException.class, () -> MailZeno.builder().apiKey("").build());
    }

    @Test
    void defaultBaseUrlIsApiHost() {
        assertEquals("https://api.mailzeno.dev", MailZeno.DEFAULT_BASE_URL);
    }
}
