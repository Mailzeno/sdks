<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Result of a successful send call. The full API response is preserved
 * in $raw.
 */
final class SendResult
{
    /**
     * @param string[]             $accepted
     * @param string[]             $rejected
     * @param array<string, mixed> $raw
     */
    public function __construct(
        public readonly bool $success = true,
        public readonly ?string $messageId = null,
        public readonly array $accepted = [],
        public readonly array $rejected = [],
        public readonly ?string $response = null,
        public readonly ?string $error = null,
        public readonly array $raw = [],
    ) {
    }

    /** @param array<string, mixed> $data */
    public static function fromArray(array $data): self
    {
        return new self(
            success: (bool) ($data['success'] ?? true),
            messageId: isset($data['messageId']) ? (string) $data['messageId'] : null,
            accepted: array_values(array_map('strval', (array) ($data['accepted'] ?? []))),
            rejected: array_values(array_map('strval', (array) ($data['rejected'] ?? []))),
            response: isset($data['response']) ? (string) $data['response'] : null,
            error: isset($data['error']) ? (string) $data['error'] : null,
            raw: $data,
        );
    }
}
