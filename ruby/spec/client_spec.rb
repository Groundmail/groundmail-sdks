# frozen_string_literal: true

require "minitest/autorun"
require "groundmail"
# CI runs this file alone, so it loads the other SDK specs that need no extra gems.
require_relative "webhooks_spec"
require_relative "mailboxes_spec"
require_relative "contacts_spec"
require_relative "webhook_deliveries_spec"

class ClientTest < Minitest::Test
  def test_sends_its_user_agent
    sent = []
    http = Groundmail::HttpClient.new(
      "gm_test_key",
      transport: lambda do |_method, _path, _body, headers|
        sent << headers
        {}
      end
    )

    http.request("GET", "/domains")
    http.request("GET", "/domains", headers: { "User-Agent" => "my-app/1.0" })

    assert_equal "groundmail-ruby/#{Groundmail::VERSION} ruby/#{RUBY_VERSION}", sent[0]["User-Agent"]
    assert_equal "my-app/1.0", sent[1]["User-Agent"]
  end

  def test_requires_gm_prefix
    error = assert_raises(ArgumentError) { Groundmail::Client.new("bad") }
    assert_match(/gm_/, error.message)
  end

  def test_emails_send
    last_request = nil

    client = Groundmail::Client.new(
      "gm_test_key",
      base_url: "https://api.example.com",
      transport: lambda do |method, path, body, headers|
        last_request = { method: method, path: path, body: body, headers: headers }
        { "id" => "msg_1", "status" => "sent" }
      end
    )

    result = client.emails.send(
      from: "a@example.com",
      to: "b@example.com",
      subject: "Hi",
      html: "<p>Hi</p>"
    )

    assert_equal({ "id" => "msg_1", "status" => "sent" }, result)
    assert_equal "POST", last_request[:method]
    assert_equal "/emails", last_request[:path]
    assert_equal "Bearer gm_test_key", last_request[:headers]["Authorization"]
  end

  def test_http_error_raises_super_send_tx_error
    client = Groundmail::Client.new(
      "gm_test_key",
      base_url: "https://api.example.com",
      transport: lambda do |_method, _path, _body, _headers|
        raise Groundmail::Error.from_response(401, { "error" => { "message" => "Invalid API key" } })
      end
    )

    error = assert_raises(Groundmail::Error) do
      client.emails.send(
        from: "a@example.com",
        to: "b@example.com",
        subject: "Hi",
        html: "<p>Hi</p>"
      )
    end

    assert_equal 401, error.status
    assert_equal "Invalid API key", error.message
  end

  def validate_client(sent)
    Groundmail::Client.new(
      "gm_test_key",
      base_url: "https://api.example.com",
      transport: lambda do |method, path, body, _headers|
        sent << { method: method, path: path, body: body }
        { "email" => "ada@gmial.com", "verdict" => "invalid", "suggestion" => "ada@gmail.com" }
      end
    )
  end

  def test_validate
    sent = []
    result = validate_client(sent).validate("ada@gmial.com")

    assert_equal "invalid", result["verdict"]
    assert_equal({ method: "POST", path: "/validate", body: { "email" => "ada@gmial.com" } }, sent[0])
  end

  def test_validate_with_mailbox_check_and_tenant
    sent = []
    validate_client(sent).validate("ada@acme.com", mailbox_check: true, tenant: "cust_1")

    assert_equal({ "email" => "ada@acme.com", "mailbox_check" => true, "tenant" => "cust_1" }, sent[0][:body])
  end

  def test_validate_batch
    sent = []
    validate_client(sent).validate_batch(["a@acme.com", "b@acme.com"], mailbox_check: true)

    assert_equal "/validate/batch", sent[0][:path]
    assert_equal({ "emails" => ["a@acme.com", "b@acme.com"], "mailbox_check" => true }, sent[0][:body])
  end

  def test_validate_error_raises
    client = Groundmail::Client.new(
      "gm_test_key",
      transport: lambda do |_method, _path, _body, _headers|
        raise Groundmail::Error.from_response(401, { "error" => { "message" => "Invalid API key" } })
      end
    )

    assert_raises(Groundmail::Error) { client.validate("a@b.com") }
  end

  def list_path(**params)
    paths = []
    client = Groundmail::Client.new(
      "gm_test_key",
      transport: lambda do |_method, path, _body, _headers|
        paths << path
        { "emails" => [] }
      end
    )
    client.emails.list(**params)
    paths.last
  end

  def test_emails_list_without_filters
    assert_equal "/emails", list_path
    assert_equal "/emails?limit=10", list_path(limit: 10)
    assert_equal "/emails?limit=10&cursor=c_1", list_path(limit: 10, cursor: "c_1")
  end

  def test_emails_list_encodes_plus_in_to
    assert_equal "/emails?to=a%2Bb%40x.com", list_path(to: "a+b@x.com")
  end

  def test_emails_list_repeats_tags_without_brackets
    assert_equal "/emails?tag=order_id%3Aord_123&tag=plan", list_path(tag: ["order_id:ord_123", "plan"])
    assert_equal "/emails?tag=plan", list_path(tag: "plan")
  end

  def test_emails_list_date_bounds
    assert_equal(
      "/emails?created_after=2026-12-01T09%3A30%3A00%2B01%3A00&created_before=2026-12-08T00%3A00%3A00Z",
      list_path(created_after: Time.new(2026, 12, 1, 9, 30, 0, "+01:00"), created_before: Time.utc(2026, 12, 8))
    )
    assert_equal(
      "/emails?created_after=2026-12-01&created_before=2026-12-02",
      list_path(created_after: Date.new(2026, 12, 1), created_before: "2026-12-02")
    )
  end

  def test_emails_list_sends_bools_and_remaining_filters
    assert_equal "/emails?test=true", list_path(test: true)
    assert_equal "/emails?test=false", list_path(test: false)
    assert_equal(
      "/emails?limit=5&tenant=cust_1&stream=product&status=bounced",
      list_path(limit: 5, status: "bounced", stream: "product", tenant: "cust_1")
    )
  end

  def received_client(sent, response: { "received_emails" => [] })
    Groundmail::Client.new(
      "gm_test_key",
      transport: lambda do |method, path, body, _headers|
        sent << { method: method, path: path, body: body }
        response
      end
    )
  end

  def received_list_path(**params)
    sent = []
    received_client(sent).received_emails.list(**params)
    assert_equal "GET", sent.last[:method]
    sent.last[:path]
  end

  def test_received_emails_list_without_filters
    assert_equal "/received-emails", received_list_path
    assert_equal "/received-emails?limit=10&cursor=c_1", received_list_path(limit: 10, cursor: "c_1")
  end

  def test_received_emails_list_maps_each_filter
    assert_equal "/received-emails?domain=acme.com", received_list_path(domain: "acme.com")
    assert_equal "/received-emails?in_reply_to_email=msg_1", received_list_path(in_reply_to_email: "msg_1")
    assert_equal "/received-emails?to=support%2Bbilling%40acme.com", received_list_path(to: "support+billing@acme.com")
    assert_equal "/received-emails?from=ada%2Bx%40example.com", received_list_path(from: "ada+x@example.com")
    assert_equal(
      "/received-emails?received_after=2026-12-01&received_before=2026-12-02",
      received_list_path(received_after: "2026-12-01", received_before: "2026-12-02")
    )
  end

  def test_received_emails_list_date_bounds
    assert_equal(
      "/received-emails?received_after=2026-12-01T09%3A30%3A00%2B01%3A00&received_before=2026-12-08",
      received_list_path(received_after: Time.new(2026, 12, 1, 9, 30, 0, "+01:00"), received_before: Date.new(2026, 12, 8))
    )
  end

  def test_received_emails_get_encodes_the_id
    sent = []
    result = received_client(sent, response: { "received_email" => { "id" => "inb_a/b" } }).received_emails.get("inb_a/b")

    assert_equal "inb_a/b", result["received_email"]["id"]
    assert_equal({ method: "GET", path: "/received-emails/inb_a%2Fb", body: nil }, sent[0])
  end

  def test_received_emails_retry_forward
    sent = []
    result = received_client(sent, response: { "ok" => true }).received_emails.retry_forward("inb_1")

    assert_equal({ "ok" => true }, result)
    assert_equal({ method: "POST", path: "/received-emails/inb_1/forward/retry", body: nil }, sent[0])
  end

  def test_received_emails_list_validation_error_raises
    client = Groundmail::Client.new(
      "gm_test_key",
      transport: lambda do |_method, _path, _body, _headers|
        raise Groundmail::Error.from_response(
          400, { "error" => { "message" => "received_after must be an ISO 8601 date", "code" => "validation_error" } }
        )
      end
    )

    error = assert_raises(Groundmail::Error) { client.received_emails.list(received_after: "yesterday") }
    assert_equal 400, error.status
    assert_equal "validation_error", error.error_code
  end
end
