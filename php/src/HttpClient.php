<?php

declare(strict_types=1);

namespace Groundmail;

final class HttpClient
{
    public const DEFAULT_API_BASE_URL = 'https://api.groundmail.dev';
    public const VERSION = '0.14.0';

    /** False only for the keyless client `unauthenticated()` builds: no Authorization header is sent. */
    private bool $sendsApiKey = true;

    /**
     * `$transport` replaces the HTTP call (for tests): it gets the method, path, JSON body
     * and headers, and returns the decoded JSON response. Calls with options (a
     * per-request `timeout`, or `raw` for downloads) pass them as a fifth argument; a
     * `raw` call returns `['content' => <bytes>, 'headers' => [<name> => <value>]]`.
     * A call with a body that isn't a PHP array (a CSV upload, JSON encoded a particular
     * way) passes `null` as the JSON body and the exact bytes as the `body` option.
     *
     * @param callable(string, string, ?array<string, mixed>, array<string, string>): array<string, mixed>|null $transport
     */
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
     * A client that sends no API key, for the few endpoints that take none (creating an
     * instant mailbox).
     */
    public static function unauthenticated(string $baseUrl = self::DEFAULT_API_BASE_URL, mixed $transport = null): self
    {
        $client = new self('gm_unauthenticated', $baseUrl, $transport);
        $client->sendsApiKey = false;

        return $client;
    }

    /**
     * Sends a JSON request and returns the decoded JSON body (`[]` when empty).
     *
     * `$timeout` is the read timeout in seconds for this request only; left out, PHP's
     * `default_socket_timeout` applies, as before.
     *
     * @param array<string, mixed>|null $body
     * @param array<string, string> $headers
     *
     * @return array<string, mixed>
     */
    public function request(string $method, string $path, ?array $body = null, array $headers = [], ?float $timeout = null): array
    {
        $requestHeaders = $this->headers($headers);

        if ($this->transport !== null) {
            // Only pass options when there are any, so transports see exactly what they did before.
            return $timeout === null
                ? ($this->transport)($method, $path, $body, $requestHeaders)
                : ($this->transport)($method, $path, $body, $requestHeaders, ['timeout' => $timeout]);
        }

        // An empty PHP array would encode as `[]`, which the API refuses as a body: every
        // body it takes is an object (e.g. `mailboxes->create()` with no params).
        $payload = match (true) {
            $body === null => null,
            $body === [] => '{}',
            default => json_encode($body, JSON_THROW_ON_ERROR),
        };
        [$status, $raw] = $this->exchange($method, $path, $payload, $requestHeaders, $timeout);

        return self::jsonOrError($status, $raw);
    }

    /**
     * Sends `$body` byte for byte with `$contentType`, and returns the decoded JSON
     * response (`[]` when empty). For bodies that aren't a PHP array, such as a CSV file,
     * or JSON already encoded a particular way. Auth, headers and error mapping are the
     * same as `request()`.
     *
     * @param array<string, string> $headers
     *
     * @return array<string, mixed>
     */
    public function requestRaw(string $method, string $path, string $body, string $contentType, array $headers = [], ?float $timeout = null): array
    {
        $requestHeaders = $this->headers(['Content-Type' => $contentType] + $headers);

        if ($this->transport !== null) {
            $options = ['body' => $body] + ($timeout === null ? [] : ['timeout' => $timeout]);

            return ($this->transport)($method, $path, null, $requestHeaders, $options);
        }

        [$status, $raw] = $this->exchange($method, $path, $body, $requestHeaders, $timeout);

        return self::jsonOrError($status, $raw);
    }

    /**
     * Sends a request and returns the body as raw bytes, never decoded, with the content
     * type and the filename from `Content-Disposition`. For downloads, where the bytes may
     * be any file. Auth, headers and error mapping are the same as `request()`.
     *
     * @param array<string, string> $headers
     */
    public function requestBytes(string $method, string $path, array $headers = [], ?float $timeout = null): RawResponse
    {
        $requestHeaders = $this->headers($headers);

        if ($this->transport !== null) {
            $options = ['raw' => true] + ($timeout === null ? [] : ['timeout' => $timeout]);
            $response = ($this->transport)($method, $path, null, $requestHeaders, $options);
            if (!is_array($response) || !is_string($response['content'] ?? null)) {
                throw new \UnexpectedValueException("A raw transport call must return ['content' => <bytes>, 'headers' => [...]]");
            }
            $responseHeaders = is_array($response['headers'] ?? null) ? $response['headers'] : [];

            return RawResponse::fromHeaders($response['content'], $responseHeaders);
        }

        [$status, $raw, $responseHeaders] = $this->exchange($method, $path, null, $requestHeaders, $timeout);
        if ($status >= 400) {
            throw GroundmailError::fromResponse($status, self::decodeJson($raw));
        }

        return RawResponse::fromHeaders($raw, $responseHeaders);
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
     * @return array<string, string>
     */
    private function headers(array $headers): array
    {
        $defaults = [
            'Authorization' => 'Bearer '.$this->apiKey,
            'Content-Type' => 'application/json',
            // Tells our SDK from a plain HTTP call.
            'User-Agent' => 'groundmail-php/'.self::VERSION.' php/'.PHP_VERSION,
        ];
        if (!$this->sendsApiKey) {
            unset($defaults['Authorization']);
        }

        return array_merge($defaults, $headers);
    }

    /**
     * Sends one request; returns the status, the raw body and the response headers.
     *
     * @param array<string, string> $headers
     *
     * @return array{int, string, array<string, string>}
     */
    private function exchange(string $method, string $path, ?string $payload, array $headers, ?float $timeout): array
    {
        $options = [
            'method' => $method,
            'header' => implode("\r\n", $this->formatHeaders($headers)),
            'content' => $payload ?? '',
            'ignore_errors' => true,
        ];
        if ($timeout !== null) {
            $options['timeout'] = $timeout;
        }

        $raw = file_get_contents(rtrim($this->baseUrl, '/').$path, false, stream_context_create(['http' => $options]));
        if ($raw === false) {
            throw new \RuntimeException('Request failed');
        }

        $lines = $http_response_header ?? [];

        return [$this->responseStatus($lines), $raw, self::responseHeaders($lines)];
    }

    /**
     * The decoded JSON body, or the `GroundmailError` it describes when the status is 400 or above.
     *
     * @return array<string, mixed>
     */
    private static function jsonOrError(int $status, string $raw): array
    {
        $parsed = self::decodeJson($raw);
        if ($status >= 400) {
            throw GroundmailError::fromResponse($status, $parsed);
        }

        return $parsed;
    }

    /** @return array<string, mixed> */
    private static function decodeJson(string $raw): array
    {
        $parsed = $raw !== '' ? json_decode($raw, true) : [];

        return is_array($parsed) ? $parsed : [];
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

    /**
     * The last response's headers, by name. After a redirect PHP lists every response's
     * headers in order, so each status line starts afresh.
     *
     * @param list<string> $lines
     *
     * @return array<string, string>
     */
    private static function responseHeaders(array $lines): array
    {
        $headers = [];
        foreach ($lines as $line) {
            if (str_starts_with($line, 'HTTP/')) {
                $headers = [];
                continue;
            }
            $colon = strpos($line, ':');
            if ($colon !== false) {
                $headers[trim(substr($line, 0, $colon))] = trim(substr($line, $colon + 1));
            }
        }

        return $headers;
    }
}
