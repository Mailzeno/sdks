<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Official PHP client for the MailZeno email API.
 *
 * ```php
 * $client = new MailZeno(getenv('MAILZENO_API_KEY'));
 * $result = $client->emails->send(new SendEmailRequest(
 *     from: 'Acme <hello@acme.com>',
 *     to: 'user@example.com',
 *     subject: 'Welcome to Acme',
 *     html: '<p>Thanks for signing up.</p>',
 * ));
 * ```
 */
final class MailZeno
{
    public const VERSION = '0.1.1';
    public const DEFAULT_BASE_URL = 'https://api.mailzeno.dev';
    private const MAX_ATTACHMENTS = 5;
    private const MAX_ATTACHMENT_TOTAL_BYTES = 3 * 1024 * 1024;

    public readonly Emails $emails;

    private readonly string $baseUrl;
    private readonly HttpTransport $transport;

    public function __construct(
        private readonly string $apiKey,
        string $baseUrl = self::DEFAULT_BASE_URL,
        private readonly float $timeoutSeconds = 10.0,
        private readonly int $maxRetries = 2,
        private readonly float $retryDelaySeconds = 0.5,
        ?HttpTransport $transport = null,
    ) {
        if ($apiKey === '') {
            throw new MailZenoException('MailZeno API key is required');
        }
        $this->baseUrl = rtrim($baseUrl, '/');
        $this->transport = $transport ?? new CurlTransport();
        $this->emails = new Emails($this);
    }

    /** @internal Called by Emails::send(). */
    public function sendEmail(SendEmailRequest $request): SendResult
    {
        $payload = $this->buildPayload($request);
        $body = json_encode($payload, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
        if ($body === false) {
            throw new \InvalidArgumentException('Request could not be encoded as JSON');
        }

        $headers = [
            'Authorization' => 'Bearer ' . $this->apiKey,
            'Content-Type' => 'application/json',
            'User-Agent' => 'mailzeno-php/' . self::VERSION,
        ];
        if ($request->idempotencyKey !== null && $request->idempotencyKey !== '') {
            $headers['Idempotency-Key'] = $request->idempotencyKey;
        }

        $url = $this->baseUrl . '/v1/emails';
        $attempt = 0;
        while (true) {
            try {
                $response = $this->transport->send('POST', $url, $headers, $body, $this->timeoutSeconds);
            } catch (MailZenoException $e) {
                if ($attempt >= $this->maxRetries) {
                    throw $e;
                }
                $this->sleep($this->retryWait(null, $attempt));
                $attempt++;
                continue;
            }

            if ($this->shouldRetry($response) && $attempt < $this->maxRetries) {
                $this->sleep($this->retryWait($response, $attempt));
                $attempt++;
                continue;
            }

            return $this->parseResponse($response);
        }
    }

    /** @return array<string, mixed> */
    private function buildPayload(SendEmailRequest $r): array
    {
        if ($r->from === '') {
            throw new \InvalidArgumentException('from is required');
        }
        if ($r->to === '' || $r->to === []) {
            throw new \InvalidArgumentException('to is required');
        }
        if ($r->subject === '') {
            throw new \InvalidArgumentException('subject is required');
        }
        if ($r->templateId !== null && $r->templateKey !== null) {
            throw new \InvalidArgumentException('pass only one of templateId and templateKey');
        }
        $templateMode = $r->templateId !== null || $r->templateKey !== null;
        if ($templateMode && ($r->html !== null || $r->text !== null)) {
            throw new \InvalidArgumentException('html/text cannot be combined with a template');
        }
        if (!$templateMode && $r->html === null && $r->text === null) {
            throw new \InvalidArgumentException('one of html, text, templateId or templateKey is required');
        }
        if ($r->variables !== null && !$templateMode) {
            throw new \InvalidArgumentException('variables can only be used with a template');
        }

        $payload = ['from' => $r->from, 'to' => $r->to, 'subject' => $r->subject];
        if ($r->html !== null) {
            $payload['html'] = $r->html;
        }
        if ($r->text !== null) {
            $payload['text'] = $r->text;
        }
        if ($r->templateId !== null) {
            $payload['templateId'] = $r->templateId;
        }
        if ($r->templateKey !== null) {
            $payload['templateKey'] = $r->templateKey;
        }
        if ($r->variables !== null) {
            $payload['variables'] = $r->variables;
        }
        if ($r->smtpId !== null && $r->smtpId !== '') {
            $payload['smtpId'] = $r->smtpId;
        }
        if ($r->attachments !== null && $r->attachments !== []) {
            $payload['attachments'] = $this->buildAttachments($r->attachments);
        }
        if ($r->tracking !== null) {
            $payload['tracking'] = $this->buildTracking($r->tracking);
        }
        return $payload;
    }

    /**
     * @param Attachment[] $attachments
     * @return array<int, array<string, string>>
     */
    private function buildAttachments(array $attachments): array
    {
        if (count($attachments) > self::MAX_ATTACHMENTS) {
            throw new \InvalidArgumentException('at most ' . self::MAX_ATTACHMENTS . ' attachments are allowed');
        }
        $built = [];
        $totalBytes = 0;
        foreach ($attachments as $attachment) {
            if ($attachment->filename === '') {
                throw new \InvalidArgumentException('each attachment needs a filename');
            }
            if ($attachment->base64) {
                $raw = base64_decode($attachment->content, true);
                if ($raw === false) {
                    throw new \InvalidArgumentException(
                        "attachment '{$attachment->filename}' content is not valid base64"
                    );
                }
                $encoded = $attachment->content;
            } else {
                $raw = $attachment->content;
                $encoded = base64_encode($raw);
            }
            $totalBytes += strlen($raw);
            if ($totalBytes > self::MAX_ATTACHMENT_TOTAL_BYTES) {
                throw new \InvalidArgumentException(
                    'attachments exceed the 3 MB total limit'
                );
            }
            $item = ['filename' => $attachment->filename, 'content' => $encoded];
            if ($attachment->contentType !== null && $attachment->contentType !== '') {
                $item['contentType'] = $attachment->contentType;
            }
            $built[] = $item;
        }
        return $built;
    }

    /** @return bool|array<string, bool> */
    private function buildTracking(bool|TrackingOptions $tracking): bool|array
    {
        if ($tracking === false) {
            return false;
        }
        if ($tracking === true) {
            return ['opens' => true, 'clicks' => true];
        }
        return $tracking->toArray();
    }

    private function shouldRetry(HttpResponse $response): bool
    {
        return $response->status >= 500 || $response->status === 429;
    }

    private function retryWait(?HttpResponse $response, int $attempt): float
    {
        $retryAfter = $response?->header('retry-after');
        if ($retryAfter !== null && is_numeric($retryAfter)) {
            return min((float) $retryAfter, 30.0);
        }
        return $this->retryDelaySeconds * ($attempt + 1) + random_int(0, 200) / 1000;
    }

    private function sleep(float $seconds): void
    {
        if ($seconds > 0) {
            usleep((int) round($seconds * 1_000_000));
        }
    }

    private function parseResponse(HttpResponse $response): SendResult
    {
        $data = json_decode($response->body, true);
        if (!is_array($data)) {
            $data = [];
        }
        if ($response->status >= 200 && $response->status < 300) {
            return SendResult::fromArray($data);
        }
        throw new MailZenoException(
            isset($data['error']) ? (string) $data['error'] : 'MailZeno API request failed',
            status: $response->status,
            errorCode: isset($data['code']) ? (string) $data['code'] : null,
            requestId: $response->header('x-request-id'),
        );
    }
}
