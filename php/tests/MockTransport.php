<?php

declare(strict_types=1);

namespace MailZeno\Tests;

use MailZeno\HttpResponse;
use MailZeno\HttpTransport;
use MailZeno\MailZenoException;

/**
 * Queue-based mock transport. Each queued item is an HttpResponse to
 * return or a MailZenoException to throw (network error).
 */
final class MockTransport implements HttpTransport
{
    /** @var array<int, array{method: string, url: string, headers: array<string, string>, body: string}> */
    public array $requests = [];

    /** @var array<int, HttpResponse|MailZenoException> */
    private array $queue;

    /** @param array<int, HttpResponse|MailZenoException> $queue */
    public function __construct(array $queue)
    {
        $this->queue = array_values($queue);
    }

    public function send(string $method, string $url, array $headers, string $body, float $timeoutSeconds): HttpResponse
    {
        $this->requests[] = ['method' => $method, 'url' => $url, 'headers' => $headers, 'body' => $body];
        $next = array_shift($this->queue);
        if ($next instanceof MailZenoException) {
            throw $next;
        }
        if ($next === null) {
            throw new \LogicException('MockTransport queue exhausted');
        }
        return $next;
    }

    /** @return array<string, mixed> */
    public function lastPayload(): array
    {
        $decoded = json_decode($this->requests[array_key_last($this->requests)]['body'], true);
        return is_array($decoded) ? $decoded : [];
    }
}
