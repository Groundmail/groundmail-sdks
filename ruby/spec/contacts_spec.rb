# frozen_string_literal: true

require "json"
require "stringio"
require "minitest/autorun"
require "minitest/mock"
require "groundmail"

class ContactsTest < Minitest::Test
  # An id with "/", "?" and "#": each must be percent-encoded so it stays one path segment.
  RESERVED = "a/b?c#d"
  RESERVED_ENCODED = "a%2Fb%3Fc%23d"
  # An address with "+" and "@": the "+" must not be read as a space.
  ADDRESS = "ada+news@example.com"
  ADDRESS_ENCODED = "ada%2Bnews%40example.com"
  CSV = "email,first_name,plan\nada@example.com,Ada,team\nyuki@example.com,山田,free\n"
  OPENAPI = File.expand_path("../../../openapi/groundmail.yaml", __dir__)

  # Every /contacts* and /lists* operation in the API contract and the Ruby method that calls it.
  OPERATION_METHODS = {
    "listContacts" => "contacts.list",
    "createContact" => "contacts.create",
    "batchContacts" => "contacts.batch",
    "getContact" => "contacts.get",
    "updateContact" => "contacts.update",
    "deleteContact" => "contacts.remove",
    "listContactImports" => "contacts.imports.list",
    "createContactImport" => "contacts.imports.create",
    "getContactImport" => "contacts.imports.get",
    "cancelContactImport" => "contacts.imports.cancel",
    "listLists" => "lists.list",
    "createList" => "lists.create",
    "getList" => "lists.get",
    "updateList" => "lists.update",
    "deleteList" => "lists.remove",
    "listListContacts" => "lists.list_contacts",
    "addListContacts" => "lists.add_contacts",
    "removeListContact" => "lists.remove_contact"
  }.freeze

  # Records each call and answers with `respond` (a value, or a lambda given the call).
  def client(sent, respond = {})
    Groundmail::Client.new(
      "gm_test_key",
      transport: lambda do |method, path, body, headers|
        call = { method: method, path: path, body: body, headers: headers }
        sent << call
        respond.respond_to?(:call) ? respond.call(call) : respond
      end
    )
  end

  def assert_call(expected, call)
    assert_equal expected, call.slice(:method, :path, :body)
  end

  def api_error(status, error)
    ->(_call) { raise Groundmail::Error.from_response(status, { "error" => error }) }
  end

  # --- contacts ------------------------------------------------------------

  def test_list_sends_filters_and_cursor
    sent = []
    page = { "data" => [], "has_more" => false, "next_cursor" => nil }
    contacts = client(sent, page).contacts

    assert_equal page, contacts.list(limit: 50, cursor: "cur_1", email: ADDRESS, external_id: "user 42", list: "newsletter")
    contacts.list

    assert_call(
      {
        method: "GET",
        path: "/contacts?limit=50&cursor=cur_1&email=ada%2Bnews%40example.com&external_id=user+42&list=newsletter",
        body: nil
      },
      sent[0]
    )
    assert_call({ method: "GET", path: "/contacts", body: nil }, sent[1])
  end

  def test_create_upserts_and_unwraps_the_contact
    sent = []
    result = client(sent, { "contact" => { "id" => "ct_1" } }).contacts.create(
      email: "ada@example.com", consent_source: "signup_form", first_name: "Ada", attributes: { "plan" => "team" }
    )

    assert_equal({ "id" => "ct_1" }, result)
    assert_call(
      {
        method: "POST",
        path: "/contacts",
        body: {
          "email" => "ada@example.com", "consent_source" => "signup_form", "first_name" => "Ada",
          "attributes" => { "plan" => "team" }
        }
      },
      sent[0]
    )
  end

  def test_get_encodes_the_id_and_unwraps
    sent = []
    contacts = client(sent, { "contact" => { "id" => "ct_1" } }).contacts

    assert_equal({ "id" => "ct_1" }, contacts.get(RESERVED))
    contacts.get(ADDRESS)

    assert_call({ method: "GET", path: "/contacts/#{RESERVED_ENCODED}", body: nil }, sent[0])
    assert_call({ method: "GET", path: "/contacts/#{ADDRESS_ENCODED}", body: nil }, sent[1])
  end

  def test_update_patches_and_keeps_nils_to_clear_fields
    sent = []
    result = client(sent, { "contact" => { "id" => "ct_1" } }).contacts.update(
      "a/b", first_name: "Ada", external_id: nil
    )

    assert_equal({ "id" => "ct_1" }, result)
    assert_call(
      { method: "PATCH", path: "/contacts/a%2Fb", body: { "first_name" => "Ada", "external_id" => nil } }, sent[0]
    )
  end

  def test_remove_deletes
    sent = []
    assert_equal({ "deleted" => true }, client(sent, { "deleted" => true }).contacts.remove(RESERVED))
    assert_call({ method: "DELETE", path: "/contacts/#{RESERVED_ENCODED}", body: nil }, sent[0])
  end

  def test_another_accounts_contact_raises_not_found
    sent = []
    not_found = api_error(404, { "message" => "Contact not found", "code" => "not_found" })

    error = assert_raises(Groundmail::Error) { client(sent, not_found).contacts.get("ct_someone_else") }
    assert_equal 404, error.status
    assert_equal "not_found", error.error_code
  end

  # --- batch ---------------------------------------------------------------

  def test_batch_sends_unescaped_utf8_json
    sent = []
    response = { "created" => 1, "updated" => 0, "errors" => [] }
    contacts = [{ "email" => "yuki@example.com", "first_name" => "Zoë 山田" }]

    assert_equal response, client(sent, response).contacts.batch(contacts, consent_source: "signup_form")

    call = sent[0]
    assert_equal "POST", call[:method]
    assert_equal "/contacts/batch", call[:path]
    assert_equal "application/json", call[:headers]["Content-Type"]
    assert_kind_of String, call[:body]
    assert_equal Encoding::UTF_8, call[:body].encoding
    assert call[:body].valid_encoding?
    assert_includes call[:body], "Zoë 山田"
    refute_match(/\\u/, call[:body])
    assert_equal({ "consent_source" => "signup_form", "contacts" => contacts }, JSON.parse(call[:body]))
  end

  def test_batch_over_http_sends_utf8_bytes
    http = FakeHttp.new(FakeResponse.new("200", '{"created":1,"updated":0,"errors":[]}', {}))
    client = Groundmail::Client.new("gm_test_key")

    Net::HTTP.stub(:new, http) { client.contacts.batch([{ email: "yuki@example.com", first_name: "Zoë 山田" }]) }

    request = http.requests[0]
    assert_equal "/contacts/batch", request.path
    assert_equal "application/json", request["Content-Type"]
    assert_equal '{"contacts":[{"email":"yuki@example.com","first_name":"Zoë 山田"}]}'.b, request.body.b
  end

  def test_batch_refuses_anything_but_an_array
    sent = []
    contacts = client(sent).contacts

    assert_raises(ArgumentError) { contacts.batch({ "email" => "ada@example.com" }) }
    assert_raises(ArgumentError) { contacts.batch("ada@example.com") }
    assert_raises(ArgumentError) { contacts.batch(nil) }
    assert_empty sent
  end

  def test_batch_422_returns_the_per_row_errors
    sent = []
    rows = [{ "index" => 0, "message" => "`email` must be a valid email address" }]
    refused = api_error(422, { "message" => "No contact was valid", "code" => "validation_error", "details" => { "errors" => rows } })

    result = client(sent, refused).contacts.batch([{ "email" => "nope" }], consent_source: "signup_form")
    assert_equal({ "created" => 0, "updated" => 0, "errors" => rows }, result)
  end

  def test_batch_422_over_http_returns_the_per_row_errors
    rows = [{ "index" => 0, "message" => "`email` must be a valid email address" }]
    body = JSON.generate({ "error" => { "message" => "No contact was valid", "code" => "validation_error", "details" => rows } })
    http = FakeHttp.new(FakeResponse.new("422", body, {}))
    client = Groundmail::Client.new("gm_test_key")

    result = Net::HTTP.stub(:new, http) { client.contacts.batch([{ "email" => "nope" }]) }
    assert_equal({ "created" => 0, "updated" => 0, "errors" => rows }, result)
  end

  def test_batch_422_without_row_errors_raises
    sent = []
    refused = api_error(422, { "message" => "Unprocessable", "code" => "validation_error" })

    error = assert_raises(Groundmail::Error) { client(sent, refused).contacts.batch([{ "email" => "nope" }]) }
    assert_equal 422, error.status
  end

  def test_batch_400_raises
    sent = []
    refused = api_error(400, { "message" => "More than 1,000 contacts", "code" => "validation_error" })

    error = assert_raises(Groundmail::Error) { client(sent, refused).contacts.batch([{ "email" => "a@example.com" }]) }
    assert_equal "validation_error", error.error_code
  end

  # --- imports -------------------------------------------------------------

  def test_import_create_sends_the_raw_csv
    sent = []
    result = client(sent, { "import" => { "id" => "imp_1", "status" => "queued" } }).contacts.imports.create(
      CSV, consent_source: "signup_form", list: "newsletter", filename: "users.csv"
    )

    assert_equal({ "id" => "imp_1", "status" => "queued" }, result)
    call = sent[0]
    assert_equal "POST", call[:method]
    assert_equal "/contacts/imports?consent_source=signup_form&list=newsletter&filename=users.csv", call[:path]
    assert_equal "text/csv", call[:headers]["Content-Type"]
    assert_equal "Bearer gm_test_key", call[:headers]["Authorization"]
    assert_equal CSV.b, call[:body].b
  end

  def test_import_create_reads_an_io_and_leaves_out_unset_options
    sent = []
    imports = client(sent, { "import" => { "id" => "imp_1" } }).contacts.imports

    imports.create(StringIO.new(CSV.b), consent_source: "signup_form")

    assert_equal "/contacts/imports?consent_source=signup_form", sent[0][:path]
    assert_equal CSV.b, sent[0][:body].b
  end

  def test_import_create_refuses_something_that_is_not_csv
    sent = []
    assert_raises(ArgumentError) { client(sent).contacts.imports.create(nil, consent_source: "signup_form") }
    assert_raises(ArgumentError) { client(sent).contacts.imports.create(["a"], consent_source: "signup_form") }
    assert_empty sent
  end

  def test_import_create_over_http_is_not_multipart
    http = FakeHttp.new(FakeResponse.new("202", '{"import":{"id":"imp_1"}}', {}))
    client = Groundmail::Client.new("gm_test_key")

    result = Net::HTTP.stub(:new, http) { client.contacts.imports.create(CSV, consent_source: "signup_form") }

    request = http.requests[0]
    assert_equal({ "id" => "imp_1" }, result)
    assert_equal "POST", request.method
    assert_equal "/contacts/imports?consent_source=signup_form", request.path
    assert_equal "text/csv", request["Content-Type"]
    assert_equal "Bearer gm_test_key", request["Authorization"]
    assert_match(%r{\Agroundmail-ruby/}, request["User-Agent"])
    assert_equal CSV.b, request.body.b
  end

  def test_import_create_over_http_maps_errors
    body = '{"error":{"message":"Invalid API key","code":"unauthorized"}}'
    http = FakeHttp.new(FakeResponse.new("401", body, {}))
    client = Groundmail::Client.new("gm_test_key")

    error = Net::HTTP.stub(:new, http) do
      assert_raises(Groundmail::Error) { client.contacts.imports.create(CSV, consent_source: "signup_form") }
    end
    assert_equal 401, error.status
    assert_equal "unauthorized", error.error_code
  end

  def test_import_get_list_and_cancel
    sent = []
    imports = client(sent, { "import" => { "id" => "imp_1" }, "data" => [] }).contacts.imports

    assert_equal({ "id" => "imp_1" }, imports.get(RESERVED))
    imports.list(limit: 10, cursor: "cur_1")
    imports.list
    assert_equal({ "id" => "imp_1" }, imports.cancel(RESERVED))

    assert_call({ method: "GET", path: "/contacts/imports/#{RESERVED_ENCODED}", body: nil }, sent[0])
    assert_call({ method: "GET", path: "/contacts/imports?limit=10&cursor=cur_1", body: nil }, sent[1])
    assert_call({ method: "GET", path: "/contacts/imports", body: nil }, sent[2])
    assert_call({ method: "POST", path: "/contacts/imports/#{RESERVED_ENCODED}/cancel", body: nil }, sent[3])
  end

  # --- lists ---------------------------------------------------------------

  def test_lists_list_create_get_update_remove
    sent = []
    lists = client(sent, { "list" => { "id" => "lst_1", "key" => "newsletter" }, "data" => [] }).lists

    lists.list(limit: 5, cursor: "cur_1")
    lists.list
    assert_equal({ "id" => "lst_1", "key" => "newsletter" }, lists.create(name: "Newsletter", description: "Monthly"))
    assert_equal({ "id" => "lst_1", "key" => "newsletter" }, lists.get(RESERVED))
    assert_equal({ "id" => "lst_1", "key" => "newsletter" }, lists.update("newsletter", name: "News", description: nil))
    lists.remove(RESERVED)

    assert_call({ method: "GET", path: "/lists?limit=5&cursor=cur_1", body: nil }, sent[0])
    assert_call({ method: "GET", path: "/lists", body: nil }, sent[1])
    assert_call({ method: "POST", path: "/lists", body: { "name" => "Newsletter", "description" => "Monthly" } }, sent[2])
    assert_call({ method: "GET", path: "/lists/#{RESERVED_ENCODED}", body: nil }, sent[3])
    assert_call({ method: "PATCH", path: "/lists/newsletter", body: { "name" => "News", "description" => nil } }, sent[4])
    assert_call({ method: "DELETE", path: "/lists/#{RESERVED_ENCODED}", body: nil }, sent[5])
  end

  def test_list_membership
    sent = []
    lists = client(sent, { "added" => 1, "not_found" => [] }).lists

    lists.list_contacts(RESERVED, limit: 100, cursor: "cur_2")
    lists.list_contacts("newsletter")
    assert_equal({ "added" => 1, "not_found" => [] }, lists.add_contacts("newsletter", emails: [ADDRESS]))
    lists.add_contacts(RESERVED, contact_ids: ["ct_1"])
    lists.remove_contact(RESERVED, "ct/1")

    assert_call({ method: "GET", path: "/lists/#{RESERVED_ENCODED}/contacts?limit=100&cursor=cur_2", body: nil }, sent[0])
    assert_call({ method: "GET", path: "/lists/newsletter/contacts", body: nil }, sent[1])
    assert_call({ method: "POST", path: "/lists/newsletter/contacts", body: { "emails" => [ADDRESS] } }, sent[2])
    assert_call(
      { method: "POST", path: "/lists/#{RESERVED_ENCODED}/contacts", body: { "contact_ids" => ["ct_1"] } }, sent[3]
    )
    assert_call({ method: "DELETE", path: "/lists/#{RESERVED_ENCODED}/contacts/ct%2F1", body: nil }, sent[4])
  end

  def test_path_segments_over_http_stay_encoded
    http = FakeHttp.new(FakeResponse.new("200", '{"contact":{"id":"ct_1"}}', {}))
    client = Groundmail::Client.new("gm_test_key")

    Net::HTTP.stub(:new, http) { client.contacts.get(ADDRESS) }
    Net::HTTP.stub(:new, http) { client.lists.remove_contact("a/b", "c d") }

    assert_equal "/contacts/#{ADDRESS_ENCODED}", http.requests[0].path
    assert_equal "/lists/a%2Fb/contacts/c%20d", http.requests[1].path
  end

  # --- contract ------------------------------------------------------------

  def test_every_contact_and_list_operation_in_the_api_contract_has_a_ruby_method
    skip "the API contract lives in the monorepo, next to this package" unless File.exist?(OPENAPI)

    operations = contact_operations
    assert_operator operations.length, :>=, OPERATION_METHODS.length, "parsed fewer /contacts and /lists operations than expected"

    missing = operations.reject { |operation| OPERATION_METHODS.key?(operation) }
    assert_empty missing, "/contacts and /lists operations with no Ruby method"

    unresolved = OPERATION_METHODS.reject { |_operation, dotted| method_exists?(dotted) }
    assert_empty unresolved, "mapped to methods that don't exist"

    stale = OPERATION_METHODS.keys - operations
    assert_empty stale, "mapped operations no longer in the API contract"
  end

  private

  # operationIds of every operation under a /contacts* or /lists* path in the API contract.
  def contact_operations
    operations = []
    in_scope = false
    File.foreach(OPENAPI) do |line|
      if (path = line.match(%r{\A  (/\S*):\s*\z}))
        in_scope = path[1].match?(%r{\A/(contacts|lists)(/|\z)})
        next
      end
      if line.match?(/\A\S/)
        in_scope = false
        next
      end
      operation = line.match(/\A      operationId:\s*'?([A-Za-z0-9_]+)'?\s*\z/)
      operations << operation[1] if in_scope && operation
    end
    operations
  end

  # Whether a dotted name such as "contacts.imports.create" is a public method on a client.
  def method_exists?(dotted)
    *owners, name = dotted.split(".")
    target = Groundmail::Client.new("gm_test_key", transport: ->(*) { {} })
    owners.each do |owner|
      return false unless target.respond_to?(owner)

      target = target.public_send(owner)
    end
    target.respond_to?(name)
  end

  # Stands in for Net::HTTP and records the requests it is given.
  class FakeHttp
    attr_accessor :use_ssl, :read_timeout
    attr_reader :requests

    def initialize(response)
      @response = response
      @requests = []
    end

    def request(request)
      @requests << request
      @response
    end
  end

  FakeResponse = Struct.new(:code, :body, :headers) do
    def [](name)
      headers[name]
    end
  end
end
