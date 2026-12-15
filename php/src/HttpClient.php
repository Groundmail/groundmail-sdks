<?php

declare(strict_types=1);

namespace Groundmail;

final class HttpClient
{
    public const DEFAULT_API_BASE_URL = 'https://api.groundmail.dev';
    public const VERSION = '0.9.0';

    /** @param callable(string, string, ?array<string, mixed>, array<string, string>): array<string, mixed>|null $transport */
    public function __construct(
        private readonly string $apiKey,
        private readonly string $baseUrl = self::DEFAULT_API_BASE_URL,
        private readonly mixed $transport = null,
    ) {
        if (!str_starts_with($apiKey, 'gm_')) {
            throw new \InvalidArgumentException('Groundmail API key must start with gm_');
        }
    }

    /**
     * @param array<string, mixed>|null $body
     * @param array<string, string> $headers
     *
     * @return array<string, mixed>
     */
    public function request(string $method, string $path, ?array $body = null, array $headers = []): array
    {
        $requestHeaders = array_merge([
            'Authorization' => 'Bearer '.$this->apiKey,
            'Content-Type' => 'application/json',
            // Tells our SDK from a plain HTTP call.
            'User-Agent' => 'groundmail-php/'.self::VERSION.' php/'.PHP_VERSION,
        ], $headers);

        if ($this->transport !== null) {
            return ($this->transport)($method, $path, $body, $requestHeaders);
        }

        $url = rtrim($this->baseUrl, '/').$path;
        $payload = $body !== null ? json_encode($body, JSON_THROW_ON_ERROR) : null;

        $formattedHeaders = $this->formatHeaders($requestHeaders);

        $context = stream_context_create([
            'http' => [
                'method' => $method,
                'header' => implode("\r\n", $formattedHeaders),
                'content' => $payload ?? '',
                'ignore_errors' => true,
            ],
        ]);

        $raw = file_get_contents($url, false, $context);
        if ($raw === false) {
            throw new \RuntimeException('Request failed');
        }

        $status = $this->responseStatus($http_response_header ?? []);
        $parsed = $raw !== '' ? json_decode($raw, true) : [];

        if (!is_array($parsed)) {
            $parsed = [];
        }

        if ($status >= 400) {
            throw GroundmailError::fromResponse($status, $parsed);
        }

        return $parsed;
    }

    /**
     * Builds `?a=1&b=2`, skipping nulls. A list repeats its key (`tag=a&tag=b`, no
     * `[0]` brackets, which the API would read as another parameter), a bool is sent
     * as `true`/`false`, and values are RFC 3986 encoded so `+` becomes `%2B`.
     *
     * @param array<string, mixed> $params
     */
    public function query(array $params): string
    {
        $pairs = [];
        foreach ($params as $key => $value) {
            foreach (is_array($value) ? $value : [$value] as $item) {
                if ($item === null) {
                    continue;
                }
                $pairs[] = rawurlencode((string) $key).'='.rawurlencode(self::queryValue($item));
            }
        }

        return $pairs === [] ? '' : '?'.implode('&', $pairs);
    }

    private static function queryValue(mixed $value): string
    {
        if (is_bool($value)) {
            return $value ? 'true' : 'false';
        }
        if (!is_scalar($value) && !$value instanceof \Stringable) {
            throw new \InvalidArgumentException('Query values must be scalars');
        }

        return (string) $value;
    }

    /**
     * @param array<string, string> $headers
     *
     * @return list<string>
     */
    private function formatHeaders(array $headers): array
    {
        $formatted = [];
        foreach ($headers as $key => $value) {
            $formatted[] = "{$key}: {$value}";
        }

        return $formatted;
    }

    /**
     * @param list<string> $headers
     */
    private function responseStatus(array $headers): int
    {
        foreach ($headers as $header) {
            if (preg_match('/^HTTP\/\d\.\d\s+(\d+)/', $header, $matches) === 1) {
                return (int) $matches[1];
            }
        }

        return 200;
    }
}
