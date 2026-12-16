<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\GroundmailError;
use Groundmail\WebhookDeliveriesResource;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;

final class WebhookDeliveriesTest extends TestCase
{
    // Ids go into the path: `/` and a space must stay inside one segment.
    private const WEBHOOK = 'wh/1';
    private const ENCODED_WEBHOOK = 'wh%2F1';
    private const DELIVERY = 'del/9 x';
    private const ENCODED_DELIVERY = 'del%2F9%20x';

    /** @var list<array{method: string, path: string, body: ?array<string, mixed>, headers: array<string, string>}> */
    private array $sent = [];

    /**
     * A client whose transport records each call and answers with `$response`
     * (an array to return, or a Throwable to throw).
     *
     * @param array<string, mixed>|\Throwable $response
     */
    private function client(array|\Throwable $response = []): Client
    {
        $this->sent = [];

        return new Client('gm_test_key', transport: function (string $method, string $path, ?array $body, array $headers) use ($response): array {
            $this->sent[] = ['method' => $method, 'path' => $path, 'body' => $body, 'headers' => $headers];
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

    public function testClientHasWebhookDeliveries(): void
    {
        self::assertInstanceOf(WebhookDeliveriesResource::class, $this->client()->webhooks->deliveries);
    }

    public function testRotateSecretPostsAndReturnsWebhookAndSecret(): void
    {
        $response = ['webhook' => ['id' => 'wh_1', 'url' => 'https://example.com/hook'], 'secret' => 'whsec_new'];
        $result = $this->client($response)->webhooks->rotateSecret(self::WEBHOOK);

        self::assertSame(['POST', '/webhooks/'.self::ENCODED_WEBHOOK.'/secret', null], $this->last());
        self::assertSame('Bearer gm_test_key', $this->sent[0]['headers']['Authorization']);
        self::assertSame(['id' => 'wh_1', 'url' => 'https://example.com/hook'], $result['webhook']);
        self::assertSame('whsec_new', $result['secret']);
    }

    public function testListSendsEveryFilter(): void
    {
        $page = ['deliveries' => [['id' => 'del_1', 'status' => 'failed']], 'has_more' => true, 'next_cursor' => 'cur_2'];
        $result = $this->client($page)->webhooks->deliveries->list(
            self::WEBHOOK,
            status: 'failed',
            event: 'email.bounced',
            emailId: 'msg_1',
            q: 'ada@example.com',
            test: false,
            limit: 25,
            cursor: 'cur_1',
        );

        self::assertSame([
            'GET',
            '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries'
                .'?limit=25&cursor=cur_1&status=failed&event=email.bounced&email_id=msg_1&q=ada%40example.com&test=false',
            null,
        ], $this->last());
        self::assertSame([['id' => 'del_1', 'status' => 'failed']], $result['deliveries']);
        self::assertSame('cur_2', $result['next_cursor']);
    }

    public function testListSendsTestTrue(): void
    {
        $this->client(['deliveries' => []])->webhooks->deliveries->list(self::WEBHOOK, test: true);

        self::assertSame(['GET', '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries?test=true', null], $this->last());
    }

    public function testListWithoutFiltersSendsNoQueryAndReturnsAnEmptyPage(): void
    {
        $page = ['deliveries' => [], 'has_more' => false, 'next_cursor' => null];
        $result = $this->client($page)->webhooks->deliveries->list(self::WEBHOOK);

        self::assertSame(['GET', '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries', null], $this->last());
        self::assertSame([], $result['deliveries']);
        self::assertNull($result['next_cursor']);
    }

    public function testListSkipsEmptyStringFilters(): void
    {
        $this->client(['deliveries' => []])->webhooks->deliveries->list(self::WEBHOOK, emailId: '', q: '');

        self::assertSame(['GET', '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries', null], $this->last());
    }

    public function testGetEncodesBothIds(): void
    {
        $response = ['delivery' => ['id' => 'del_9', 'attempts' => [['status_code' => 500]]]];
        $result = $this->client($response)->webhooks->deliveries->get(self::WEBHOOK, self::DELIVERY);

        self::assertSame(['GET', '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries/'.self::ENCODED_DELIVERY, null], $this->last());
        self::assertSame($response, $result);
    }

    public function testResendPostsAndReturnsTheNewDelivery(): void
    {
        $response = ['delivery' => ['id' => 'del_10', 'status' => 'pending']];
        $result = $this->client($response)->webhooks->deliveries->resend(self::WEBHOOK, self::DELIVERY);

        self::assertSame(
            ['POST', '/webhooks/'.self::ENCODED_WEBHOOK.'/deliveries/'.self::ENCODED_DELIVERY.'/resend', null],
            $this->last(),
        );
        self::assertSame($response, $result);
    }

    /** @return array<string, array{\Closure(Client): mixed}> */
    public static function calls(): array
    {
        return [
            'rotateSecret' => [static fn (Client $c) => $c->webhooks->rotateSecret(self::WEBHOOK)],
            'list' => [static fn (Client $c) => $c->webhooks->deliveries->list(self::WEBHOOK)],
            'get' => [static fn (Client $c) => $c->webhooks->deliveries->get(self::WEBHOOK, self::DELIVERY)],
            'resend' => [static fn (Client $c) => $c->webhooks->deliveries->resend(self::WEBHOOK, self::DELIVERY)],
        ];
    }

    #[DataProvider('calls')]
    public function testNotFoundThrowsGroundmailError(\Closure $call): void
    {
        $client = $this->client(GroundmailError::fromResponse(404, ['error' => ['message' => 'Delivery not found', 'code' => 'not_found']]));

        try {
            $call($client);
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
            self::assertSame('Delivery not found', $error->getMessage());
        }
    }
}
