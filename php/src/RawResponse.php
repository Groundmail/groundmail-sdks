<?php

declare(strict_types=1);

namespace Groundmail;

/** A response body as raw bytes, with its content type and the sender's filename, if given. */
final class RawResponse
{
    // `filename*=UTF-8''…` (RFC 6266), preferred over the plain form because it keeps non-ASCII names.
    private const ENCODED_FILENAME = "/filename\\*=UTF-8''([^;]+)/i";
    private const PLAIN_FILENAME = '/filename="([^"]*)"/i';

    public function __construct(
        public readonly string $content,
        public readonly ?string $contentType,
        public readonly ?string $filename,
    ) {
    }

    /**
     * @param array<array-key, mixed> $headers response headers by name, in any case
     */
    public static function fromHeaders(string $content, array $headers): self
    {
        return new self(
            $content,
            self::header($headers, 'Content-Type'),
            self::filenameFromDisposition(self::header($headers, 'Content-Disposition')),
        );
    }

    /** The filename from a `Content-Disposition` header, preferring the UTF-8 form; null without one. */
    public static function filenameFromDisposition(?string $disposition): ?string
    {
        if ($disposition === null || $disposition === '') {
            return null;
        }
        if (preg_match(self::ENCODED_FILENAME, $disposition, $matches) === 1) {
            $decoded = rawurldecode(trim($matches[1]));
            // An empty pattern with /u matches only valid UTF-8 (no mbstring needed).
            if (preg_match('//u', $decoded) === 1) {
                return $decoded;
            }
            // Not valid UTF-8 once decoded: fall through to the plain form.
        }
        if (preg_match(self::PLAIN_FILENAME, $disposition, $matches) === 1) {
            return $matches[1];
        }

        return null;
    }

    /** @param array<array-key, mixed> $headers */
    private static function header(array $headers, string $name): ?string
    {
        foreach ($headers as $key => $value) {
            if (is_string($key) && strcasecmp($key, $name) === 0 && is_scalar($value)) {
                return (string) $value;
            }
        }

        return null;
    }
}
