# frozen_string_literal: true

require "date"
require "time"

module Groundmail
  # Date filters for list endpoints: a Time/DateTime as RFC 3339 with its offset,
  # a Date as YYYY-MM-DD, a String as given.
  module DateBounds
    private

    def iso_bound(value)
      return nil if value.nil? || value.to_s.empty?
      return value.iso8601 if value.is_a?(Time) || value.is_a?(DateTime) || value.is_a?(Date)

      value.to_s
    end
  end

  class EmailsResource
    include DateBounds

    def initialize(http)
      @http = http
    end

    # Lists sent emails, newest first. Filters combine with AND. tag: is
    # "name:value" or "name", or an Array of them (an email must have all).
    # created_after: (inclusive) and created_before: (exclusive) take an ISO 8601
    # String, a Date (midnight UTC) or a Time/DateTime (sent as RFC 3339 with its offset).
    def list(limit: nil, cursor: nil, to: nil, status: nil, tag: nil, created_after: nil, created_before: nil,
             test: nil, stream: nil, tenant: nil)
      tags = Array(tag).reject { |t| t.nil? || t.to_s.empty? }
      params = {
        "limit" => limit,
        "cursor" => cursor,
        "test" => test,
        "tenant" => tenant,
        "stream" => stream,
        "status" => status,
        "to" => to,
        "tag" => tags.empty? ? nil : tags,
        "created_after" => iso_bound(created_after),
        "created_before" => iso_bound(created_before)
      }
      @http.request("GET", "/emails#{@http.query(params)}")
    end

    def get(email_id)
      @http.request("GET", "/emails/#{URI.encode_www_form_component(email_id)}")
    end

    def send(from: nil, to: nil, **params)
      params["from"] = from if from
      params["to"] = to if to
      body = serialize_send_params(params)
      headers = {}
      idempotency_key =
        params["idempotency_key"] || params[:idempotency_key] ||
        params["idempotencyKey"] || params[:idempotencyKey]
      headers["Idempotency-Key"] = idempotency_key.to_s if idempotency_key

      @http.request("POST", "/emails", body: body, headers: headers)
    end

    def batch(emails)
      serialized = emails.map { |email| serialize_send_params(email) }
      @http.request("POST", "/emails/batch", body: { "emails" => serialized })
    end

    def cancel(email_id)
      @http.request("PATCH", "/emails/#{URI.encode_www_form_component(email_id)}", body: { "cancel" => true })
    end

    def resend(email_id)
      @http.request("POST", "/emails/#{URI.encode_www_form_component(email_id)}/resend")
    end

    def test_webhook(**params)
      @http.request("POST", "/emails/test", body: params)
    end

    def insights(window: "30d")
      @http.request("GET", "/deliverability#{@http.query({ "window" => window })}")
    end

    private

    def serialize_send_params(params)
      body = {
        "from" => params["from"] || params[:from],
        "to" => params["to"] || params[:to]
      }

      %w[subject html text reply_to replyTo cc bcc tags headers tag template attachments category tenant].each do |key|
        value = params[key] || params[key.to_sym]
        next if value.nil?

        mapped = key == "replyTo" ? "reply_to" : key
        body[mapped] = value
      end

      body["html"] = params["htmlBody"] || params[:htmlBody] if params["htmlBody"] || params[:htmlBody]
      body["text"] = params["textBody"] || params[:textBody] if params["textBody"] || params[:textBody]
      body["scheduled_at"] = params["scheduled_at"] || params[:scheduled_at] if params["scheduled_at"] || params[:scheduled_at]
      body["scheduled_at"] ||= params["scheduledAt"] || params[:scheduledAt]
      body["unsubscribe"] = params["unsubscribe"] || params[:unsubscribe] if params.key?("unsubscribe") || params.key?(:unsubscribe)

      body
    end
  end

  class ReceivedEmailsResource
    include DateBounds

    def initialize(http)
      @http = http
    end

    # Lists received emails, newest first. Filters combine with AND. domain: is a
    # receiving domain, in_reply_to_email: the id of a sent email the message
    # replies to, to: a recipient address and from: the sender address.
    # received_after: (inclusive) and received_before: (exclusive) take an ISO 8601
    # String, a Date (midnight UTC) or a Time/DateTime (sent as RFC 3339 with its offset).
    def list(limit: nil, cursor: nil, domain: nil, in_reply_to_email: nil, to: nil, from: nil,
             received_after: nil, received_before: nil)
      params = {
        "limit" => limit,
        "cursor" => cursor,
        "domain" => domain,
        "in_reply_to_email" => in_reply_to_email,
        "to" => to,
        "from" => from,
        "received_after" => iso_bound(received_after),
        "received_before" => iso_bound(received_before)
      }
      @http.request("GET", "/received-emails#{@http.query(params)}")
    end

    def get(received_email_id)
      @http.request("GET", "/received-emails/#{URI.encode_www_form_component(received_email_id)}")
    end

    # Sends a routed email to its route's URL or forwarding address again.
    def retry_forward(received_email_id)
      @http.request("POST", "/received-emails/#{URI.encode_www_form_component(received_email_id)}/forward/retry")
    end
  end

  class DomainsResource
    def initialize(http)
      @http = http
    end

    def list(limit: nil, cursor: nil, inbound_enabled: nil)
      @http.request(
        "GET",
        "/domains#{@http.query({ "limit" => limit, "cursor" => cursor, "inbound_enabled" => inbound_enabled })}"
      )
    end

    def get(id_or_name)
      @http.request("GET", "/domains/#{URI.encode_www_form_component(id_or_name)}")
    end

    def create(name, inbound_enabled: nil)
      body = { "name" => name }
      body["inbound_enabled"] = inbound_enabled unless inbound_enabled.nil?
      @http.request("POST", "/domains", body: body)
    end

    def verify(id_or_name)
      @http.request("POST", "/domains/#{URI.encode_www_form_component(id_or_name)}", body: { "action" => "verify" })
    end

    def apply(id_or_name, provider: "cloudflare", credentials: nil)
      body = { "action" => "apply", "provider" => provider }
      body["credentials"] = credentials if credentials
      @http.request("POST", "/domains/#{URI.encode_www_form_component(id_or_name)}", body: body)
    end

    def update(id_or_name, **params)
      @http.request("PATCH", "/domains/#{URI.encode_www_form_component(id_or_name)}", body: params)
    end

    def delete(id_or_name)
      @http.request("DELETE", "/domains/#{URI.encode_www_form_component(id_or_name)}")
    end
  end

  # The delivery log of one webhook endpoint: every event sent to it, kept 30 days.
  class WebhookDeliveriesResource
    def initialize(http)
      @http = http
    end

    # A page of deliveries, newest first ("deliveries", "has_more", "next_cursor").
    # Filters combine with AND: status: (e.g. "failed"), event: (e.g. "email.bounced"),
    # email_id:, q: (an exact email id or part of a recipient address) and test:
    # (false leaves out test events). Filters left as nil are not sent.
    def list(webhook_id, status: nil, event: nil, email_id: nil, q: nil, test: nil, limit: nil, cursor: nil)
      params = {
        "limit" => limit,
        "cursor" => cursor,
        "status" => status,
        "event" => event,
        "email_id" => blank_to_nil(email_id),
        "q" => blank_to_nil(q),
        "test" => test
      }
      @http.request("GET", "#{WebhooksResource.path(webhook_id, "deliveries")}#{@http.query(params)}")
    end

    # One delivery ("delivery") with every attempt, the payload sent and what your server replied.
    def get(webhook_id, delivery_id)
      @http.request("GET", WebhooksResource.path(webhook_id, "deliveries", delivery_id))
    end

    # Sends the same payload again as a new delivery, signed afresh, and returns the new
    # "delivery". The original delivery is unchanged.
    def resend(webhook_id, delivery_id)
      @http.request("POST", WebhooksResource.path(webhook_id, "deliveries", delivery_id, "resend"))
    end

    private

    def blank_to_nil(value)
      value.nil? || value.to_s.empty? ? nil : value
    end
  end

  class WebhooksResource
    attr_reader :deliveries

    # "/webhooks/<id>/...", each part percent-encoded so "wh/1" stays one segment ("wh%2F1").
    # A space becomes %20, not the form-encoding "+", which a path would read as a literal plus.
    def self.path(webhook_id, *rest)
      parts = [webhook_id, *rest].map { |part| URI.encode_www_form_component(part.to_s).gsub("+", "%20") }
      ["/webhooks", *parts].join("/")
    end

    def initialize(http)
      @http = http
      @deliveries = WebhookDeliveriesResource.new(http)
    end

    def list(limit: nil, cursor: nil)
      @http.request("GET", "/webhooks#{@http.query({ "limit" => limit, "cursor" => cursor })}")
    end

    def get(webhook_id)
      @http.request("GET", "/webhooks/#{URI.encode_www_form_component(webhook_id)}")
    end

    def create(**params)
      @http.request("POST", "/webhooks", body: params)
    end

    def update(webhook_id, **params)
      @http.request("PATCH", "/webhooks/#{URI.encode_www_form_component(webhook_id)}", body: params)
    end

    # Replaces the endpoint's signing secret and returns "webhook" and the new "secret".
    # The new secret is returned only once. The old one stops working immediately,
    # including for retries already queued, so update your receiver right away and
    # resend any deliveries that failed in between. Each call makes another new secret.
    def rotate_secret(webhook_id)
      @http.request("POST", WebhooksResource.path(webhook_id, "secret"))
    end

    def delete(webhook_id)
      @http.request("DELETE", "/webhooks/#{URI.encode_www_form_component(webhook_id)}")
    end

    # Checks a Groundmail-Signature header against the raw request body; see
    # Groundmail::Webhooks.verify_signature.
    def verify(secret:, payload:, header:, tolerance: Webhooks::DEFAULT_TOLERANCE, now: nil)
      Webhooks.verify_signature(secret: secret, payload: payload, header: header, tolerance: tolerance, now: now)
    end
  end

  class TemplatesResource
    def initialize(http)
      @http = http
    end

    def list(limit: nil, cursor: nil, status: nil)
      @http.request(
        "GET",
        "/templates#{@http.query({ "limit" => limit, "cursor" => cursor, "status" => status })}"
      )
    end

    def get(id_or_alias)
      @http.request("GET", "/templates/#{URI.encode_www_form_component(id_or_alias)}")
    end

    def create(**params)
      @http.request("POST", "/templates", body: params)
    end

    def update(id_or_alias, **params)
      @http.request("PATCH", "/templates/#{URI.encode_www_form_component(id_or_alias)}", body: params)
    end

    def delete(id_or_alias)
      @http.request("DELETE", "/templates/#{URI.encode_www_form_component(id_or_alias)}")
    end

    def publish(id_or_alias)
      @http.request("POST", "/templates/#{URI.encode_www_form_component(id_or_alias)}", body: { "action" => "publish" })
    end
  end

  class SuppressionsResource
    def initialize(http)
      @http = http
    end

    def list(limit: nil, cursor: nil, email: nil)
      @http.request(
        "GET",
        "/suppressions#{@http.query({ "limit" => limit, "cursor" => cursor, "email" => email })}"
      )
    end

    def create(**params)
      @http.request("POST", "/suppressions", body: params)
    end

    def remove(id_or_email)
      if id_or_email.include?("@")
        return @http.request("DELETE", "/suppressions#{@http.query({ "email" => id_or_email })}")
      end

      @http.request("DELETE", "/suppressions/#{URI.encode_www_form_component(id_or_email)}")
    end
  end
end
