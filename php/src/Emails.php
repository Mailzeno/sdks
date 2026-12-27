<?php

declare(strict_types=1);

namespace MailZeno;

/**
 * Email operations. Access via $client->emails.
 */
final class Emails
{
    public function __construct(private readonly MailZeno $client)
    {
    }

    /**
     * Send one email, raw HTML/text or from a saved template.
     *
     * @throws \InvalidArgumentException On invalid requests.
     * @throws MailZenoException         On API or network errors.
     */
    public function send(SendEmailRequest $request): SendResult
    {
        return $this->client->sendEmail($request);
    }
}
