<?php

declare(strict_types=1);

namespace Groundmail;

/** Builds contact and list paths and bodies the same way for every contact resource. */
final class ContactRequests
{
    public const CSV_CONTENT_TYPE = 'text/csv';
    public const JSON_CONTENT_TYPE = 'application/json';

    /**
     * The API answers a batch with 200 and the rows it left out in `errors`. A 422 that
     * carries per-row errors is returned the same way, so a caller handles one shape.
     */
    public const UNPROCESSABLE_STATUS = 422;

    /**
     * `/a/b/c`, each segment encoded so an id or list key with `/`, `?` or `#` stays one
     * path segment (`news/letter` becomes `news%2Fletter`).
     */
    public static function path(string ...$segments): string
    {
        return '/'.implode('/', array_map(rawurlencode(...), $segments));
    }

    /**
     * The CSV's exact bytes, from a string or by reading a stream resource (such as
     * `fopen('users.csv', 'rb')`) from where it is to the end.
     */
    public static function csvBytes(mixed $csv): string
    {
        if (is_string($csv)) {
            return $csv;
        }
        if (is_resource($csv) && get_resource_type($csv) === 'stream') {
            $content = stream_get_contents($csv);
            if ($content === false) {
                throw new \RuntimeException('Could not read the CSV stream');
            }

            return $content;
        }

        throw new \InvalidArgumentException('csv must be a string or a stream resource (fopen(..., \'rb\'))');
    }

    /**
     * The rows of a batch as a list. Takes a list or any iterable (a Laravel collection,
     * a generator); one contact on its own, or an array keyed by name, is refused.
     *
     * @return list<mixed>
     */
    public static function batchRows(mixed $contacts): array
    {
        if ($contacts instanceof \Traversable) {
            return iterator_to_array($contacts, false);
        }
        if (!is_array($contacts) || !array_is_list($contacts)) {
            throw new \InvalidArgumentException('batch takes a list of contacts; use create() for one');
        }

        return $contacts;
    }

    /**
     * Per-row `errors` from a refused batch's error details, or null when there are none.
     *
     * @return list<mixed>|null
     */
    public static function rowErrors(mixed $details): ?array
    {
        if (is_array($details) && array_is_list($details)) {
            return $details;
        }
        if (is_array($details) && is_array($details['errors'] ?? null) && array_is_list($details['errors'])) {
            return $details['errors'];
        }

        return null;
    }
}
