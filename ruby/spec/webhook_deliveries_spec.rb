# frozen_string_literal: true

require "json"
require "minitest/autorun"
require "minitest/mock"
require "groundmail"

class WebhookDeliveriesTest < Minitest::Test
  # Ids go into the path: "/" and a space must stay inside one segment.
  WEBHOOK = "wh/1"
  ENCODED_WEBHOOK = "wh%2F1"
  DELIVERY = "del/9 x"
  ENCODED_DELIVERY = "del%2F9%20x"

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

  def test_client_has_webhook_deliveries
    assert_instance_of Groundmail::WebhookDeliveriesResource, client([]).webhooks.deliveries
  end

  def test_rotate_secret_posts_and_returns_webhook_and_secret
    sent = []
    response = { "webhook" => { "id" => "wh_1", "url" => "https://example.com/hook" }, "secret" => "whsec_new" }
    result = client(sent, response).webhooks.rotate_secret(WEBHOOK)

    assert_call({ method: "POST", path: "/webhooks/#{ENCODED_WEBHOOK}/secret", body: nil }, sent[0])
    assert_equal "Bearer gm_test_key", sent[0][:headers]["Authorization"]
    assert_equal({ "id" => "wh_1", "url" => "https://example.com/hook" }, result["webhook"])
    assert_equal "whsec_new", result["secret"]
  end

  def test_list_sends_every_filter
    sent = []
    page = { "deliveries" => [{ "id" => "del_1", "status" => "failed" }], "has_more" => true, "next_cursor" => "cur_2" }
    result = client(sent, page).webhooks.deliveries.list(
      WEBHOOK,
      status: "failed", event: "email.bounced", email_id: "msg_1", q: "ada@example.com", test: false,
      limit: 25, cursor: "cur_1"
    )

    assert_call(
      {
        method: "GET",
        path: "/webhooks/#{ENCODED_WEBHOOK}/deliveries" \
              "?limit=25&cursor=cur_1&status=failed&event=email.bounced&email_id=msg_1&q=ada%40example.com&test=false",
        body: nil
      },
      sent[0]
    )
    assert_equal [{ "id" => "del_1", "status" => "failed" }], result["deliveries"]
    assert_equal "cur_2", result["next_cursor"]
  end

  def test_list_sends_test_true
    sent = []
    client(sent, { "deliveries" => [] }).webhooks.deliveries.list(WEBHOOK, test: true)

    assert_equal "/webhooks/#{ENCODED_WEBHOOK}/deliveries?test=true", sent[0][:path]
  end

  def test_list_without_filters_sends_no_query_and_returns_an_empty_page
    sent = []
    page = { "deliveries" => [], "has_more" => false, "next_cursor" => nil }
    result = client(sent, page).webhooks.deliveries.list(WEBHOOK)

    assert_equal "/webhooks/#{ENCODED_WEBHOOK}/deliveries", sent[0][:path]
    assert_equal [], result["deliveries"]
    assert_nil result["next_cursor"]
  end

  def test_list_skips_empty_string_filters
    sent = []
    client(sent, { "deliveries" => [] }).webhooks.deliveries.list(WEBHOOK, q: "", email_id: "")

    assert_equal "/webhooks/#{ENCODED_WEBHOOK}/deliveries", sent[0][:path]
  end

  def test_get_encodes_both_ids
    sent = []
    response = { "delivery" => { "id" => "del_9", "attempts" => [{ "status_code" => 500 }] } }
    result = client(sent, response).webhooks.deliveries.get(WEBHOOK, DELIVERY)

    assert_call({ method: "GET", path: "/webhooks/#{ENCODED_WEBHOOK}/deliveries/#{ENCODED_DELIVERY}", body: nil }, sent[0])
    assert_equal response, result
  end

  def test_resend_posts_and_returns_the_new_delivery
    sent = []
    response = { "delivery" => { "id" => "del_10", "status" => "pending" } }
    result = client(sent, response).webhooks.deliveries.resend(WEBHOOK, DELIVERY)

    assert_call(
      { method: "POST", path: "/webhooks/#{ENCODED_WEBHOOK}/deliveries/#{ENCODED_DELIVERY}/resend", body: nil },
      sent[0]
    )
    assert_equal response, result
  end

  def test_not_found_raises_groundmail_error
    calls = {
      "rotate_secret" => ->(c) { c.webhooks.rotate_secret(WEBHOOK) },
      "list" => ->(c) { c.webhooks.deliveries.list(WEBHOOK) },
      "get" => ->(c) { c.webhooks.deliveries.get(WEBHOOK, DELIVERY) },
      "resend" => ->(c) { c.webhooks.deliveries.resend(WEBHOOK, DELIVERY) }
    }
    calls.each do |name, call|
      response = FakeResponse.new("404", '{"error":{"message":"Delivery not found","code":"not_found"}}', {})
      http = FakeHttp.new(response)
      groundmail = Groundmail::Client.new("gm_test_key")

      error = Net::HTTP.stub(:new, http) { assert_raises(Groundmail::Error, name) { call.call(groundmail) } }
      assert_equal 404, error.status, name
      assert_equal "not_found", error.error_code, name
      assert_equal "Delivery not found", error.message, name
      assert_match %r{\A/webhooks/#{ENCODED_WEBHOOK}/}, http.requests[0].path, name
    end
  end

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
