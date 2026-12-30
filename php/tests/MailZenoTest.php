<?php

declare(strict_types=1);

namespace MailZeno\Tests;

use MailZeno\Attachment;
use MailZeno\HttpResponse;
use MailZeno\MailZeno;
use MailZeno\MailZenoException;
use MailZeno\SendEmailRequest;
use MailZeno\TrackingOptions;
use PHPUnit\Framework\TestCase;

final class MailZenoTest extends TestCase
{
    private function ok(): HttpResponse
    {
        return new HttpResponse(200, [], json_encode([
            'success' => true,
            'messageId' => 'msg_01JEXAMPLE',
            'accepted' => ['user@example.com'],
            'rejected' => [],
            'response' => '250 OK',
        ]));
    }

    private function client(MockTransport $transport): MailZeno
    {
        return new MailZeno('mz_test_key', retryDelaySeconds: 0.0, transport: $transport);
    }

    private function rawRequest(array $overrides = []): SendEmailRequest
    {
        return new SendEmailRequest(
            from: $overrides['from'] ?? 'Acme <hello@acme.com>',
            to: $overrides['to'] ?? 'user@example.com',
            subject: $overrides['subject'] ?? 'Welcome to Acme',
            html: array_key_exists('html', $overrides) ? $overrides['html'] : '<p>Thanks for signing up.</p>',
            text: $overrides['text'] ?? null,
            templateId: $overrides['templateId'] ?? null,
            templateKey: $overrides['templateKey'] ?? null,
            variables: $overrides['variables'] ?? null,
            attachments: $overrides['attachments'] ?? null,
            tracking: $overrides['tracking'] ?? null,
            smtpId: $overrides['smtpId'] ?? null,
            idempotencyKey: $overrides['idempotencyKey'] ?? null,
        );
    }

    public function testRawSendHeadersAndPayload(): void
    {
        $transport = new MockTransport([$this->ok()]);
        $result = $this->client($transport)->emails->send(
            $this->rawRequest(['idempotencyKey' => 'send-123'])
        );

        self::assertTrue($result->success);
        self::assertSame('msg_01JEXAMPLE', $result->messageId);
        self::assertSame(['user@example.com'], $result->accepted);

        $request = $transport->requests[0];
        self::assertSame('POST', $request['method']);
        self::assertSame('https://api.mailzeno.dev/v1/emails', $request['url']);
        self::assertSame('Bearer mz_test_key', $request['headers']['Authorization']);
        self::assertSame('application/json', $request['headers']['Content-Type']);
        self::assertSame('mailzeno-php/0.1.1', $request['headers']['User-Agent']);
        self::assertSame('send-123', $request['headers']['Idempotency-Key']);

        $payload = $transport->lastPayload();
        self::assertSame('Acme <hello@acme.com>', $payload['from']);
        self::assertSame('user@example.com', $payload['to']);
        self::assertSame('<p>Thanks for signing up.</p>', $payload['html']);
        self::assertArrayNotHasKey('tracking', $payload);
    }

    public function testTemplateAttachmentsAndTrackingOff(): void
    {
        $transport = new MockTransport([$this->ok()]);
        $this->client($transport)->emails->send($this->rawRequest([
            'html' => null,
            'templateKey' => 'receipt',
            'variables' => ['name' => 'Sam', 'total' => '$42.00'],
            'attachments' => [
                new Attachment('receipt.pdf', '%PDF-fake', 'application/pdf'),
                new Attachment('note.txt', base64_encode('hello'), base64: true),
            ],
            'tracking' => false,
        ]));

        $payload = $transport->lastPayload();
        self::assertSame('receipt', $payload['templateKey']);
        self::assertSame(['name' => 'Sam', 'total' => '$42.00'], $payload['variables']);
        self::assertFalse($payload['tracking']);
        self::assertSame(base64_encode('%PDF-fake'), $payload['attachments'][0]['content']);
        self::assertSame('application/pdf', $payload['attachments'][0]['contentType']);
        self::assertSame(base64_encode('hello'), $payload['attachments'][1]['content']);
        self::assertArrayNotHasKey('html', $payload);
    }

    public function testTrackingOptionsObject(): void
    {
        $transport = new MockTransport([$this->ok()]);
        $this->client($transport)->emails->send($this->rawRequest([
            'tracking' => new TrackingOptions(opens: true, clicks: false),
        ]));

        self::assertSame(['opens' => true, 'clicks' => false], $transport->lastPayload()['tracking']);
    }

    public function testValidationErrors(): void
    {
        $client = $this->client(new MockTransport([]));

        $cases = [
            ['from' => ''],
            ['to' => []],
            ['subject' => ''],
            ['html' => null],
            ['templateId' => 'tpl_1', 'templateKey' => 'receipt', 'html' => null],
            ['templateKey' => 'receipt'],
            ['variables' => ['name' => 'Sam']],
            ['attachments' => array_fill(0, 6, new Attachment('a.txt', 'x'))],
            ['attachments' => [new Attachment('a.txt', 'not!base64!', base64: true)]],
            // The limit is on the combined size: two 2 MB files exceed it together.
            ['attachments' => [
                new Attachment('a.bin', str_repeat('x', 2 * 1024 * 1024)),
                new Attachment('b.bin', str_repeat('x', 2 * 1024 * 1024)),
            ]],
        ];
        foreach ($cases as $overrides) {
            try {
                $client->emails->send($this->rawRequest($overrides));
                self::fail('Expected InvalidArgumentException for ' . json_encode(array_keys($overrides)));
            } catch (\InvalidArgumentException) {
                self::addToAssertionCount(1);
            }
        }
    }

    public function testAttachmentsWithinTotalLimit(): void
    {
        $transport = new MockTransport([$this->ok()]);
        $oneMb = str_repeat('x', 1024 * 1024);
        $result = $this->client($transport)->emails->send($this->rawRequest([
            'attachments' => [
                new Attachment('a.bin', $oneMb),
                new Attachment('b.bin', $oneMb),
            ],
        ]));
        self::assertTrue($result->success);
        self::assertCount(2, $transport->lastPayload()['attachments']);
    }

    public function testClientErrorIsTypedAndNotRetried(): void
    {
        $transport = new MockTransport([
            new HttpResponse(401, ['x-request-id' => 'req_1'], '{"error":"Invalid API key","code":"unauthorized"}'),
        ]);

        try {
            $this->client($transport)->emails->send($this->rawRequest());
            self::fail('Expected MailZenoException');
        } catch (MailZenoException $e) {
            self::assertSame('Invalid API key', $e->getMessage());
            self::assertSame(401, $e->status);
            self::assertSame('unauthorized', $e->errorCode);
            self::assertSame('req_1', $e->requestId);
        }
        self::assertCount(1, $transport->requests);
    }

    public function testServerErrorIsRetried(): void
    {
        $transport = new MockTransport([
            new HttpResponse(500, [], '{"error":"Internal error"}'),
            $this->ok(),
        ]);

        $result = $this->client($transport)->emails->send($this->rawRequest());
        self::assertTrue($result->success);
        self::assertCount(2, $transport->requests);
    }

    public function testRateLimitRespectsRetryAfter(): void
    {
        $transport = new MockTransport([
            new HttpResponse(429, ['retry-after' => '0'], '{"error":"Too many requests"}'),
            $this->ok(),
        ]);

        $result = $this->client($transport)->emails->send($this->rawRequest());
        self::assertTrue($result->success);
        self::assertCount(2, $transport->requests);
    }

    public function testNetworkErrorIsRetried(): void
    {
        $transport = new MockTransport([
            new MailZenoException('Network error: timeout'),
            $this->ok(),
        ]);

        $result = $this->client($transport)->emails->send($this->rawRequest());
        self::assertTrue($result->success);
        self::assertCount(2, $transport->requests);
    }

    public function testRetriesExhaustedThrows(): void
    {
        $transport = new MockTransport([
            new HttpResponse(503, [], '{"error":"Unavailable","code":"unavailable"}'),
            new HttpResponse(503, [], '{"error":"Unavailable","code":"unavailable"}'),
            new HttpResponse(503, [], '{"error":"Unavailable","code":"unavailable"}'),
        ]);

        try {
            $this->client($transport)->emails->send($this->rawRequest());
            self::fail('Expected MailZenoException');
        } catch (MailZenoException $e) {
            self::assertSame(503, $e->status);
            self::assertSame('unavailable', $e->errorCode);
        }
        self::assertCount(3, $transport->requests);
    }

    public function testEmptyApiKeyThrows(): void
    {
        $this->expectException(MailZenoException::class);
        new MailZeno('');
    }
}
