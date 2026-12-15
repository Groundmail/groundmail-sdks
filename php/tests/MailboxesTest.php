<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\GroundmailError;
use Groundmail\HttpClient;
use Groundmail\MailboxAttachmentDownload;
use Groundmail\MailboxesResource;
use PHPUnit\Framework\TestCase;

final class MailboxesTest extends TestCase
{
    // `+` and `@` must be encoded so the address stays one path segment.
    private const ADDRESS = 'agent+1@x.dev';
    private const ENCODED = 'agent%2B1%40x.dev';

    /** @var list<array{method: string, path: string, body: ?array<string, mixed>, headers: array<string, string>, options: ?array<string, mixed>}> */
    private array $sent = [];

    /**
     * A client whose transport records each call and answers with the next response
     * (an array to return, or a Throwable to throw); the last one repeats.
     *
     * @param list<array<string, mixed>|\Throwable> $responses
     */
    private function client(array $responses = [[]]): Client
    {
        $this->sent = [];

        return new Client('gm_test_key', transport: function (string $method, string $path, ?array $body, array $headers) use (&$responses): array {
            $args = func_get_args();
            $this->sent[] = [
                'method' => $method,
                'path' => $path,
                'body' => $body,
                'headers' => $headers,
                'options' => $args[4] ?? null,
            ];
            $response = count($responses) > 1 ? array_shift($responses) : $responses[0];
            if ($response instanceof \Throwable) {
                throw $response;
            }

            return $response;
        });
    }

    /** @return array{string, string, ?array<string, mixed>} */
    private function last(): array
    {
        $call = $this->sent[count($this->sent) - 1];

        return [$call['method'], $call['path'], $call['body']];
    }

    // ---------- Mailboxes ----------

    public function testCreateReturnsTheMailbox(): void
    {
        $mailbox = $this->client([['mailbox' => ['id' => 'mbx_1']]])->mailboxes->create(['local_part' => 'signup-bot', 'domain' => null]);

        self::assertSame(['id' => 'mbx_1'], $mailbox);
        self::assertSame(['POST', '/mailboxes', ['local_part' => 'signup-bot']], $this->last());
    }

    public function testList(): void
    {
        $client = $this->client([['data' => [], 'next_cursor' => null]]);
        $client->mailboxes->list();
        $page = $client->mailboxes->list(limit: 10, cursor: 'c_1', tenant: 'cust 1');

        self::assertSame(['data' => [], 'next_cursor' => null], $page);
        self::assertSame(['GET', '/mailboxes', null], [$this->sent[0]['method'], $this->sent[0]['path'], $this->sent[0]['body']]);
        self::assertSame(['GET', '/mailboxes?tenant=cust%201&limit=10&cursor=c_1', null], $this->last());
    }

    public function testGetEncodesTheAddress(): void
    {
        $mailbox = $this->client([['mailbox' => ['id' => 'mbx_1']]])->mailboxes->get(self::ADDRESS);

        self::assertSame(['id' => 'mbx_1'], $mailbox);
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED, null], $this->last());
    }

    public function testUpdatePauseAndResume(): void
    {
        $client = $this->client([['mailbox' => ['id' => 'mbx_1']]]);

        $client->mailboxes->update(self::ADDRESS, ['display_name' => 'Bot', 'send_as' => null]);
        self::assertSame(['PATCH', '/mailboxes/'.self::ENCODED, ['display_name' => 'Bot', 'send_as' => null]], $this->last());

        $client->mailboxes->pause(self::ADDRESS, 'Checking a loop');
        self::assertSame(['PATCH', '/mailboxes/'.self::ENCODED, ['status' => 'paused', 'reason' => 'Checking a loop']], $this->last());

        $client->mailboxes->pause(self::ADDRESS);
        self::assertSame(['status' => 'paused'], $this->last()[2]);

        $client->mailboxes->resume(self::ADDRESS);
        self::assertSame(['PATCH', '/mailboxes/'.self::ENCODED, ['status' => 'active']], $this->last());
    }

    public function testUsage(): void
    {
        $client = $this->client([['usage' => ['sent' => 3]]]);

        self::assertSame(['sent' => 3], $client->mailboxes->usage(self::ADDRESS, days: 7));
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED.'/usage?days=7', null], $this->last());

        $client->mailboxes->usage(self::ADDRESS);
        self::assertSame('/mailboxes/'.self::ENCODED.'/usage', $this->last()[1]);
    }

    public function testForward(): void
    {
        $old = $this->client([['mailbox' => ['id' => 'mbx_old']]])->mailboxes->forward(self::ADDRESS, 'bot@agents.example.com');

        self::assertSame(['id' => 'mbx_old'], $old);
        self::assertSame(['POST', '/mailboxes/'.self::ENCODED.'/forward', ['to' => 'bot@agents.example.com']], $this->last());
    }

    public function testDelete(): void
    {
        $result = $this->client([['deleted' => true]])->mailboxes->delete(self::ADDRESS);

        self::assertSame(['deleted' => true], $result);
        self::assertSame(['DELETE', '/mailboxes/'.self::ENCODED, null], $this->last());
    }

    public function testDeleteManyPostsToMailboxesDelete(): void
    {
        $response = ['deleted' => ['mbx_1'], 'not_found' => [self::ADDRESS]];
        $result = $this->client([$response])->mailboxes->deleteMany(['mbx_1', self::ADDRESS]);

        self::assertSame($response, $result);
        self::assertSame(['POST', '/mailboxes/delete', ['ids' => ['mbx_1', self::ADDRESS]]], $this->last());
    }

    public function testDeleteManyWithNothingMakesNoRequest(): void
    {
        $result = $this->client()->mailboxes->deleteMany([]);

        self::assertSame(['deleted' => [], 'not_found' => []], $result);
        self::assertSame([], $this->sent);
    }

    public function testSetAndVerifyOwner(): void
    {
        $client = $this->client([['level' => 'verified']]);

        $client->mailboxes->setOwner(self::ADDRESS, 'ada@example.com');
        self::assertSame(['POST', '/mailboxes/'.self::ENCODED.'/owner', ['owner_email' => 'ada@example.com']], $this->last());

        $client->mailboxes->verifyOwner(self::ADDRESS, '123456');
        self::assertSame(['POST', '/mailboxes/'.self::ENCODED.'/owner/verify', ['code' => '123456']], $this->last());
    }

    public function testAnotherAccountsMailboxIsNotFound(): void
    {
        $client = $this->client([GroundmailError::fromResponse(404, ['error' => [
            'message' => 'Mailbox not found',
            'code' => 'not_found',
        ]])]);

        try {
            $client->mailboxes->get('mbx_someone_else');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
        }
    }

    public function testAMissingWrapperFailsClearly(): void
    {
        $this->expectException(\UnexpectedValueException::class);
        $this->expectExceptionMessage('mailbox');

        $this->client([['id' => 'mbx_1']])->mailboxes->get('mbx_1');
    }

    // ---------- Wait ----------

    public function testWaitReturnsTheMessageWithItsOwnTimeout(): void
    {
        $message = ['id' => 'mbm_1', 'code' => '123456'];
        $result = $this->client([['message' => $message]])->mailboxes->wait(
            self::ADDRESS,
            from: 'no-reply@service.com',
            since: '2026-12-15T10:00:00Z',
            thread: 'thd_1',
        );

        self::assertSame($message, $result);
        self::assertSame(
            ['GET', '/mailboxes/'.self::ENCODED.'/wait?timeout=30&since=2026-12-15T10%3A00%3A00Z&from=no-reply%40service.com&thread=thd_1', null],
            $this->last(),
        );
        self::assertSame(['timeout' => (float) MailboxesResource::WAIT_REQUEST_TIMEOUT_SECONDS], $this->sent[0]['options']);
        self::assertGreaterThan(MailboxesResource::WAIT_MAX_SECONDS, MailboxesResource::WAIT_REQUEST_TIMEOUT_SECONDS);
    }

    public function testWaitFormatsADateSince(): void
    {
        $this->client([['message' => ['id' => 'mbm_1']]])->mailboxes->wait(
            'mbx_1',
            since: new \DateTimeImmutable('2026-12-15T10:00:00.250+00:00'),
        );

        self::assertStringContainsString('since=2026-12-15T10%3A00%3A00.250%2B00%3A00', $this->last()[1]);
    }

    public function testWaitOverSixtySecondsCarriesSinceForwardThenTimesOut(): void
    {
        $timeout = static fn (string $since): GroundmailError => GroundmailError::fromResponse(408, ['error' => [
            'message' => 'No message arrived',
            'code' => 'timeout',
            'details' => ['since' => $since],
        ]]);
        $client = $this->client([
            $timeout('2026-12-15T10:00:00.000Z'),
            $timeout('2026-12-15T10:01:00.000Z'),
            $timeout('2026-12-15T10:02:00.000Z'),
        ]);

        try {
            $client->mailboxes->wait(self::ADDRESS, timeout: 150);
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(408, $error->status);
            self::assertSame('timeout', $error->errorCode);
            self::assertSame('2026-12-15T10:02:00.000Z', $error->details['since'] ?? null);
        }

        $base = '/mailboxes/'.self::ENCODED.'/wait';
        self::assertSame([
            $base.'?timeout=60',
            $base.'?timeout=60&since=2026-12-15T10%3A00%3A00.000Z',
            $base.'?timeout=30&since=2026-12-15T10%3A01%3A00.000Z',
        ], array_column($this->sent, 'path'));
    }

    public function testWaitWithNoTimeLeftChecksOnce(): void
    {
        $client = $this->client([GroundmailError::fromResponse(408, ['error' => ['message' => 'No message arrived', 'code' => 'timeout']])]);

        try {
            $client->mailboxes->wait('mbx_1', since: '2026-12-15T10:00:00Z', timeout: 0);
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame('timeout', $error->errorCode);
            self::assertSame('2026-12-15T10:00:00Z', $error->details['since'] ?? null);
        }
        self::assertCount(1, $this->sent);
        self::assertStringContainsString('timeout=0', $this->sent[0]['path']);
    }

    public function testWaitRethrowsOtherErrors(): void
    {
        $client = $this->client([GroundmailError::fromResponse(404, ['error' => ['message' => 'Mailbox not found', 'code' => 'not_found']])]);

        try {
            $client->mailboxes->wait('mbx_someone_else', timeout: 150);
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame('not_found', $error->errorCode);
        }
        self::assertCount(1, $this->sent);
    }

    public function testOnlyWaitSetsARequestTimeout(): void
    {
        $client = $this->client([['mailbox' => ['id' => 'mbx_1'], 'message' => ['id' => 'mbm_1'], 'thread' => ['id' => 'thd_1']]]);
        $client->mailboxes->get('mbx_1');
        $client->mailboxes->messages->get('mbx_1', 'mbm_1');
        $client->mailboxes->threads->list('mbx_1');
        $client->domains->list();

        self::assertSame([null, null, null, null], array_column($this->sent, 'options'));
    }

    // ---------- Messages ----------

    public function testMessagesList(): void
    {
        $client = $this->client([['data' => []]]);
        $client->mailboxes->messages->list(self::ADDRESS);
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED.'/messages', null], $this->last());

        $client->mailboxes->messages->list(
            self::ADDRESS,
            q: 'invoice',
            from: 'billing+x@vendor.com',
            thread: 'thd_1',
            label: 'todo',
            unread: true,
            since: '2026-12-01',
            includeHeld: false,
            limit: 20,
            cursor: 'c_1',
        );
        self::assertSame(
            '/mailboxes/'.self::ENCODED.'/messages?q=invoice&from=billing%2Bx%40vendor.com&thread=thd_1&label=todo&unread=true&since=2026-12-01&include_held=false&limit=20&cursor=c_1',
            $this->last()[1],
        );
    }

    public function testMessagesGetAndUpdate(): void
    {
        $client = $this->client([['message' => ['id' => 'mbm_1']]]);

        self::assertSame(['id' => 'mbm_1'], $client->mailboxes->messages->get(self::ADDRESS, 'mbm_1'));
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED.'/messages/mbm_1', null], $this->last());

        $client->mailboxes->messages->update(self::ADDRESS, 'mbm_1', labels: ['done'], read: true);
        self::assertSame(['PATCH', '/mailboxes/'.self::ENCODED.'/messages/mbm_1', ['labels' => ['done'], 'read' => true]], $this->last());

        $client->mailboxes->messages->update(self::ADDRESS, 'mbm_1', read: false);
        self::assertSame(['read' => false], $this->last()[2]);
    }

    public function testMessagesSend(): void
    {
        $client = $this->client([['email_id' => 'em_1']]);
        $params = ['to' => 'ada@example.com', 'subject' => 'Your report', 'text' => 'It is ready.'];

        $client->mailboxes->messages->send('bot@agents.example.com', $params, 'send-1');
        self::assertSame(['POST', '/mailboxes/bot%40agents.example.com/messages', $params], $this->last());
        self::assertSame('send-1', $this->sent[0]['headers']['Idempotency-Key'] ?? null);

        $client->mailboxes->messages->send('bot@agents.example.com', $params + ['idempotency_key' => 'send-2']);
        self::assertSame($params, $this->last()[2]);
        self::assertSame('send-2', $this->sent[1]['headers']['Idempotency-Key'] ?? null);

        $client->mailboxes->messages->send('bot@agents.example.com', $params);
        self::assertArrayNotHasKey('Idempotency-Key', $this->sent[2]['headers']);
    }

    public function testMessagesReplySendsTheIdempotencyKeyHeader(): void
    {
        $result = $this->client([['email_id' => 'em_1']])->mailboxes->messages->reply(
            self::ADDRESS,
            'mbm_1',
            ['text' => 'Thanks, that worked.', 'reply_all' => true],
            idempotencyKey: 'mbm_1',
        );

        self::assertSame(['email_id' => 'em_1'], $result);
        self::assertSame(
            ['POST', '/mailboxes/'.self::ENCODED.'/messages/mbm_1/reply', ['text' => 'Thanks, that worked.', 'reply_all' => true]],
            $this->last(),
        );
        self::assertSame('mbm_1', $this->sent[0]['headers']['Idempotency-Key'] ?? null);
        self::assertSame('Bearer gm_test_key', $this->sent[0]['headers']['Authorization'] ?? null);
    }

    public function testDownloadAttachmentReturnsTheExactBytes(): void
    {
        // Not valid UTF-8, and has a NUL: json_decode or a text decode would mangle it.
        $bytes = "\x89PNG\r\n\x1a\n\x00\xff\xfe\xc3\x28";
        $client = $this->client([[
            'content' => $bytes,
            'headers' => [
                'content-type' => 'image/png',
                'content-disposition' => "attachment; filename=\"resume.png\"; filename*=UTF-8''r%C3%A9sum%C3%A9.png",
            ],
        ]]);

        $file = $client->mailboxes->messages->downloadAttachment(self::ADDRESS, 'mbm_1', 'att_1');

        self::assertInstanceOf(MailboxAttachmentDownload::class, $file);
        self::assertSame($bytes, $file->content);
        self::assertSame(strlen($bytes), $file->size);
        self::assertSame('image/png', $file->contentType);
        self::assertSame('résumé.png', $file->filename);
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED.'/messages/mbm_1/attachments/att_1', null], $this->last());
        self::assertSame(['raw' => true], $this->sent[0]['options']);
    }

    public function testDownloadAttachmentFallsBackForMissingHeaders(): void
    {
        $client = $this->client([['content' => 'x', 'headers' => ['Content-Disposition' => 'attachment; filename="notes.txt"']]]);
        $file = $client->mailboxes->messages->downloadAttachment('mbx_1', 'mbm_1', 'att_1');
        self::assertSame('application/octet-stream', $file->contentType);
        self::assertSame('notes.txt', $file->filename);

        $client = $this->client([['content' => 'x']]);
        self::assertNull($client->mailboxes->messages->downloadAttachment('mbx_1', 'mbm_1', 'att_1')->filename);
    }

    public function testDownloadAttachmentNotFound(): void
    {
        $client = $this->client([GroundmailError::fromResponse(404, ['error' => ['message' => 'Attachment not found', 'code' => 'not_found']])]);

        $this->expectException(GroundmailError::class);
        $client->mailboxes->messages->downloadAttachment('mbx_1', 'mbm_1', 'att_missing');
    }

    public function testRequestBytesRefusesAJsonTransportAnswer(): void
    {
        $this->expectException(\UnexpectedValueException::class);

        $this->client([['message' => 'not bytes']])->mailboxes->messages->downloadAttachment('mbx_1', 'mbm_1', 'att_1');
    }

    // ---------- Threads ----------

    public function testThreads(): void
    {
        $client = $this->client([['data' => [], 'thread' => ['id' => 'thd_1']]]);

        $client->mailboxes->threads->list(self::ADDRESS, label: 'todo', participant: 'ada+x@example.com', unread: true, archived: false, since: '2026-12-01', includeHeld: true, limit: 5, cursor: 'c_1');
        self::assertSame(
            ['GET', '/mailboxes/'.self::ENCODED.'/threads?label=todo&participant=ada%2Bx%40example.com&unread=true&archived=false&since=2026-12-01&include_held=true&limit=5&cursor=c_1', null],
            $this->last(),
        );

        self::assertSame(['id' => 'thd_1'], $client->mailboxes->threads->get(self::ADDRESS, 'thd_1'));
        self::assertSame(['GET', '/mailboxes/'.self::ENCODED.'/threads/thd_1', null], $this->last());

        $client->mailboxes->threads->get(self::ADDRESS, 'thd_1', includeHeld: true);
        self::assertSame('/mailboxes/'.self::ENCODED.'/threads/thd_1?include_held=true', $this->last()[1]);

        $client->mailboxes->threads->update(self::ADDRESS, 'thd_1', labels: ['done'], archived: true);
        self::assertSame(['PATCH', '/mailboxes/'.self::ENCODED.'/threads/thd_1', ['labels' => ['done'], 'archived' => true]], $this->last());
    }

    // ---------- Instant mailboxes ----------

    public function testCreateInstantMailboxSendsNoKey(): void
    {
        $sent = [];
        $result = MailboxesResource::createInstantMailbox(
            localPart: 'scout',
            ownerEmail: 'ada@example.com',
            transport: function (string $method, string $path, ?array $body, array $headers) use (&$sent): array {
                $sent[] = compact('method', 'path', 'body', 'headers');

                return ['mailbox' => ['id' => 'mbx_1'], 'api_key' => 'gm_mbx_1', 'level' => 'attached'];
            },
        );

        self::assertSame('gm_mbx_1', $result['api_key']);
        self::assertSame('POST', $sent[0]['method']);
        self::assertSame('/mailboxes/instant', $sent[0]['path']);
        self::assertSame(['local_part' => 'scout', 'owner_email' => 'ada@example.com'], $sent[0]['body']);
        self::assertArrayNotHasKey('Authorization', $sent[0]['headers']);
        self::assertStringStartsWith('groundmail-php/'.HttpClient::VERSION, $sent[0]['headers']['User-Agent']);
    }

    // ---------- Contract: every /mailboxes operation has a PHP method ----------

    private const OPENAPI = __DIR__.'/../../../openapi/groundmail.yaml';

    /**
     * operationId => the PHP method that covers it, as a property path from the client
     * (`mailboxes.messages.list`) or a static method (`Class::method`).
     */
    private const OPERATION_METHODS = [
        'listMailboxes' => 'mailboxes.list',
        'createMailbox' => 'mailboxes.create',
        'deleteMailboxes' => 'mailboxes.deleteMany',
        'createInstantMailbox' => MailboxesResource::class.'::createInstantMailbox',
        'setMailboxOwner' => 'mailboxes.setOwner',
        'verifyMailboxOwner' => 'mailboxes.verifyOwner',
        'getMailbox' => 'mailboxes.get',
        'updateMailbox' => 'mailboxes.update',
        'deleteMailbox' => 'mailboxes.delete',
        'forwardMailbox' => 'mailboxes.forward',
        'listMailboxThreads' => 'mailboxes.threads.list',
        'getMailboxThread' => 'mailboxes.threads.get',
        'updateMailboxThread' => 'mailboxes.threads.update',
        'listMailboxMessages' => 'mailboxes.messages.list',
        'sendMailboxMessage' => 'mailboxes.messages.send',
        'getMailboxMessage' => 'mailboxes.messages.get',
        'updateMailboxMessage' => 'mailboxes.messages.update',
        'replyToMailboxMessage' => 'mailboxes.messages.reply',
        'getMailboxAttachment' => 'mailboxes.messages.downloadAttachment',
        'waitForMailboxMessage' => 'mailboxes.wait',
        'getMailboxUsage' => 'mailboxes.usage',
    ];

    /** Operations deliberately left out of the PHP SDK, each with the reason. Empty today. */
    private const SKIPPED_OPERATIONS = [];

    /** @return list<string> operationIds of every operation under a `/mailboxes*` path */
    private static function mailboxOperations(string $yaml): array
    {
        $operations = [];
        $inMailboxes = false;
        foreach (preg_split('/\R/', $yaml) ?: [] as $line) {
            if (preg_match('/^  (\/\S*):\s*$/', $line, $path) === 1) {
                $inMailboxes = str_starts_with($path[1], '/mailboxes');
                continue;
            }
            if (preg_match('/^\S/', $line) === 1) {
                $inMailboxes = false;
                continue;
            }
            if ($inMailboxes && preg_match("/^      operationId:\\s*'?([A-Za-z0-9_]+)'?\\s*$/", $line, $operation) === 1) {
                $operations[] = $operation[1];
            }
        }

        return $operations;
    }

    private static function resolves(Client $client, string $target): bool
    {
        if (str_contains($target, '::')) {
            [$class, $method] = explode('::', $target, 2);

            return method_exists($class, $method) && (new \ReflectionMethod($class, $method))->isStatic();
        }
        $names = explode('.', $target);
        $method = array_pop($names);
        $object = $client;
        foreach ($names as $name) {
            if (!property_exists($object, $name)) {
                return false;
            }
            $object = $object->{$name};
        }

        return is_object($object) && method_exists($object, $method) && (new \ReflectionMethod($object, $method))->isPublic();
    }

    public function testEveryMailboxOperationHasAPhpMethod(): void
    {
        if (!is_file(self::OPENAPI)) {
            self::markTestSkipped('the API contract lives in the monorepo, next to this package');
        }
        $operations = self::mailboxOperations((string) file_get_contents(self::OPENAPI));
        self::assertGreaterThanOrEqual(count(self::OPERATION_METHODS), count($operations), 'parsed fewer /mailboxes operations than expected');

        $missing = array_values(array_filter(
            $operations,
            static fn (string $op) => !isset(self::OPERATION_METHODS[$op]) && !isset(self::SKIPPED_OPERATIONS[$op]),
        ));
        self::assertSame([], $missing, '/mailboxes operations with no PHP method');

        $client = $this->client();
        $unresolved = array_filter(self::OPERATION_METHODS, static fn (string $target) => !self::resolves($client, $target));
        self::assertSame([], $unresolved, 'mapped to methods that do not exist');

        $stale = array_values(array_diff(array_keys(self::OPERATION_METHODS), $operations));
        self::assertSame([], $stale, 'mapped operations no longer in the API contract');
    }

    public function testTheContractParserFindsAnUnmappedOperation(): void
    {
        $yaml = "paths:\n  /mailboxes/{id}/new-thing:\n    post:\n      operationId: doNewThing\n  /emails:\n    get:\n      operationId: listEmails\n";

        self::assertSame(['doNewThing'], self::mailboxOperations($yaml));
        self::assertArrayNotHasKey('doNewThing', self::OPERATION_METHODS);
    }
}
