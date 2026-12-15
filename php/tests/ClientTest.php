<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use PHPUnit\Framework\TestCase;
use Groundmail\Client;
use Groundmail\GroundmailError;
use Groundmail\HttpClient;

final class ClientTest extends TestCase
{
    public function testSendsItsUserAgent(): void
    {
        $sent = [];
        $transport = function (string $method, string $path, ?array $body, array $headers) use (&$sent): array {
            $sent[] = $headers;

            return [];
        };
        $http = new HttpClient('gm_test_key', transport: $transport);

        $http->request('GET', '/domains');
        $http->request('GET', '/domains', null, ['User-Agent' => 'my-app/1.0']);

        self::assertSame('groundmail-php/'.HttpClient::VERSION.' php/'.PHP_VERSION, $sent[0]['User-Agent']);
        self::assertSame('my-app/1.0', $sent[1]['User-Agent']);
    }

    public function testRequiresStxPrefix(): void
    {
        $this->expectException(\InvalidArgumentException::class);
        $this->expectExceptionMessage('gm_');

        new Client('bad');
    }

    public function testEmailsSend(): void
    {
        $lastRequest = null;

        $client = new Client(
            'gm_test_key',
            'https://api.example.com',
            function (string $method, string $path, ?array $body, array $headers) use (&$lastRequest): array {
                $lastRequest = compact('method', 'path', 'body', 'headers');

                return ['id' => 'msg_1', 'status' => 'sent'];
            },
        );

        $result = $client->emails->send([
            'from' => 'a@example.com',
            'to' => 'b@example.com',
            'subject' => 'Hi',
            'html' => '<p>Hi</p>',
        ]);

        self::assertSame(['id' => 'msg_1', 'status' => 'sent'], $result);
        self::assertSame('POST', $lastRequest['method']);
        self::assertSame('/emails', $lastRequest['path']);
        self::assertSame('Bearer gm_test_key', $lastRequest['headers']['Authorization'] ?? null);
    }

    public function testEmailsSendIncludesAttachmentsAndIdempotency(): void
    {
        $lastRequest = null;

        $client = new Client(
            'gm_test_key',
            'https://api.example.com',
            function (string $method, string $path, ?array $body, array $headers) use (&$lastRequest): array {
                $lastRequest = compact('method', 'path', 'body', 'headers');

                return ['id' => 'msg_2', 'status' => 'queued'];
            },
        );

        $client->emails->send([
            'from' => 'a@example.com',
            'to' => 'b@example.com',
            'subject' => 'Hi',
            'html' => '<p>Hi</p>',
            'attachments' => [
                [
                    'filename' => 'note.txt',
                    'content_type' => 'text/plain',
                    'content' => base64_encode('hello'),
                ],
            ],
            'idempotency_key' => 'idem-1',
        ]);

        self::assertSame('idem-1', $lastRequest['headers']['Idempotency-Key'] ?? null);
        self::assertSame(
            [
                [
                    'filename' => 'note.txt',
                    'content_type' => 'text/plain',
                    'content' => base64_encode('hello'),
                ],
            ],
            $lastRequest['body']['attachments'] ?? null,
        );
    }

    public function testHttpErrorRaisesGroundmailError(): void
    {
        $client = new Client(
            'gm_test_key',
            'https://api.example.com',
            function (): array {
                throw GroundmailError::fromResponse(401, ['error' => ['message' => 'Invalid API key']]);
            },
        );

        $this->expectException(GroundmailError::class);
        $this->expectExceptionMessage('Invalid API key');

        $client->emails->send([
            'from' => 'a@example.com',
            'to' => 'b@example.com',
            'subject' => 'Hi',
            'html' => '<p>Hi</p>',
        ]);
    }

    /** @param list<array<string, mixed>> $sent */
    private function validateClient(array &$sent): Client
    {
        return new Client(
            'gm_test_key',
            'https://api.example.com',
            function (string $method, string $path, ?array $body, array $headers) use (&$sent): array {
                $sent[] = compact('method', 'path', 'body');

                return ['email' => 'ada@gmial.com', 'verdict' => 'invalid', 'suggestion' => 'ada@gmail.com'];
            },
        );
    }

    public function testValidate(): void
    {
        $sent = [];
        $result = $this->validateClient($sent)->validate('ada@gmial.com');

        self::assertSame('invalid', $result['verdict']);
        self::assertSame(['method' => 'POST', 'path' => '/validate', 'body' => ['email' => 'ada@gmial.com']], $sent[0]);
    }

    public function testValidateWithMailboxCheckAndTenant(): void
    {
        $sent = [];
        $this->validateClient($sent)->validate('ada@acme.com', mailboxCheck: true, tenant: 'cust_1');

        self::assertSame(['email' => 'ada@acme.com', 'mailbox_check' => true, 'tenant' => 'cust_1'], $sent[0]['body']);
    }

    public function testValidateBatch(): void
    {
        $sent = [];
        $this->validateClient($sent)->validateBatch(['a@acme.com', 'b@acme.com'], mailboxCheck: true);

        self::assertSame('/validate/batch', $sent[0]['path']);
        self::assertSame(['emails' => ['a@acme.com', 'b@acme.com'], 'mailbox_check' => true], $sent[0]['body']);
    }

    public function testValidateErrorRaises(): void
    {
        $client = new Client(
            'gm_test_key',
            transport: function (): array {
                throw GroundmailError::fromResponse(401, ['error' => ['message' => 'Invalid API key']]);
            },
        );

        $this->expectException(GroundmailError::class);
        $client->validate('a@b.com');
    }

    /**
     * @param list<string> $paths
     */
    private function listClient(array &$paths): Client
    {
        return new Client(
            'gm_test_key',
            transport: function (string $method, string $path) use (&$paths): array {
                $paths[] = $path;

                return ['emails' => []];
            },
        );
    }

    public function testEmailsListWithoutFilters(): void
    {
        $paths = [];
        $client = $this->listClient($paths);
        $client->emails->list();
        $client->emails->list(10);
        $client->emails->list(10, 'c_1');

        self::assertSame(['/emails', '/emails?limit=10', '/emails?limit=10&cursor=c_1'], $paths);
    }

    public function testEmailsListEncodesPlusInTo(): void
    {
        $paths = [];
        $this->listClient($paths)->emails->list(to: 'a+b@x.com');

        self::assertSame('/emails?to=a%2Bb%40x.com', $paths[0]);
    }

    public function testEmailsListRepeatsTagsWithoutBrackets(): void
    {
        $paths = [];
        $client = $this->listClient($paths);
        $client->emails->list(tag: ['order_id:ord_123', 'plan']);
        $client->emails->list(tag: 'plan');

        self::assertSame('/emails?tag=order_id%3Aord_123&tag=plan', $paths[0]);
        self::assertSame('/emails?tag=plan', $paths[1]);
    }

    public function testEmailsListDateBounds(): void
    {
        $paths = [];
        $this->listClient($paths)->emails->list(createdAfter: '2026-12-01T09:30:00+01:00', createdBefore: '2026-12-08');

        self::assertSame('/emails?created_after=2026-12-01T09%3A30%3A00%2B01%3A00&created_before=2026-12-08', $paths[0]);
    }

    public function testEmailsListSendsBoolsAndPositionalCallersStillWork(): void
    {
        $paths = [];
        $client = $this->listClient($paths);
        $client->emails->list(test: true);
        $client->emails->list(test: false);
        $client->emails->list(5, null, null, 'bounced', null, null, null, null, 'product', 'cust_1');

        self::assertSame('/emails?test=true', $paths[0]);
        self::assertSame('/emails?test=false', $paths[1]);
        self::assertSame('/emails?limit=5&tenant=cust_1&stream=product&status=bounced', $paths[2]);
    }

    public function testOtherListBoolParamsAreLowercase(): void
    {
        $paths = [];
        $this->listClient($paths)->domains->list(inboundEnabled: true);

        self::assertSame('/domains?inbound_enabled=true', $paths[0]);
    }

    /**
     * @param list<array{method: string, path: string, body: ?array<string, mixed>}> $sent
     * @param array<string, mixed> $response
     */
    private function receivedClient(array &$sent, array $response = ['received_emails' => []]): Client
    {
        return new Client(
            'gm_test_key',
            transport: function (string $method, string $path, ?array $body) use (&$sent, $response): array {
                $sent[] = ['method' => $method, 'path' => $path, 'body' => $body];

                return $response;
            },
        );
    }

    public function testReceivedEmailsListWithoutFilters(): void
    {
        $sent = [];
        $client = $this->receivedClient($sent);
        $client->receivedEmails->list();
        $client->receivedEmails->list(10, 'c_1');

        self::assertSame('GET', $sent[0]['method']);
        self::assertSame('/received-emails', $sent[0]['path']);
        self::assertSame('/received-emails?limit=10&cursor=c_1', $sent[1]['path']);
    }

    public function testReceivedEmailsListMapsEachFilter(): void
    {
        $sent = [];
        $client = $this->receivedClient($sent);
        $client->receivedEmails->list(domain: 'acme.com');
        $client->receivedEmails->list(inReplyToEmail: 'msg_1');
        $client->receivedEmails->list(to: 'support+billing@acme.com');
        $client->receivedEmails->list(from: 'ada+x@example.com');
        $client->receivedEmails->list(receivedAfter: '2026-12-01T09:30:00+01:00', receivedBefore: '2026-12-08');

        self::assertSame([
            '/received-emails?domain=acme.com',
            '/received-emails?in_reply_to_email=msg_1',
            '/received-emails?to=support%2Bbilling%40acme.com',
            '/received-emails?from=ada%2Bx%40example.com',
            '/received-emails?received_after=2026-12-01T09%3A30%3A00%2B01%3A00&received_before=2026-12-08',
        ], array_column($sent, 'path'));
    }

    public function testReceivedEmailsGetEncodesTheId(): void
    {
        $sent = [];
        $result = $this->receivedClient($sent, ['received_email' => ['id' => 'inb_a/b']])->receivedEmails->get('inb_a/b');

        self::assertSame(['received_email' => ['id' => 'inb_a/b']], $result);
        self::assertSame(['method' => 'GET', 'path' => '/received-emails/inb_a%2Fb', 'body' => null], $sent[0]);
    }

    public function testReceivedEmailsRetryForward(): void
    {
        $sent = [];
        $result = $this->receivedClient($sent, ['ok' => true])->receivedEmails->retryForward('inb_1');

        self::assertSame(['ok' => true], $result);
        self::assertSame(['method' => 'POST', 'path' => '/received-emails/inb_1/forward/retry', 'body' => null], $sent[0]);
    }

    public function testReceivedEmailsListValidationErrorRaises(): void
    {
        $client = new Client(
            'gm_test_key',
            transport: function (): array {
                throw GroundmailError::fromResponse(400, ['error' => [
                    'message' => 'received_after must be an ISO 8601 date',
                    'code' => 'validation_error',
                ]]);
            },
        );

        try {
            $client->receivedEmails->list(receivedAfter: 'yesterday');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(400, $error->status);
            self::assertSame('validation_error', $error->errorCode);
        }
    }
}
