# frozen_string_literal: true

require "json"
require "minitest/autorun"
require "minitest/mock"
require "groundmail"

class MailboxesTest < Minitest::Test
  # An address with "+" and "@": both must be percent-encoded so it stays one path segment.
  ADDRESS = "signup+bot@agents.example.com"
  ENCODED = "signup%2Bbot%40agents.example.com"
  OPENAPI = File.expand_path("../../../openapi/groundmail.yaml", __dir__)

  # Every /mailboxes* operation in the API contract and the Ruby method that calls it.
  OPERATION_METHODS = {
    "listMailboxes" => "mailboxes.list",
    "createMailbox" => "mailboxes.create",
    "deleteMailboxes" => "mailboxes.delete_many",
    "createInstantMailbox" => "Groundmail.create_instant_mailbox",
    "setMailboxOwner" => "mailboxes.set_owner",
    "verifyMailboxOwner" => "mailboxes.verify_owner",
    "getMailbox" => "mailboxes.get",
    "updateMailbox" => "mailboxes.update",
    "deleteMailbox" => "mailboxes.delete",
    "forwardMailbox" => "mailboxes.forward",
    "listMailboxThreads" => "mailboxes.threads.list",
    "getMailboxThread" => "mailboxes.threads.get",
    "updateMailboxThread" => "mailboxes.threads.update",
    "listMailboxMessages" => "mailboxes.messages.list",
    "sendMailboxMessage" => "mailboxes.messages.send",
    "getMailboxMessage" => "mailboxes.messages.get",
    "updateMailboxMessage" => "mailboxes.messages.update",
    "replyToMailboxMessage" => "mailboxes.messages.reply",
    "getMailboxAttachment" => "mailboxes.messages.download_attachment",
    "waitForMailboxMessage" => "mailboxes.wait",
    "getMailboxUsage" => "mailboxes.usage"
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

  def timeout_error(since)
    Groundmail::Error.from_response(
      408, { "error" => { "message" => "No message", "code" => "timeout", "details" => { "since" => since } } }
    )
  end

  # --- mailboxes -----------------------------------------------------------

  def test_create_sends_the_fields_given_and_returns_the_mailbox
    sent = []
    result = client(sent, { "mailbox" => { "id" => "mbx_1" } }).mailboxes.create(
      local_part: "signup-bot", external_id: "agent-42", domain: nil
    )

    assert_equal({ "id" => "mbx_1" }, result)
    assert_call(
      { method: "POST", path: "/mailboxes", body: { "local_part" => "signup-bot", "external_id" => "agent-42" } },
      sent[0]
    )
  end

  def test_list_sends_tenant_limit_and_cursor
    sent = []
    page = { "data" => [], "next_cursor" => nil }
    assert_equal page, client(sent, page).mailboxes.list(limit: 10, cursor: "cur_1", tenant: "acme")
    assert_call({ method: "GET", path: "/mailboxes?tenant=acme&limit=10&cursor=cur_1", body: nil }, sent[0])

    client(sent, page).mailboxes.list
    assert_call({ method: "GET", path: "/mailboxes", body: nil }, sent[1])
  end

  def test_get_encodes_an_address
    sent = []
    result = client(sent, { "mailbox" => { "id" => "mbx_1" } }).mailboxes.get(ADDRESS)

    assert_equal({ "id" => "mbx_1" }, result)
    assert_call({ method: "GET", path: "/mailboxes/#{ENCODED}", body: nil }, sent[0])
  end

  def test_update_pause_and_resume
    sent = []
    mailboxes = client(sent, { "mailbox" => { "id" => "mbx_1" } }).mailboxes

    assert_equal({ "id" => "mbx_1" }, mailboxes.update(ADDRESS, display_name: "Bot", allowed_senders: ["a.com"]))
    mailboxes.pause(ADDRESS, reason: "Looping")
    mailboxes.pause("mbx_1")
    mailboxes.resume("mbx_1")

    assert_call(
      { method: "PATCH", path: "/mailboxes/#{ENCODED}", body: { "display_name" => "Bot", "allowed_senders" => ["a.com"] } },
      sent[0]
    )
    assert_call(
      { method: "PATCH", path: "/mailboxes/#{ENCODED}", body: { "status" => "paused", "reason" => "Looping" } }, sent[1]
    )
    assert_call({ method: "PATCH", path: "/mailboxes/mbx_1", body: { "status" => "paused" } }, sent[2])
    assert_call({ method: "PATCH", path: "/mailboxes/mbx_1", body: { "status" => "active" } }, sent[3])
  end

  def test_usage_sends_days
    sent = []
    mailboxes = client(sent, { "usage" => { "sent" => 3 } }).mailboxes

    assert_equal({ "sent" => 3 }, mailboxes.usage(ADDRESS, days: 7))
    mailboxes.usage("mbx_1")

    assert_call({ method: "GET", path: "/mailboxes/#{ENCODED}/usage?days=7", body: nil }, sent[0])
    assert_call({ method: "GET", path: "/mailboxes/mbx_1/usage", body: nil }, sent[1])
  end

  def test_forward_posts_the_target
    sent = []
    result = client(sent, { "mailbox" => { "id" => "mbx_old" } }).mailboxes.forward(ADDRESS, to: "bot@acme.com")

    assert_equal({ "id" => "mbx_old" }, result)
    assert_call({ method: "POST", path: "/mailboxes/#{ENCODED}/forward", body: { "to" => "bot@acme.com" } }, sent[0])
  end

  def test_delete
    sent = []
    assert_equal({ "deleted" => true }, client(sent, { "deleted" => true }).mailboxes.delete(ADDRESS))
    assert_call({ method: "DELETE", path: "/mailboxes/#{ENCODED}", body: nil }, sent[0])
  end

  def test_delete_many_posts_to_mailboxes_delete
    sent = []
    response = { "deleted" => ["mbx_1"], "not_found" => [ADDRESS] }
    assert_equal response, client(sent, response).mailboxes.delete_many(["mbx_1", ADDRESS])
    assert_call({ method: "POST", path: "/mailboxes/delete", body: { "ids" => ["mbx_1", ADDRESS] } }, sent[0])
  end

  def test_delete_many_with_no_mailboxes_makes_no_request
    sent = []
    assert_equal({ "deleted" => [], "not_found" => [] }, client(sent).mailboxes.delete_many([]))
    assert_empty sent
  end

  def test_delete_many_refuses_a_single_string
    sent = []
    assert_raises(ArgumentError) { client(sent).mailboxes.delete_many("mbx_1") }
    assert_empty sent
  end

  def test_set_owner_and_verify_owner
    sent = []
    mailboxes = client(sent, { "ok" => true }).mailboxes
    mailboxes.set_owner(ADDRESS, "ada@example.com")
    mailboxes.verify_owner(ADDRESS, "123456")

    assert_call({ method: "POST", path: "/mailboxes/#{ENCODED}/owner", body: { "owner_email" => "ada@example.com" } }, sent[0])
    assert_call({ method: "POST", path: "/mailboxes/#{ENCODED}/owner/verify", body: { "code" => "123456" } }, sent[1])
  end

  def test_create_instant_mailbox_sends_no_key
    sent = []
    response = { "mailbox" => { "id" => "mbx_1" }, "api_key" => "gm_mbx_x", "level" => "unverified" }
    result = Groundmail.create_instant_mailbox(
      local_part: "helper",
      owner_email: "ada@example.com",
      transport: lambda do |method, path, body, headers|
        sent << { method: method, path: path, body: body, headers: headers }
        response
      end
    )

    assert_equal response, result
    assert_call(
      { method: "POST", path: "/mailboxes/instant", body: { "local_part" => "helper", "owner_email" => "ada@example.com" } },
      sent[0]
    )
    refute sent[0][:headers].key?("Authorization")
    assert_match(/\Agroundmail-ruby\//, sent[0][:headers]["User-Agent"])
  end

  def test_another_accounts_mailbox_raises_not_found
    sent = []
    not_found = lambda do |_call|
      raise Groundmail::Error.from_response(
        404, { "error" => { "message" => "Mailbox not found", "code" => "not_found" } }
      )
    end

    error = assert_raises(Groundmail::Error) { client(sent, not_found).mailboxes.get("mbx_someone_else") }
    assert_equal 404, error.status
    assert_equal "not_found", error.error_code
  end

  def test_another_accounts_mailbox_raises_not_found_over_http
    response = FakeResponse.new("404", '{"error":{"message":"Mailbox not found","code":"not_found"}}', {})
    http = FakeHttp.new(response)
    client = Groundmail::Client.new("gm_test_key")

    error = Net::HTTP.stub(:new, http) { assert_raises(Groundmail::Error) { client.mailboxes.get("mbx_someone_else") } }
    assert_equal 404, error.status
    assert_equal "not_found", error.error_code
    assert_equal "/mailboxes/mbx_someone_else", http.requests[0].path
  end

  # --- wait ----------------------------------------------------------------

  def test_wait_returns_the_message_and_sends_its_filters
    sent = []
    message = { "id" => "msg_1", "code" => "123456" }
    result = client(sent, { "message" => message }).mailboxes.wait(
      ADDRESS, from: "noreply@service.com", since: Time.utc(2026, 12, 15, 12), thread: "thd_1", timeout: 20
    )

    assert_equal message, result
    assert_call(
      {
        method: "GET",
        path: "/mailboxes/#{ENCODED}/wait?timeout=20&since=2026-12-15T12%3A00%3A00Z&from=noreply%40service.com&thread=thd_1",
        body: nil
      },
      sent[0]
    )
  end

  def test_wait_over_60_seconds_carries_since_forward_then_raises_timeout
    sent = []
    sinces = ["2026-12-15T12:01:00.000Z", "2026-12-15T12:02:00.000Z", "2026-12-15T12:02:30.000Z"]
    respond = ->(_call) { raise timeout_error(sinces[sent.length - 1]) }

    error = assert_raises(Groundmail::Error) do
      client(sent, respond).mailboxes.wait("mbx_1", since: "2026-12-15T12:00:00.000Z", timeout: 150)
    end

    assert_equal 3, sent.length
    assert_equal "/mailboxes/mbx_1/wait?timeout=60&since=2026-12-15T12%3A00%3A00.000Z", sent[0][:path]
    assert_equal "/mailboxes/mbx_1/wait?timeout=60&since=2026-12-15T12%3A01%3A00.000Z", sent[1][:path]
    assert_equal "/mailboxes/mbx_1/wait?timeout=30&since=2026-12-15T12%3A02%3A00.000Z", sent[2][:path]
    assert_equal 408, error.status
    assert_equal "timeout", error.error_code
    assert_equal "2026-12-15T12:02:30.000Z", error.details["since"]
  end

  def test_wait_with_no_time_checks_once
    sent = []
    error = assert_raises(Groundmail::Error) do
      client(sent, ->(_call) { raise timeout_error("2026-12-15T12:00:00.000Z") }).mailboxes.wait("mbx_1", timeout: 0)
    end

    assert_equal ["/mailboxes/mbx_1/wait?timeout=0"], sent.map { |call| call[:path] }
    assert_equal "timeout", error.error_code
    assert_equal "2026-12-15T12:00:00.000Z", error.details["since"]
  end

  def test_wait_raises_other_errors_at_once
    sent = []
    respond = lambda do |_call|
      raise Groundmail::Error.from_response(429, { "error" => { "message" => "Slow down", "code" => "rate_limited" } })
    end

    error = assert_raises(Groundmail::Error) { client(sent, respond).mailboxes.wait("mbx_1", timeout: 150) }
    assert_equal 1, sent.length
    assert_equal "rate_limited", error.error_code
  end

  def test_a_wait_call_reads_for_longer_than_60_seconds_and_other_calls_keep_the_default
    default_read_timeout = Net::HTTP.new("api.groundmail.dev", 443).read_timeout
    assert_equal 60, default_read_timeout, "Net::HTTP's default read timeout equals the server's 60 s wait cap"

    client = Groundmail::Client.new("gm_test_key")
    wait_http = FakeHttp.new(FakeResponse.new("200", '{"message":{"id":"msg_1"}}', {}))
    Net::HTTP.stub(:new, wait_http) { client.mailboxes.wait("mbx_1", timeout: 60) }

    get_http = FakeHttp.new(FakeResponse.new("200", '{"mailbox":{"id":"mbx_1"}}', {}))
    Net::HTTP.stub(:new, get_http) { client.mailboxes.get("mbx_1") }

    assert_operator wait_http.read_timeout, :>, 60
    assert_equal Groundmail::MailboxesResource::WAIT_READ_TIMEOUT_SECONDS, wait_http.read_timeout
    assert_nil get_http.read_timeout, "other requests leave Net::HTTP's read timeout as it is"
  end

  # --- messages ------------------------------------------------------------

  def test_messages_list_sends_every_filter
    sent = []
    client(sent, { "data" => [] }).mailboxes.messages.list(
      ADDRESS,
      q: "invoice", from: "billing@vendor.com", thread: "thd_1", label: "todo", unread: true,
      since: Date.new(2026, 12, 1), include_held: false, limit: 5, cursor: "cur_1"
    )

    assert_call(
      {
        method: "GET",
        path: "/mailboxes/#{ENCODED}/messages?q=invoice&from=billing%40vendor.com&thread=thd_1&label=todo&unread=true" \
              "&since=2026-12-01&include_held=false&limit=5&cursor=cur_1",
        body: nil
      },
      sent[0]
    )
  end

  def test_messages_get_and_update
    sent = []
    messages = client(sent, { "message" => { "id" => "msg_1" } }).mailboxes.messages

    assert_equal({ "id" => "msg_1" }, messages.get(ADDRESS, "msg_1"))
    assert_equal({ "id" => "msg_1" }, messages.update(ADDRESS, "msg_1", labels: ["done"], read: true))

    assert_call({ method: "GET", path: "/mailboxes/#{ENCODED}/messages/msg_1", body: nil }, sent[0])
    assert_call(
      { method: "PATCH", path: "/mailboxes/#{ENCODED}/messages/msg_1", body: { "labels" => ["done"], "read" => true } },
      sent[1]
    )
  end

  def test_messages_send_with_an_idempotency_key
    sent = []
    response = { "id" => "msg_2", "status" => "queued" }
    result = client(sent, response).mailboxes.messages.send(
      ADDRESS, to: "ada@example.com", subject: "Your report", text: "It is ready.", idempotency_key: "report-1"
    )

    assert_equal response, result
    assert_call(
      {
        method: "POST",
        path: "/mailboxes/#{ENCODED}/messages",
        body: { "to" => "ada@example.com", "subject" => "Your report", "text" => "It is ready." }
      },
      sent[0]
    )
    assert_equal "report-1", sent[0][:headers]["Idempotency-Key"]
  end

  def test_messages_reply_sends_the_idempotency_key_header
    sent = []
    messages = client(sent, { "id" => "msg_3" }).mailboxes.messages
    messages.reply(ADDRESS, "msg_1", text: "Thanks, that worked.", reply_all: true, idempotency_key: "msg_1")
    messages.reply(ADDRESS, "msg_1", text: "Again")

    assert_call(
      {
        method: "POST",
        path: "/mailboxes/#{ENCODED}/messages/msg_1/reply",
        body: { "text" => "Thanks, that worked.", "reply_all" => true }
      },
      sent[0]
    )
    assert_equal "msg_1", sent[0][:headers]["Idempotency-Key"]
    refute sent[1][:headers].key?("Idempotency-Key")
  end

  def test_download_attachment_returns_the_exact_bytes
    sent = []
    bytes = "\x89PNG\r\n\x1A\n\xFF\xFE\x00\x80\xC3".b
    refute bytes.dup.force_encoding(Encoding::UTF_8).valid_encoding?, "the payload must not be valid UTF-8"
    respond = Groundmail::HttpClient::TransportResponse.new(
      status: 200,
      body: bytes,
      headers: {
        "content-type" => "image/png",
        "content-disposition" => "attachment; filename=\"plan.png\"; filename*=UTF-8''pl%C3%A4n+1.png"
      }
    )

    file = client(sent, respond).mailboxes.messages.download_attachment(ADDRESS, "msg_1", "att_1")

    assert_equal bytes, file.content
    assert_equal Encoding::BINARY, file.content.encoding
    assert_equal bytes.bytesize, file.size
    assert_equal "image/png", file.content_type
    assert_equal "plän+1.png", file.filename
    assert_call({ method: "GET", path: "/mailboxes/#{ENCODED}/messages/msg_1/attachments/att_1", body: nil }, sent[0])
    assert_equal "Bearer gm_test_key", sent[0][:headers]["Authorization"]
    assert_match(/\Agroundmail-ruby\//, sent[0][:headers]["User-Agent"])
  end

  def test_download_attachment_from_a_transport_returning_only_bytes
    sent = []
    file = client(sent, "\x00\xFF".b).mailboxes.messages.download_attachment("mbx_1", "msg_1", "att_1")

    assert_equal "\x00\xFF".b, file.content
    assert_equal "application/octet-stream", file.content_type
    assert_nil file.filename
  end

  def test_download_attachment_maps_errors
    sent = []
    respond = Groundmail::HttpClient::TransportResponse.new(
      status: 404,
      body: '{"error":{"message":"Attachment not found","code":"not_found"}}',
      headers: { "content-type" => "application/json" }
    )

    error = assert_raises(Groundmail::Error) do
      client(sent, respond).mailboxes.messages.download_attachment("mbx_1", "msg_1", "att_missing")
    end
    assert_equal 404, error.status
    assert_equal "not_found", error.error_code
    assert_equal "Attachment not found", error.message
  end

  def test_download_attachment_maps_an_error_with_no_json_body
    respond = Groundmail::HttpClient::TransportResponse.new(status: 502, body: "<html>Bad gateway</html>", headers: {})

    error = assert_raises(Groundmail::Error) { client([], respond).mailboxes.messages.download_attachment("m", "g", "a") }
    assert_equal 502, error.status
  end

  def test_download_attachment_over_http_keeps_the_bytes
    bytes = "\xFF\xD8\xFF\xE0\x00\x10JFIF".b
    http = FakeHttp.new(
      FakeResponse.new("200", bytes, { "Content-Type" => "image/jpeg", "Content-Disposition" => "attachment; filename=\"a.jpg\"" })
    )

    file = Net::HTTP.stub(:new, http) do
      Groundmail::Client.new("gm_test_key").mailboxes.messages.download_attachment("mbx_1", "msg_1", "att_1")
    end

    assert_equal bytes, file.content
    assert_equal "image/jpeg", file.content_type
    assert_equal "a.jpg", file.filename
    assert_equal "Bearer gm_test_key", http.requests[0]["Authorization"]
  end

  # --- threads -------------------------------------------------------------

  def test_threads_list_get_and_update
    sent = []
    respond = ->(call) { call[:path].include?("/threads/thd_1") ? { "thread" => { "id" => "thd_1" } } : { "data" => [] } }
    threads = client(sent, respond).mailboxes.threads

    threads.list(
      ADDRESS,
      label: "todo", participant: "ada@example.com", unread: false, archived: true,
      since: "2026-12-01T00:00:00Z", include_held: true, limit: 10, cursor: "cur_1"
    )
    assert_equal({ "id" => "thd_1" }, threads.get(ADDRESS, "thd_1", include_held: true))
    assert_equal({ "id" => "thd_1" }, threads.update(ADDRESS, "thd_1", labels: ["done"], archived: true))

    assert_call(
      {
        method: "GET",
        path: "/mailboxes/#{ENCODED}/threads?label=todo&participant=ada%40example.com&unread=false&archived=true" \
              "&since=2026-12-01T00%3A00%3A00Z&include_held=true&limit=10&cursor=cur_1",
        body: nil
      },
      sent[0]
    )
    assert_call({ method: "GET", path: "/mailboxes/#{ENCODED}/threads/thd_1?include_held=true", body: nil }, sent[1])
    assert_call(
      { method: "PATCH", path: "/mailboxes/#{ENCODED}/threads/thd_1", body: { "labels" => ["done"], "archived" => true } },
      sent[2]
    )
  end

  # --- contract ------------------------------------------------------------

  def test_every_mailbox_operation_in_the_api_contract_has_a_ruby_method
    skip "the API contract lives in the monorepo, next to this package" unless File.exist?(OPENAPI)

    operations = mailbox_operations
    assert_operator operations.length, :>=, OPERATION_METHODS.length, "parsed fewer /mailboxes operations than expected"

    missing = operations.reject { |operation| OPERATION_METHODS.key?(operation) }
    assert_empty missing, "/mailboxes operations with no Ruby method"

    unresolved = OPERATION_METHODS.reject { |_operation, dotted| method_exists?(dotted) }
    assert_empty unresolved, "mapped to methods that don't exist"

    stale = OPERATION_METHODS.keys - operations
    assert_empty stale, "mapped operations no longer in the API contract"
  end

  private

  # operationIds of every operation under a /mailboxes* path in the API contract.
  def mailbox_operations
    operations = []
    in_mailboxes = false
    File.foreach(OPENAPI) do |line|
      if (path = line.match(%r{\A  (/\S*):\s*\z}))
        in_mailboxes = path[1].start_with?("/mailboxes")
        next
      end
      if line.match?(/\A\S/)
        in_mailboxes = false
        next
      end
      operation = line.match(/\A      operationId:\s*'?([A-Za-z0-9_]+)'?\s*\z/)
      operations << operation[1] if in_mailboxes && operation
    end
    operations
  end

  def method_exists?(dotted)
    *owners, name = dotted.split(".")
    target = Groundmail::Client.new("gm_test_key", transport: ->(*) { {} })
    target = Groundmail if owners.first == "Groundmail"
    owners.drop(owners.first == "Groundmail" ? 1 : 0).each do |owner|
      return false unless target.respond_to?(owner)

      target = target.public_send(owner)
    end
    target.respond_to?(name)
  end

  # Stands in for Net::HTTP: records the read timeout it was given and the requests.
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
