<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * An email attachment. Content may be raw bytes (encoded for you) or
 * already base64-encoded; set $base64 to true for pre-encoded content.
 */
final class Attachment
{
    public function __construct(
        public readonly string $filename,
        public readonly string $content,
        public readonly ?string $contentType = null,
        public readonly bool $base64 = false,
    ) {
    }
}
