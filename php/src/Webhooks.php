<?php

declare(strict_types=1);

namespace Groundmail;

/**
 * Verify the `Groundmail-Signature` header on webhook requests (and sign payloads for tests).
 *
 * The header is `t=<unix seconds>,v1=<hex>`, where `v1` is the hex HMAC-SHA256 of
 * `"{t}.{raw body}"` keyed with the endpoint's signing secret.
 */
final class Webhooks
{
    /** How far the header's timestamp may be from now, either way, before a request counts as a replay. */
    public const DEFAULT_TOLERANCE = 300;

    /** 15 digits covers any real unix time and fits an int. */
    private const TIMESTAMP_PATTERN = '/\A[0-9]{1,15}\z/';

    /** 64 hex characters: a SHA-256 digest. */
    private const SIGNATURE_PATTERN = '/\A[0-9a-fA-F]{64}\z/';

    /** Returns the hex `v1` signature for `$payload` at `$timestamp` (unix seconds). */
    public static function signPayload(string $secret, string $payload, int $timestamp): string
    {
        return hash_hmac('sha256', $timestamp.'.'.$payload, $secret);
    }

    /** Returns a `Groundmail-Signature` header value, for testing your own receiver. `$timestamp` defaults to now. */
    public static function buildSignatureHeader(string $secret, string $payload, ?int $timestamp = null): string
    {
        $timestamp ??= time();

        return 't='.$timestamp.',v1='.self::signPayload($secret, $payload, $timestamp);
    }

    /**
     * Checks a `Groundmail-Signature` header against the raw request body
     * (`$request->getContent()` in Laravel), not decoded and re-encoded JSON.
     *
     * Returns false, never throws, for a missing or malformed header, a timestamp more
     * than `$tolerance` seconds from `$now` (default: the current time) in either
     * direction, or a signature that doesn't match.
     */
    public static function verifySignature(
        string $secret,
        string $payload,
        ?string $header,
        int $tolerance = self::DEFAULT_TOLERANCE,
        ?int $now = null,
    ): bool {
        if ($header === null || $header === '') {
            return false;
        }

        $parts = [];
        foreach (explode(',', $header) as $part) {
            $pair = explode('=', trim($part), 2);
            if (count($pair) === 2) {
                $parts[$pair[0]] = $pair[1];
            }
        }
        $rawTimestamp = $parts['t'] ?? '';
        $signature = $parts['v1'] ?? '';
        if (preg_match(self::TIMESTAMP_PATTERN, $rawTimestamp) !== 1 || preg_match(self::SIGNATURE_PATTERN, $signature) !== 1) {
            return false;
        }

        $timestamp = (int) $rawTimestamp;
        if ($timestamp === 0) {
            return false;
        }
        $current = $now ?? time();
        if (abs($current - $timestamp) > $tolerance) {
            return false;
        }

        return hash_equals(self::signPayload($secret, $payload, $timestamp), $signature);
    }
}
