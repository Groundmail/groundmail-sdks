<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\GroundmailError;
use PHPUnit\Framework\TestCase;

final class ContactsTest extends TestCase
{
    // `/`, `?` and `#` must be encoded so the id stays one path segment.
    private const ID = 'con_a/b?c#d';
    private const ENCODED = 'con_a%2Fb%3Fc%23d';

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

    /** The exact bytes and content type of the last call that sent a raw body. */
    private function lastRaw(): array
    {
        $call = $this->sent[count($this->sent) - 1];
        self::assertNull($call['body']);

        return [$call['method'], $call['path'], $call['options']['body'] ?? null, $call['headers']['Content-Type']];
    }

    private static function notFound(): GroundmailError
    {
        return GroundmailError::fromResponse(404, ['error' => ['message' => 'Contact not found', 'code' => 'not_found']]);
    }

    // ---------- Contacts ----------

    public function testList(): void
    {
        $client = $this->client([['data' => [], 'next_cursor' => null]]);
        $page = $client->contacts->list();

        self::assertSame(['data' => [], 'next_cursor' => null], $page);
        self::assertSame(['GET', '/contacts', null], $this->last());

        $client->contacts->list(limit: 50, cursor: 'c_1', email: 'ada+1@example.com', externalId: 'user 1', list: 'news/letter');
        self::assertSame(
            ['GET', '/contacts?limit=50&cursor=c_1&email=ada%2B1%40example.com&external_id=user%201&list=news%2Fletter', null],
            $this->last(),
        );
    }

    public function testCreateUpsertsAndReturnsTheContact(): void
    {
        $contact = $this->client([['contact' => ['id' => 'con_1']]])->contacts->create(
            'ada@example.com',
            'signup_form',
            ['first_name' => 'Ada', 'attributes' => ['plan' => 'pro', 'seats' => 3]],
        );

        self::assertSame(['id' => 'con_1'], $contact);
        self::assertSame(['POST', '/contacts', [
            'email' => 'ada@example.com',
            'consent_source' => 'signup_form',
            'first_name' => 'Ada',
            'attributes' => ['plan' => 'pro', 'seats' => 3],
        ]], $this->last());
    }

    public function testGetUpdateAndRemoveEncodeTheId(): void
    {
        $client = $this->client([['contact' => ['id' => self::ID]]]);

        self::assertSame(['id' => self::ID], $client->contacts->get(self::ID));
        self::assertSame(['GET', '/contacts/'.self::ENCODED, null], $this->last());

        // null clears a field, so it is sent, not dropped.
        $client->contacts->update(self::ID, ['attributes' => ['plan' => 'team'], 'last_name' => null]);
        self::assertSame(['PATCH', '/contacts/'.self::ENCODED, ['attributes' => ['plan' => 'team'], 'last_name' => null]], $this->last());

        $client = $this->client([['deleted' => true]]);
        self::assertSame(['deleted' => true], $client->contacts->remove(self::ID));
        self::assertSame(['DELETE', '/contacts/'.self::ENCODED, null], $this->last());
    }

    public function testAnUnknownContactThrowsNotFound(): void
    {
        $client = $this->client([self::notFound()]);

        try {
            $client->contacts->get('con_missing');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
        }
    }

    // ---------- Batch ----------

    public function testBatchSendsTheRowsAndTopLevelConsent(): void
    {
        $answer = ['created' => 1, 'updated' => 1, 'errors' => []];
        $rows = [['email' => 'ada@example.com', 'first_name' => 'Ada'], ['email' => 'grace@example.com']];
        $result = $this->client([$answer])->contacts->batch($rows, 'signup_form');

        self::assertSame($answer, $result);
        [$method, $path, $body, $contentType] = $this->lastRaw();
        self::assertSame(['POST', '/contacts/batch', 'application/json'], [$method, $path, $contentType]);
        self::assertSame(['consent_source' => 'signup_form', 'contacts' => $rows], json_decode($body, true));
    }

    public function testBatchOmitsANullConsentAndKeepsOtherTopLevelFields(): void
    {
        $this->client([['created' => 0, 'updated' => 0, 'errors' => []]])->contacts->batch([['email' => 'a@example.com', 'consent_source' => 'import']], params: ['dry_run' => true]);

        self::assertSame('{"dry_run":true,"contacts":[{"email":"a@example.com","consent_source":"import"}]}', $this->lastRaw()[2]);
    }

    public function testBatchSendsNonAsciiAsUtf8NotEscapes(): void
    {
        $rows = [['email' => 'yuki@example.com', 'first_name' => '雪', 'last_name' => 'Ñúñez', 'attributes' => ['city' => 'Москва']]];
        $this->client([['created' => 1, 'updated' => 0, 'errors' => []]])->contacts->batch($rows, 'signup_form');

        $body = $this->lastRaw()[2];
        self::assertStringNotContainsString('\u', $body);
        self::assertStringContainsString('"first_name":"雪"', $body);
        self::assertStringContainsString('Москва', $body);
        self::assertTrue(mb_check_encoding($body, 'UTF-8'));
        self::assertSame($rows, json_decode($body, true)['contacts']);
    }

    public function testBatchTakesAnIterable(): void
    {
        $users = (static function (): \Generator {
            yield 'ada' => ['email' => 'ada@example.com'];
            yield 'grace' => ['email' => 'grace@example.com'];
        })();
        $this->client([['created' => 2, 'updated' => 0, 'errors' => []]])->contacts->batch($users, 'signup_form');

        self::assertSame([['email' => 'ada@example.com'], ['email' => 'grace@example.com']], json_decode($this->lastRaw()[2], true)['contacts']);
    }

    public function testBatchSendsAnEmptyListAsAnArray(): void
    {
        $this->client([['created' => 0, 'updated' => 0, 'errors' => []]])->contacts->batch([]);

        self::assertSame('{"contacts":[]}', $this->lastRaw()[2]);
    }

    public function testBatchReturnsRowsLeftOut(): void
    {
        $answer = ['created' => 1, 'updated' => 0, 'errors' => [['index' => 1, 'message' => '`email` must be a valid email address']]];
        $result = $this->client([$answer])->contacts->batch([['email' => 'a@example.com'], ['email' => 'x']], 'signup_form');

        self::assertSame($answer, $result);
    }

    public function testBatch422WithRowErrorsIsReturnedAsAResult(): void
    {
        $rows = [['index' => 0, 'message' => '`email` must be a valid email address']];
        $client = $this->client([GroundmailError::fromResponse(422, ['error' => [
            'message' => 'No contact was valid',
            'code' => 'validation_error',
            'details' => ['errors' => $rows],
        ]])]);

        self::assertSame(['created' => 0, 'updated' => 0, 'errors' => $rows], $client->contacts->batch([['email' => 'nope']], 'signup_form'));
    }

    public function testBatch422WithoutRowErrorsThrows(): void
    {
        $client = $this->client([GroundmailError::fromResponse(422, ['error' => ['message' => 'Unprocessable', 'code' => 'validation_error']])]);

        $this->expectException(GroundmailError::class);
        $this->expectExceptionCode(422);
        $client->contacts->batch([['email' => 'nope']], 'signup_form');
    }

    /** Like the Python SDK, more than 1,000 rows go to the API, which refuses them with a 400. */
    public function testBatchOverAThousandRowsIsLeftToTheApi(): void
    {
        $rows = array_map(static fn (int $i) => ['email' => "user{$i}@example.com"], range(1, 1001));
        $client = $this->client([GroundmailError::fromResponse(400, ['error' => [
            'message' => 'More than 1,000 contacts',
            'code' => 'validation_error',
        ]])]);

        try {
            $client->contacts->batch($rows, 'signup_form');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(400, $error->status);
            self::assertSame('validation_error', $error->errorCode);
        }
        self::assertCount(1001, json_decode($this->lastRaw()[2], true)['contacts']);
    }

    /** @return iterable<string, array{mixed}> */
    public static function notAList(): iterable
    {
        yield 'one contact' => [['email' => 'ada@example.com']];
        yield 'rows keyed by name' => [['ada' => ['email' => 'ada@example.com']]];
        yield 'a string' => ['ada@example.com'];
        yield 'null' => [null];
    }

    #[\PHPUnit\Framework\Attributes\DataProvider('notAList')]
    public function testBatchRefusesAnythingButAList(mixed $contacts): void
    {
        $client = $this->client();

        try {
            $client->contacts->batch($contacts, 'signup_form');
            self::fail('Expected an InvalidArgumentException');
        } catch (\InvalidArgumentException $error) {
            self::assertStringContainsString('list of contacts', $error->getMessage());
        }
        self::assertSame([], $this->sent);
    }

    // ---------- Imports ----------

    public function testImportSendsTheCsvStringAsTextCsv(): void
    {
        $csv = "email,first_name,plan\nada@example.com,Ada,pro\nyuki@example.com,雪,team\n";
        $import = $this->client([['import' => ['id' => 'imp_1', 'status' => 'queued']]])->contacts->imports->create($csv, 'signup_form');

        self::assertSame(['id' => 'imp_1', 'status' => 'queued'], $import);
        self::assertSame(['POST', '/contacts/imports?consent_source=signup_form', $csv, 'text/csv'], $this->lastRaw());
    }

    public function testImportReadsAStreamAndSendsListAndFilename(): void
    {
        $csv = "email\r\nada@example.com\r\n";
        $stream = fopen('php://memory', 'w+b');
        fwrite($stream, $csv);
        rewind($stream);

        $import = $this->client([['import' => ['id' => 'imp_1']]])->contacts->imports->create($stream, 'trade show', list: 'news/letter', filename: 'users 2026.csv');
        fclose($stream);

        self::assertSame(['id' => 'imp_1'], $import);
        self::assertSame(
            ['POST', '/contacts/imports?consent_source=trade%20show&list=news%2Fletter&filename=users%202026.csv', $csv, 'text/csv'],
            $this->lastRaw(),
        );
    }

    public function testImportRefusesSomethingThatIsNotACsv(): void
    {
        $client = $this->client();

        $this->expectException(\InvalidArgumentException::class);
        $client->contacts->imports->create(['email' => 'ada@example.com'], 'signup_form');
    }

    public function testImportGetListAndCancel(): void
    {
        $client = $this->client([['import' => ['id' => self::ID, 'status' => 'running']]]);

        self::assertSame(['id' => self::ID, 'status' => 'running'], $client->contacts->imports->get(self::ID));
        self::assertSame(['GET', '/contacts/imports/'.self::ENCODED, null], $this->last());

        self::assertSame(['id' => self::ID, 'status' => 'running'], $client->contacts->imports->cancel(self::ID));
        self::assertSame(['POST', '/contacts/imports/'.self::ENCODED.'/cancel', null], $this->last());

        $client = $this->client([['data' => [], 'next_cursor' => null]]);
        self::assertSame(['data' => [], 'next_cursor' => null], $client->contacts->imports->list());
        self::assertSame(['GET', '/contacts/imports', null], $this->last());
        $client->contacts->imports->list(limit: 10, cursor: 'c_2');
        self::assertSame(['GET', '/contacts/imports?limit=10&cursor=c_2', null], $this->last());
    }

    public function testRawRequestsCarryTheKeyAndUserAgent(): void
    {
        $this->client([['import' => ['id' => 'imp_1']]])->contacts->imports->create("email\n", 'signup_form');

        $headers = $this->sent[0]['headers'];
        self::assertSame('Bearer gm_test_key', $headers['Authorization']);
        self::assertStringStartsWith('groundmail-php/0.13.0 ', $headers['User-Agent']);
    }

    // ---------- Contract: every /contacts and /lists operation has a PHP method ----------

    private const OPENAPI = __DIR__.'/../../../openapi/groundmail.yaml';

    /** operationId => the PHP method that covers it, as a property path from the client. */
    private const OPERATION_METHODS = [
        'listContacts' => 'contacts.list',
        'createContact' => 'contacts.create',
        'batchContacts' => 'contacts.batch',
        'getContact' => 'contacts.get',
        'updateContact' => 'contacts.update',
        'deleteContact' => 'contacts.remove',
        'listContactImports' => 'contacts.imports.list',
        'createContactImport' => 'contacts.imports.create',
        'getContactImport' => 'contacts.imports.get',
        'cancelContactImport' => 'contacts.imports.cancel',
        'listLists' => 'lists.list',
        'createList' => 'lists.create',
        'getList' => 'lists.get',
        'updateList' => 'lists.update',
        'deleteList' => 'lists.remove',
        'listListContacts' => 'lists.listContacts',
        'addListContacts' => 'lists.addContacts',
        'removeListContact' => 'lists.removeContact',
    ];

    /** @return list<string> operationIds of every operation under a `/contacts*` or `/lists*` path */
    private static function contactOperations(string $yaml): array
    {
        $operations = [];
        $inContacts = false;
        foreach (preg_split('/\R/', $yaml) ?: [] as $line) {
            if (preg_match('/^  (\/\S*):\s*$/', $line, $path) === 1) {
                $inContacts = preg_match('#^/(contacts|lists)(/|$)#', $path[1]) === 1;
                continue;
            }
            if (preg_match('/^\S/', $line) === 1) {
                $inContacts = false;
                continue;
            }
            if ($inContacts && preg_match("/^      operationId:\\s*'?([A-Za-z0-9_]+)'?\\s*$/", $line, $operation) === 1) {
                $operations[] = $operation[1];
            }
        }

        return $operations;
    }

    private static function resolves(Client $client, string $target): bool
    {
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

    public function testEveryContactAndListOperationHasAPhpMethod(): void
    {
        if (!is_file(self::OPENAPI)) {
            self::markTestSkipped('the API contract lives in the monorepo, next to this package');
        }
        $operations = self::contactOperations((string) file_get_contents(self::OPENAPI));
        self::assertCount(18, self::OPERATION_METHODS);

        $missing = array_values(array_diff($operations, array_keys(self::OPERATION_METHODS)));
        self::assertSame([], $missing, '/contacts and /lists operations with no PHP method');

        $client = $this->client();
        $unresolved = array_filter(self::OPERATION_METHODS, static fn (string $target) => !self::resolves($client, $target));
        self::assertSame([], $unresolved, 'mapped to methods that do not exist');

        $stale = array_values(array_diff(array_keys(self::OPERATION_METHODS), $operations));
        self::assertSame([], $stale, 'mapped operations no longer in the API contract');
    }

    public function testTheContractParserFindsOnlyContactAndListOperations(): void
    {
        $yaml = "paths:\n  /lists/{id}/export:\n    post:\n      operationId: exportList\n  /listings:\n    get:\n      operationId: listListings\n  /emails:\n    get:\n      operationId: listEmails\n";

        self::assertSame(['exportList'], self::contactOperations($yaml));
    }
}
