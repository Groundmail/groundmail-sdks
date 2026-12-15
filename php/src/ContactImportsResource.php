<?php

declare(strict_types=1);

namespace Groundmail;

/** CSV imports: upload a file, then follow it while rows are added in the background. */
final class ContactImportsResource
{
    public function __construct(private readonly HttpClient $http)
    {
    }

    /**
     * Uploads a UTF-8 CSV (up to 20 MB) and returns the import, `queued`; poll `get()`
     * until it finishes.
     *
     * `$csv` is a string or a stream (`fopen('users.csv', 'rb')`), sent as is. The first
     * row names the columns: `email` is required, and every column other than the
     * standard ones becomes an attribute. `$consentSource` is where these people agreed
     * to get email from you; `$list` (its id or key) also adds every imported contact to
     * that list; `$filename` is shown in the dashboard.
     *
     * @param string|resource $csv
     *
     * @return array<string, mixed>
     */
    public function create(mixed $csv, string $consentSource, ?string $list = null, ?string $filename = null): array
    {
        $query = $this->http->query(['consent_source' => $consentSource, 'list' => $list, 'filename' => $filename]);
        $response = $this->http->requestRaw('POST', '/contacts/imports'.$query, ContactRequests::csvBytes($csv), ContactRequests::CSV_CONTENT_TYPE);

        return MailboxRequests::unwrap($response, 'import');
    }

    /**
     * An import with its progress: `status`, row counts and the first rows left out.
     *
     * @return array<string, mixed>
     */
    public function get(string $importId): array
    {
        return MailboxRequests::unwrap($this->http->request('GET', ContactRequests::path('contacts', 'imports', $importId)), 'import');
    }

    /**
     * Imports, newest first, as a page with `data` and `next_cursor`. Records are kept
     * for 30 days.
     *
     * @return array<string, mixed>
     */
    public function list(?int $limit = null, ?string $cursor = null): array
    {
        return $this->http->request('GET', '/contacts/imports'.$this->http->query(['limit' => $limit, 'cursor' => $cursor]));
    }

    /**
     * Stops an import and returns it. Contacts already added stay.
     *
     * @return array<string, mixed>
     */
    public function cancel(string $importId): array
    {
        return MailboxRequests::unwrap($this->http->request('POST', ContactRequests::path('contacts', 'imports', $importId, 'cancel')), 'import');
    }
}
