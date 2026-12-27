<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Sends one HTTP request. Implementations throw MailZenoException on
 * network errors so the client can apply its retry policy.
 */
interface HttpTransport
{
    /**
     * @param array<string, string> $headers
     *
     * @throws MailZenoException On network errors.
     */
    public function send(string $method, string $url, array $headers, string $body, float $timeoutSeconds): HttpResponse;
}
