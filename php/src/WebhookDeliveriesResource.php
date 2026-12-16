<?php

declare(strict_types=1);

namespace Groundmail;

/** The delivery log of one webhook endpoint: every event sent to it, kept 30 days. */
final class WebhookDeliveriesResource
{
    public function __construct(private readonly HttpClient $http)
    {
    }

    /**
     * A page of deliveries, newest first, with `deliveries`, `has_more` and `next_cursor`.
     * Filters combine with AND: `$status` (e.g. `failed`), `$event` (e.g. `email.bounced`),
     * `$emailId`, `$q` (an exact email id or part of a recipient address) and `$test`
     * (`false` leaves out test events). Filters left as null are not sent.
     *
     * @return array<string, mixed>
     */
    public function list(
        string $webhookId,
        ?string $status = null,
        ?string $event = null,
        ?string $emailId = null,
        ?string $q = null,
        ?bool $test = null,
        ?int $limit = null,
        ?string $cursor = null,
    ): array {
        return $this->http->request('GET', self::path($webhookId, 'deliveries').$this->http->query([
            'limit' => $limit,
            'cursor' => $cursor,
            'status' => $status,
            'event' => $event,
            'email_id' => $emailId === '' ? null : $emailId,
            'q' => $q === '' ? null : $q,
            'test' => $test,
        ]));
    }

    /**
     * One delivery (`delivery`) with every attempt, the payload sent and what your server replied.
     *
     * @return array<string, mixed>
     */
    public function get(string $webhookId, string $deliveryId): array
    {
        return $this->http->request('GET', self::path($webhookId, 'deliveries', $deliveryId));
    }

    /**
     * Sends the same payload again as a new delivery, signed afresh, and returns the new
     * `delivery`. The original delivery is unchanged.
     *
     * @return array<string, mixed>
     */
    public function resend(string $webhookId, string $deliveryId): array
    {
        return $this->http->request('POST', self::path($webhookId, 'deliveries', $deliveryId, 'resend'));
    }

    /** `/webhooks/<id>/...`, each part encoded so an id like `wh/1` stays one segment (`wh%2F1`). */
    public static function path(string $webhookId, string ...$rest): string
    {
        return '/webhooks/'.implode('/', array_map('rawurlencode', [$webhookId, ...$rest]));
    }
}
