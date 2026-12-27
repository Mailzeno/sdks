<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Request for Emails::send(). Raw mode (html/text) and template mode
 * (templateId/templateKey) are mutually exclusive.
 */
final class SendEmailRequest
{
    /**
     * @param string|string[]          $to
     * @param array<string, mixed>|null $variables
     * @param Attachment[]|null         $attachments
     * @param bool|TrackingOptions|null $tracking false disables tracking
     */
    public function __construct(
        public readonly string $from,
        public readonly string|array $to,
        public readonly string $subject,
        public readonly ?string $html = null,
        public readonly ?string $text = null,
        public readonly ?string $templateId = null,
        public readonly ?string $templateKey = null,
        public readonly ?array $variables = null,
        public readonly ?array $attachments = null,
        public readonly bool|TrackingOptions|null $tracking = null,
        public readonly ?string $smtpId = null,
        public readonly ?string $idempotencyKey = null,
    ) {
    }
}
