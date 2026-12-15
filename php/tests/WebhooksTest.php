<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\Webhooks;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;

final class WebhooksTest extends TestCase
{
    // The shared vector, signed by the Node SDK: every SDK's tests assert these same literals.
    private const SECRET = 'whsec_shared_test_vector';
    private const BODY = '{"type":"email.delivered","created_at":"2026-12-15T12:00:00.000Z","data":{"email_id":"msg_vector_1","to":["ada@example.com"]}}';
    private const TIMESTAMP = 1765800000;
    private const SIGNATURE = '01c682240da9a327af1aa8d1bc9f925a7c6f79106ba0f1bf2f53f2f4a0281a4c';
    private const HEADER = 't='.self::TIMESTAMP.',v1='.self::SIGNATURE;

    public function testSignsTheSharedVector(): void
    {
        self::assertSame(self::SIGNATURE, Webhooks::signPayload(self::SECRET, self::BODY, self::TIMESTAMP));
        self::assertSame(self::HEADER, Webhooks::buildSignatureHeader(self::SECRET, self::BODY, self::TIMESTAMP));
    }

    public function testVerifiesTheSharedVectorAtItsTimestamp(): void
    {
        self::assertTrue(Webhooks::verifySignature(self::SECRET, self::BODY, self::HEADER, now: self::TIMESTAMP));
    }

    public function testAcceptsSpacesAfterCommas(): void
    {
        $header = 't='.self::TIMESTAMP.', v1='.self::SIGNATURE;
        self::assertTrue(Webhooks::verifySignature(self::SECRET, self::BODY, $header, now: self::TIMESTAMP));
    }

    public function testAcceptsUpToTheTolerance(): void
    {
        self::assertTrue(Webhooks::verifySignature(self::SECRET, self::BODY, self::HEADER, now: self::TIMESTAMP + 300));
        self::assertTrue(Webhooks::verifySignature(self::SECRET, self::BODY, self::HEADER, now: self::TIMESTAMP - 300));
        self::assertFalse(Webhooks::verifySignature(self::SECRET, self::BODY, self::HEADER, 10, self::TIMESTAMP + 11));
    }

    /** @return array<string, array{string, string, ?string, int}> */
    public static function rejectedCases(): array
    {
        $t = self::TIMESTAMP;
        $sig = self::SIGNATURE;

        return [
            'tampered body' => [self::SECRET, self::BODY.' ', self::HEADER, $t],
            'wrong secret' => ['whsec_wrong', self::BODY, self::HEADER, $t],
            '301s late' => [self::SECRET, self::BODY, self::HEADER, $t + 301],
            '301s early' => [self::SECRET, self::BODY, self::HEADER, $t - 301],
            'no header' => [self::SECRET, self::BODY, null, $t],
            'empty header' => [self::SECRET, self::BODY, '', $t],
            'malformed header' => [self::SECRET, self::BODY, 'garbage', $t],
            'only separators' => [self::SECRET, self::BODY, ',,,=,', $t],
            'missing t' => [self::SECRET, self::BODY, "v1=$sig", $t],
            'missing v1' => [self::SECRET, self::BODY, "t=$t", $t],
            'non-numeric t' => [self::SECRET, self::BODY, "t=abc,v1=$sig", $t],
            'zero t' => [self::SECRET, self::BODY, "t=0,v1=$sig", 0],
            'short signature' => [self::SECRET, self::BODY, "t=$t,v1=".substr($sig, 0, -2), $t],
            'long signature' => [self::SECRET, self::BODY, "t=$t,v1={$sig}00", $t],
            'non-hex signature' => [self::SECRET, self::BODY, "t=$t,v1=".str_repeat('z', 64), $t],
            'huge t' => [self::SECRET, self::BODY, 't='.str_repeat('9', 10000).",v1=$sig", $t],
        ];
    }

    #[DataProvider('rejectedCases')]
    public function testRejectsWithoutThrowing(string $secret, string $body, ?string $header, int $now): void
    {
        self::assertFalse(Webhooks::verifySignature($secret, $body, $header, now: $now));
    }

    public function testUsesTheRealClockByDefault(): void
    {
        $fresh = Webhooks::buildSignatureHeader(self::SECRET, self::BODY);
        self::assertTrue(Webhooks::verifySignature(self::SECRET, self::BODY, $fresh));
        self::assertFalse(Webhooks::verifySignature(self::SECRET, self::BODY, self::HEADER));
    }

    public function testClientWebhooksVerify(): void
    {
        $client = new Client('gm_test_key', transport: fn (): array => []);
        self::assertTrue($client->webhooks->verify(self::SECRET, self::BODY, self::HEADER, now: self::TIMESTAMP));
        self::assertFalse($client->webhooks->verify(self::SECRET, self::BODY, self::HEADER, now: self::TIMESTAMP + 301));
    }
}
