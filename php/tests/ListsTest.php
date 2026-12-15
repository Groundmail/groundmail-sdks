<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\GroundmailError;
use PHPUnit\Framework\TestCase;

final class ListsTest extends TestCase
{
    // `/`, `?` and `#` must be encoded so the key stays one path segment.
    private const KEY = 'news/letter?x#y';
    private const ENCODED = 'news%2Fletter%3Fx%23y';

    /** @var list<array{method: string, path: string, body: ?array<string, mixed>}> */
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

        return new Client('gm_test_key', transport: function (string $method, string $path, ?array $body) use (&$responses): array {
            $this->sent[] = ['method' => $method, 'path' => $path, 'body' => $body];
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

    public function testList(): void
    {
        $client = $this->client([['data' => [['id' => 'lst_1', 'contact_count' => 2]], 'next_cursor' => null]]);

        self::assertSame([['id' => 'lst_1', 'contact_count' => 2]], $client->lists->list()['data']);
        self::assertSame(['GET', '/lists', null], $this->last());

        $client->lists->list(limit: 5, cursor: 'c_1');
        self::assertSame(['GET', '/lists?limit=5&cursor=c_1', null], $this->last());
    }

    public function testCreateReturnsTheList(): void
    {
        $client = $this->client([['list' => ['id' => 'lst_1', 'key' => 'beta-users']]]);

        self::assertSame(['id' => 'lst_1', 'key' => 'beta-users'], $client->lists->create('Beta users'));
        self::assertSame(['POST', '/lists', ['name' => 'Beta users']], $this->last());

        $client->lists->create('Beta users', 'People trying new features');
        self::assertSame(['POST', '/lists', ['name' => 'Beta users', 'description' => 'People trying new features']], $this->last());
    }

    public function testGetUpdateAndRemoveEncodeTheKey(): void
    {
        $client = $this->client([['list' => ['id' => 'lst_1']]]);

        self::assertSame(['id' => 'lst_1'], $client->lists->get(self::KEY));
        self::assertSame(['GET', '/lists/'.self::ENCODED, null], $this->last());

        self::assertSame(['id' => 'lst_1'], $client->lists->update(self::KEY, ['name' => 'Newsletter', 'description' => null]));
        self::assertSame(['PATCH', '/lists/'.self::ENCODED, ['name' => 'Newsletter', 'description' => null]], $this->last());

        $client = $this->client([['deleted' => true]]);
        self::assertSame(['deleted' => true], $client->lists->remove(self::KEY));
        self::assertSame(['DELETE', '/lists/'.self::ENCODED, null], $this->last());
    }

    public function testListContacts(): void
    {
        $client = $this->client([['data' => [], 'next_cursor' => null]]);

        self::assertSame(['data' => [], 'next_cursor' => null], $client->lists->listContacts(self::KEY));
        self::assertSame(['GET', '/lists/'.self::ENCODED.'/contacts', null], $this->last());

        $client->lists->listContacts(self::KEY, limit: 100, cursor: 'c_1');
        self::assertSame(['GET', '/lists/'.self::ENCODED.'/contacts?limit=100&cursor=c_1', null], $this->last());
    }

    public function testAddContactsByEmailOrId(): void
    {
        $answer = ['added' => 1, 'not_found' => ['grace@example.com']];
        $client = $this->client([$answer]);

        self::assertSame($answer, $client->lists->addContacts(self::KEY, emails: ['ada@example.com', 'grace@example.com']));
        self::assertSame(['POST', '/lists/'.self::ENCODED.'/contacts', ['emails' => ['ada@example.com', 'grace@example.com']]], $this->last());

        $client->lists->addContacts(self::KEY, contactIds: ['con_1']);
        self::assertSame(['contact_ids' => ['con_1']], $this->last()[2]);

        $client->lists->addContacts(self::KEY, ['ada@example.com'], ['con_1']);
        self::assertSame(['contact_ids' => ['con_1'], 'emails' => ['ada@example.com']], $this->last()[2]);
    }

    public function testAddContactsSendsAnEmptyListForTheApiToJudge(): void
    {
        $client = $this->client([['added' => 0, 'not_found' => []]]);

        $client->lists->addContacts('newsletter', emails: []);
        self::assertSame(['emails' => []], $this->last()[2]);

        $client->lists->addContacts('newsletter', contactIds: []);
        self::assertSame(['contact_ids' => []], $this->last()[2]);
    }

    public function testRemoveContactEncodesBothSegments(): void
    {
        $client = $this->client([['removed' => true]]);

        self::assertSame(['removed' => true], $client->lists->removeContact(self::KEY, 'con_1/2'));
        self::assertSame(['DELETE', '/lists/'.self::ENCODED.'/contacts/con_1%2F2', null], $this->last());
    }

    public function testAnUnknownListThrowsNotFound(): void
    {
        $client = $this->client([GroundmailError::fromResponse(404, ['error' => ['message' => 'List not found', 'code' => 'not_found']])]);

        try {
            $client->lists->addContacts('missing', emails: ['ada@example.com']);
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
        }
    }
}
