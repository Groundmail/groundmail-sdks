# frozen_string_literal: true

require "json"
require "uri"

module Groundmail
  # Paths and bodies shared by the contact and list resources.
  module ContactPaths
    CSV_CONTENT_TYPE = "text/csv"
    JSON_CONTENT_TYPE = "application/json"
    # The API answers a batch with 200 and the rows it left out in "errors". A 422
    # that carries per-row errors is returned the same way, so a caller handles one shape.
    UNPROCESSABLE_STATUS = 422

    private

    # "/a/b/c", each segment encoded so a list key or id with "/", "?" or "#", or an
    # address with "+" and "@", stays one segment.
    def path(*segments)
      "/#{segments.map { |part| URI.encode_www_form_component(part.to_s).gsub("+", "%20") }.join("/")}"
    end

    # The body as the API's field names (String keys). nil values are kept: on an
    # update they clear the field.
    def string_keys(params)
      params.transform_keys(&:to_s)
    end
  end

  # CSV imports: upload a file, then follow it while rows are added in the background.
  class ContactImportsResource
    include ContactPaths

    def initialize(http)
      @http = http
    end

    # Uploads a UTF-8 CSV (up to 20 MB) and returns the import, "queued"; poll get
    # until it finishes.
    #
    # csv is a String or an IO opened for reading (File.open("users.csv", "rb")),
    # sent as is with Content-Type text/csv. The first row names the columns: email
    # is required, and every column other than the standard ones becomes an
    # attribute. consent_source: is where these people agreed to get email from you;
    # list: (its id or key) also adds every imported contact to that list;
    # filename: is shown in the dashboard.
    def create(csv, consent_source:, list: nil, filename: nil)
      query = @http.query({ "consent_source" => consent_source, "list" => list, "filename" => filename })
      result = @http.request_raw(
        "POST", "/contacts/imports#{query}", data: csv_data(csv), content_type: CSV_CONTENT_TYPE
      )
      result["import"]
    end

    # An import with its progress: status, row counts and the first rows left out.
    def get(import_id)
      @http.request("GET", path("contacts", "imports", import_id))["import"]
    end

    # Imports, newest first. Records are kept for 30 days.
    def list(limit: nil, cursor: nil)
      @http.request("GET", "/contacts/imports#{@http.query({ "limit" => limit, "cursor" => cursor })}")
    end

    # Stops an import and returns it. Contacts already added stay.
    def cancel(import_id)
      @http.request("POST", path("contacts", "imports", import_id, "cancel"))["import"]
    end

    private

    # The CSV's bytes: a String as it is (re-encoded to UTF-8 when it is text in
    # another encoding), or what an IO reads.
    def csv_data(csv)
      csv = csv.read if !csv.is_a?(String) && csv.respond_to?(:read)
      raise ArgumentError, "csv must be a String or an IO opened for reading" unless csv.is_a?(String)
      return csv if [Encoding::UTF_8, Encoding::BINARY, Encoding::US_ASCII].include?(csv.encoding)

      csv.encode(Encoding::UTF_8)
    end
  end

  # The people your broadcasts go to. A contact's "status" is read live from your
  # suppressions and opt-outs.
  class ContactsResource
    include ContactPaths

    attr_reader :imports

    def initialize(http)
      @http = http
      @imports = ContactImportsResource.new(http)
    end

    # Contacts, newest first, optionally by email:, external_id: or list: (its id or key).
    def list(limit: nil, cursor: nil, email: nil, external_id: nil, list: nil)
      params = { "limit" => limit, "cursor" => cursor, "email" => email, "external_id" => external_id, "list" => list }
      @http.request("GET", "/contacts#{@http.query(params)}")
    end

    # Adds a contact, or updates the one with this address, and returns it.
    #
    # consent_source: is where this person agreed to get email from you, such as
    # "signup_form". Also takes first_name:, last_name:, external_id:,
    # attributes: and consent_at:. Fields you leave out keep their values; attributes are merged.
    # To put the contact on a list, follow with lists.add_contacts.
    def create(email:, consent_source:, **params)
      body = { "email" => email, "consent_source" => consent_source }.merge(string_keys(params))
      @http.request("POST", "/contacts", body: body)["contact"]
    end

    # Adds or updates up to 1,000 contacts in one request.
    #
    # Each contact is a Hash as for create; a top-level consent_source: fills rows
    # that don't have their own. Returns "created", "updated" and "errors": rows that
    # fail come back in "errors" by their index, and the rest still go in. A 422 that
    # lists per-row errors is returned in the same shape instead of raising.
    # Non-ASCII text is sent as UTF-8, not \u escapes, so a full batch of non-Latin
    # names stays within the 20 MB limit.
    def batch(contacts, **params)
      raise ArgumentError, "batch takes an Array of contacts; use create for one" unless contacts.is_a?(Array)

      data = JSON.generate(string_keys(params).merge("contacts" => contacts), ascii_only: false)
      begin
        @http.request_raw("POST", "/contacts/batch", data: data, content_type: JSON_CONTENT_TYPE)
      rescue Error => e
        errors = e.status == UNPROCESSABLE_STATUS ? row_errors(e.details) : nil
        raise if errors.nil?

        { "created" => 0, "updated" => 0, "errors" => errors }
      end
    end

    # One contact, by id.
    def get(contact_id)
      @http.request("GET", path("contacts", contact_id))["contact"]
    end

    # Changes names, external_id: or attributes: and returns the contact. nil clears
    # a field; attributes are merged, and attributes: nil clears them all. The
    # address and consent can't change: delete the contact and add it again.
    def update(contact_id, **params)
      @http.request("PATCH", path("contacts", contact_id), body: string_keys(params))["contact"]
    end

    # Deletes a contact and takes it off every list. Unsubscribes and bounces stay on record.
    def remove(contact_id)
      @http.request("DELETE", path("contacts", contact_id))
    end

    private

    # Per-row errors from a refused batch's error details, or nil when there are none.
    def row_errors(details)
      return details if details.is_a?(Array)
      return details["errors"] if details.is_a?(Hash) && details["errors"].is_a?(Array)

      nil
    end
  end

  # Lists of contacts that broadcasts go to. Name a list by its id or its key.
  class ListsResource
    include ContactPaths

    def initialize(http)
      @http = http
    end

    # Lists, newest first, with each list's contact_count.
    def list(limit: nil, cursor: nil)
      @http.request("GET", "/lists#{@http.query({ "limit" => limit, "cursor" => cursor })}")
    end

    # Creates a list and returns it. Its key, for code, is made from the name and
    # never changes. Also takes description:. A workspace can have at most 1,000 lists.
    def create(name:, **params)
      @http.request("POST", "/lists", body: { "name" => name }.merge(string_keys(params)))["list"]
    end

    # One list, by id or key.
    def get(id_or_key)
      @http.request("GET", path("lists", id_or_key))["list"]
    end

    # Renames a list or changes its description, and returns it. The key stays the same.
    def update(id_or_key, **params)
      @http.request("PATCH", path("lists", id_or_key), body: string_keys(params))["list"]
    end

    # Deletes a list. Its contacts stay.
    def remove(id_or_key)
      @http.request("DELETE", path("lists", id_or_key))
    end

    # A page of the list's contacts.
    def list_contacts(id_or_key, limit: nil, cursor: nil)
      query = @http.query({ "limit" => limit, "cursor" => cursor })
      @http.request("GET", "#{path("lists", id_or_key, "contacts")}#{query}")
    end

    # Adds existing contacts by address or id, up to 1,000 in all. Ones already on
    # the list are skipped. Ones that aren't contacts come back in "not_found", so a
    # retry is safe. Returns "added" and "not_found".
    def add_contacts(id_or_key, emails: nil, contact_ids: nil)
      body = { "contact_ids" => contact_ids, "emails" => emails }.compact
      @http.request("POST", path("lists", id_or_key, "contacts"), body: body)
    end

    # Takes a contact off the list. The contact stays.
    def remove_contact(id_or_key, contact_id)
      @http.request("DELETE", path("lists", id_or_key, "contacts", contact_id))
    end
  end
end
