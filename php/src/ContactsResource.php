<?php

declare(strict_types=1);

namespace Groundmail;

/**
 * The people your broadcasts go to. A contact's `status` is read live from your
 * suppressions and opt-outs.
 */
final class ContactsResource
{
    public readonly ContactImportsResource $imports;

    public function __construct(private readonly HttpClient $http)
    {
        $this->imports = new ContactImportsResource($http);
    }

    /**
     * Contacts, newest first, as a page with `data` and `next_cursor`; optionally only
     * the one with `$email` or `$externalId`, or those on `$list` (its id or key).
     *
     * @return array<string, mixed>
     */
    public function list(
        ?int $limit = null,
        ?string $cursor = null,
        ?string $email = null,
        ?string $externalId = null,
        ?string $list = null,
    ): array {
        $query = $this->http->query([
            'limit' => $limit,
            'cursor' => $cursor,
            'email' => $email,
            'external_id' => $externalId,
            'list' => $list,
        ]);

        return $this->http->request('GET', '/contacts'.$query);
    }

    /**
     * Adds a contact, or updates the one with this address, and returns it.
     *
     * `$consentSource` is where this person agreed to get email from you, such as
     * `signup_form`. `$params` takes `first_name`, `last_name`, `external_id`,
     * `attributes` and `consent_at`. Fields you leave out keep their values; `attributes`
     * are merged.
     *
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public function create(string $email, string $consentSource, array $params = []): array
    {
        $body = ['email' => $email, 'consent_source' => $consentSource] + $params;

        return MailboxRequests::unwrap($this->http->request('POST', '/contacts', $body), 'contact');
    }

    /**
     * Adds or updates up to 1,000 contacts in one request.
     *
     * `$contacts` is a list (or any iterable, such as a Laravel collection) of arrays as
     * for `create()`; `$consentSource` fills rows that don't have their own. Returns
     * `created`, `updated` and `errors`: rows that fail come back in `errors` by their
     * index, and the rest still go in. Non-ASCII text is sent as UTF-8, not `\u` escapes,
     * so a full batch stays within the size limit. Over 1,000 rows, the API refuses the
     * request with a `GroundmailError` (400, `validation_error`).
     *
     * @param iterable<array<string, mixed>> $contacts
     * @param array<string, mixed> $params other top-level fields of the request
     *
     * @return array<string, mixed>
     *
     * @throws \InvalidArgumentException when `$contacts` is one contact or not a list
     */
    public function batch(mixed $contacts, ?string $consentSource = null, array $params = []): array
    {
        $body = MailboxRequests::withoutNulls(['consent_source' => $consentSource]) + $params;
        $body['contacts'] = ContactRequests::batchRows($contacts);
        $json = json_encode($body, JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);

        try {
            return $this->http->requestRaw('POST', '/contacts/batch', $json, ContactRequests::JSON_CONTENT_TYPE);
        } catch (GroundmailError $error) {
            $errors = $error->status === ContactRequests::UNPROCESSABLE_STATUS ? ContactRequests::rowErrors($error->details) : null;
            if ($errors === null) {
                throw $error;
            }

            return ['created' => 0, 'updated' => 0, 'errors' => $errors];
        }
    }

    /**
     * One contact, by id.
     *
     * @return array<string, mixed>
     */
    public function get(string $contactId): array
    {
        return MailboxRequests::unwrap($this->http->request('GET', ContactRequests::path('contacts', $contactId)), 'contact');
    }

    /**
     * Changes names, `external_id` or `attributes` and returns the contact.
     *
     * `null` clears a field; `attributes` are merged, and `'attributes' => null` clears
     * them all. The address and consent can't change: remove the contact and add it again.
     *
     * @param array<string, mixed> $params
     *
     * @return array<string, mixed>
     */
    public function update(string $contactId, array $params): array
    {
        return MailboxRequests::unwrap($this->http->request('PATCH', ContactRequests::path('contacts', $contactId), $params), 'contact');
    }

    /**
     * Deletes a contact and takes it off every list. Unsubscribes and bounces stay on record.
     *
     * @return array<string, mixed>
     */
    public function remove(string $contactId): array
    {
        return $this->http->request('DELETE', ContactRequests::path('contacts', $contactId));
    }
}
