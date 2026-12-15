<?php

declare(strict_types=1);

namespace Groundmail;

/** Lists of contacts that broadcasts go to. Name a list by its id or its `key`. */
final class ListsResource
{
    public function __construct(private readonly HttpClient $http)
    {
    }

    /**
     * Lists, newest first, with each list's `contact_count`, as a page with `data` and
     * `next_cursor`.
     *
     * @return array<string, mixed>
     */
    public function list(?int $limit = null, ?string $cursor = null): array
    {
        return $this->http->request('GET', '/lists'.$this->http->query(['limit' => $limit, 'cursor' => $cursor]));
    }

    /**
     * Creates a list and returns it. Its `key`, for code, is made from the name and never
     * changes. A workspace can have at most 1,000 lists.
     *
     * @return array<string, mixed>
     */
    public function create(string $name, ?string $description = null): array
    {
        $body = MailboxRequests::withoutNulls(['name' => $name, 'description' => $description]);

        return MailboxRequests::unwrap($this->http->request('POST', '/lists', $body), 'list');
    }

    /**
     * One list, by id or key.
     *
     * @return array<string, mixed>
     */
    public function get(string $idOrKey): array
    {
        return MailboxRequests::unwrap($this->http->request('GET', ContactRequests::path('lists', $idOrKey)), 'list');
    }

    /**
     * Renames a list or changes its `description`, and returns it. The `key` stays the same.
     *
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public function update(string $idOrKey, array $params): array
    {
        return MailboxRequests::unwrap($this->http->request('PATCH', ContactRequests::path('lists', $idOrKey), $params), 'list');
    }

    /**
     * Deletes a list. Its contacts stay.
     *
     * @return array<string, mixed>
     */
    public function remove(string $idOrKey): array
    {
        return $this->http->request('DELETE', ContactRequests::path('lists', $idOrKey));
    }

    /**
     * A page of the list's contacts, with `data` and `next_cursor`.
     *
     * @return array<string, mixed>
     */
    public function listContacts(string $idOrKey, ?int $limit = null, ?string $cursor = null): array
    {
        $query = $this->http->query(['limit' => $limit, 'cursor' => $cursor]);

        return $this->http->request('GET', ContactRequests::path('lists', $idOrKey, 'contacts').$query);
    }

    /**
     * Adds existing contacts by address or id, up to 1,000 in all.
     *
     * Ones already on the list are skipped. Ones that aren't contacts come back in
     * `not_found`, so a retry is safe. Returns `added` and `not_found`.
     *
     * @param list<string>|null $emails
     * @param list<string>|null $contactIds
     *
     * @return array<string, mixed>
     */
    public function addContacts(string $idOrKey, ?array $emails = null, ?array $contactIds = null): array
    {
        $body = MailboxRequests::withoutNulls(['contact_ids' => $contactIds, 'emails' => $emails]);

        return $this->http->request('POST', ContactRequests::path('lists', $idOrKey, 'contacts'), $body);
    }

    /**
     * Takes a contact off the list. The contact stays.
     *
     * @return array<string, mixed>
     */
    public function removeContact(string $idOrKey, string $contactId): array
    {
        return $this->http->request('DELETE', ContactRequests::path('lists', $idOrKey, 'contacts', $contactId));
    }
}
