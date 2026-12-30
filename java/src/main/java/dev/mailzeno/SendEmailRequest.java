package dev.mailzeno;

import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Request for {@code POST /v1/emails}. Raw mode ({@code html}/{@code text})
 * and template mode ({@code templateId}/{@code templateKey}) are mutually
 * exclusive.
 */
public final class SendEmailRequest {

    /** An email attachment. Content is base64-encoded on the wire. */
    public record Attachment(String filename, String contentBase64, String contentType) {
        public Attachment {
            if (filename == null || filename.isBlank()) {
                throw new IllegalArgumentException("attachment filename is required");
            }
            if (contentBase64 == null) {
                throw new IllegalArgumentException("attachment content is required");
            }
        }

        /** Create an attachment from raw bytes (encoded automatically). */
        public static Attachment ofBytes(String filename, byte[] content, String contentType) {
            return new Attachment(filename, Base64.getEncoder().encodeToString(content), contentType);
        }

        public static Attachment ofBytes(String filename, byte[] content) {
            return ofBytes(filename, content, null);
        }
    }

    /** Per-switch open/click tracking controls. */
    public record TrackingOptions(boolean opens, boolean clicks) {}

    private final String from;
    private final List<String> to;
    private final String subject;
    private final String html;
    private final String text;
    private final String templateId;
    private final String templateKey;
    private final Map<String, Object> variables;
    private final List<Attachment> attachments;
    private final Object tracking; // Boolean.FALSE or TrackingOptions
    private final String smtpId;
    private final String idempotencyKey;

    private SendEmailRequest(Builder b) {
        this.from = b.from;
        this.to = b.to;
        this.subject = b.subject;
        this.html = b.html;
        this.text = b.text;
        this.templateId = b.templateId;
        this.templateKey = b.templateKey;
        this.variables = b.variables;
        this.attachments = b.attachments;
        this.tracking = b.tracking;
        this.smtpId = b.smtpId;
        this.idempotencyKey = b.idempotencyKey;
    }

    public String idempotencyKey() { return idempotencyKey; }

    Map<String, Object> toPayload() {
        Map<String, Object> payload = new LinkedHashMap<>();
        payload.put("from", from);
        payload.put("to", to.size() == 1 ? to.get(0) : to);
        payload.put("subject", subject);
        if (html != null) payload.put("html", html);
        if (text != null) payload.put("text", text);
        if (templateId != null) payload.put("templateId", templateId);
        if (templateKey != null) payload.put("templateKey", templateKey);
        if (variables != null && !variables.isEmpty()) payload.put("variables", variables);
        if (!attachments.isEmpty()) {
            List<Map<String, Object>> list = new ArrayList<>();
            for (Attachment a : attachments) {
                Map<String, Object> item = new LinkedHashMap<>();
                item.put("filename", a.filename());
                item.put("content", a.contentBase64());
                if (a.contentType() != null) item.put("contentType", a.contentType());
                list.add(item);
            }
            payload.put("attachments", list);
        }
        if (tracking instanceof Boolean) {
            payload.put("tracking", tracking);
        } else if (tracking instanceof TrackingOptions t) {
            payload.put("tracking", Map.of("opens", t.opens(), "clicks", t.clicks()));
        }
        if (smtpId != null) payload.put("smtpId", smtpId);
        return payload;
    }

    public static Builder builder() { return new Builder(); }

    public static final class Builder {
        private String from;
        private List<String> to = List.of();
        private String subject;
        private String html;
        private String text;
        private String templateId;
        private String templateKey;
        private Map<String, Object> variables;
        private List<Attachment> attachments = List.of();
        private Object tracking;
        private String smtpId;
        private String idempotencyKey;

        public Builder from(String from) { this.from = from; return this; }
        public Builder to(String... to) { this.to = List.of(to); return this; }
        public Builder to(List<String> to) { this.to = List.copyOf(to); return this; }
        public Builder subject(String subject) { this.subject = subject; return this; }
        public Builder html(String html) { this.html = html; return this; }
        public Builder text(String text) { this.text = text; return this; }
        public Builder templateId(String templateId) { this.templateId = templateId; return this; }
        public Builder templateKey(String templateKey) { this.templateKey = templateKey; return this; }
        public Builder variables(Map<String, Object> variables) { this.variables = variables; return this; }
        public Builder attachments(List<Attachment> attachments) { this.attachments = List.copyOf(attachments); return this; }
        public Builder attachment(Attachment attachment) {
            List<Attachment> next = new ArrayList<>(this.attachments);
            next.add(attachment);
            this.attachments = List.copyOf(next);
            return this;
        }
        /** Disable open/click tracking for this email. */
        public Builder disableTracking() { this.tracking = Boolean.FALSE; return this; }
        public Builder tracking(TrackingOptions tracking) { this.tracking = tracking; return this; }
        public Builder smtpId(String smtpId) { this.smtpId = smtpId; return this; }
        public Builder idempotencyKey(String idempotencyKey) { this.idempotencyKey = idempotencyKey; return this; }

        public SendEmailRequest build() {
            if (from == null || from.isBlank()) throw new IllegalArgumentException("from is required");
            if (to.isEmpty()) throw new IllegalArgumentException("to is required");
            if (subject == null || subject.isBlank()) throw new IllegalArgumentException("subject is required");
            boolean raw = html != null || text != null;
            boolean template = templateId != null || templateKey != null;
            if (raw && template) {
                throw new IllegalArgumentException("html/text and templateId/templateKey are mutually exclusive");
            }
            if (!raw && !template) {
                throw new IllegalArgumentException("one of html, text, templateId or templateKey is required");
            }
            if (attachments.size() > 5) {
                throw new IllegalArgumentException("at most 5 attachments are allowed");
            }
            long totalBytes = 0;
            for (Attachment a : attachments) {
                byte[] decoded;
                try {
                    decoded = Base64.getDecoder().decode(a.contentBase64());
                } catch (IllegalArgumentException e) {
                    throw new IllegalArgumentException("attachment " + a.filename() + " content is not valid base64");
                }
                totalBytes += decoded.length;
                if (totalBytes > 3L * 1024 * 1024) {
                    throw new IllegalArgumentException("attachments exceed the 3 MB total limit");
                }
            }
            return new SendEmailRequest(this);
        }
    }
}
