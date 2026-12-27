package dev.mailzeno;

import com.fasterxml.jackson.databind.JsonNode;

import java.util.List;

/** Result of a successful send. The full response body is preserved. */
public record SendEmailResult(
        boolean success,
        String messageId,
        List<String> accepted,
        List<String> rejected,
        String response,
        JsonNode raw) {

    static SendEmailResult fromJson(JsonNode node) {
        return new SendEmailResult(
                node.path("success").asBoolean(false),
                node.hasNonNull("messageId") ? node.get("messageId").asText() : null,
                toStringList(node.get("accepted")),
                toStringList(node.get("rejected")),
                node.hasNonNull("response") ? node.get("response").asText() : null,
                node);
    }

    private static List<String> toStringList(JsonNode node) {
        if (node == null || !node.isArray()) return List.of();
        java.util.List<String> out = new java.util.ArrayList<>();
        node.forEach(item -> out.add(item.asText()));
        return List.copyOf(out);
    }
}
