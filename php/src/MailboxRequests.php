<?php

declare(strict_types=1);

namespace Groundmail;

/** Builds mailbox paths and bodies the same way for every mailbox resource. */
final class MailboxRequests
{
    /** What `downloadAttachment` reports when the response names no content type. */
    public const DEFAULT_CONTENT_TYPE = 'application/octet-stream';

    /**
     * `/mailboxes/<mailbox>/...`, each part encoded so an address (`agent+1@x.dev`)
     * stays one path segment.
     */
    public static function path(string $mailbox, string ...$rest): string
    {
        return '/mailboxes/'.implode('/', array_map(rawurlencode(...), [$mailbox, ...$rest]));
    }

    /**
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public static function withoutNulls(array $params): array
    {
        return array_filter($params, static fn ($value) => $value !== null);
    }

    /** An ISO 8601 time for the API, from a string or a date. */
    public static function isoTime(string|\DateTimeInterface|null $value): ?string
    {
        if ($value instanceof \DateTimeInterface) {
            return $value->format(\DateTimeInterface::RFC3339_EXTENDED);
        }

        return $value === null || $value === '' ? null : $value;
    }

    /**
     * Takes the idempotency key from the argument, or else from `idempotency_key` /
     * `idempotencyKey` in the params (as `emails->send` does), and keeps it out of the body.
     *
     * @param array<string, mixed> $params
     *
     * @return array{array<string, mixed>, array<string, string>} the body and the headers
     */
    public static function bodyAndIdempotencyHeaders(array $params, ?string $idempotencyKey): array
    {
        $key = $idempotencyKey ?? $params['idempotency_key'] ?? $params['idempotencyKey'] ?? null;
        unset($params['idempotency_key'], $params['idempotencyKey']);
        $headers = $key === null || $key === '' ? [] : ['Idempotency-Key' => (string) $key];

        return [self::withoutNulls($params), $headers];
    }

    /**
     * The one object a mailbox response wraps (`mailbox`, `message`, `thread`, `usage`).
     *
     * @param array<string, mixed> $response
     *
     * @return array<string, mixed>
     */
    public static function unwrap(array $response, string $key): array
    {
        $value = $response[$key] ?? null;
        if (!is_array($value)) {
            throw new \UnexpectedValueException("The response has no {$key}");
        }

        return $value;
    }
}
