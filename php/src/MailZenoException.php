<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Typed error returned by, or while calling, the MailZeno API.
 */
final class MailZenoException extends \RuntimeException
{
    public function __construct(
        string $message,
        public readonly ?int $status = null,
        public readonly ?string $errorCode = null,
        public readonly ?string $requestId = null,
        ?\Throwable $previous = null,
    ) {
        parent::__construct($message, $status ?? 0, $previous);
    }
}
