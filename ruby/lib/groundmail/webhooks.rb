# frozen_string_literal: true

require "openssl"

module Groundmail
  # Verify the Groundmail-Signature header on webhook requests (and sign payloads for tests).
  #
  # The header is "t=<unix seconds>,v1=<hex>", where v1 is the hex HMAC-SHA256 of
  # "#{t}.#{raw_body}" keyed with the endpoint's signing secret.
  module Webhooks
    # How far the header's timestamp may be from now, either way, before a request counts as a replay.
    DEFAULT_TOLERANCE = 300
    # 15 digits covers any real unix time and keeps Integer() cheap.
    TIMESTAMP_PATTERN = /\A[0-9]{1,15}\z/
    # 64 hex characters: a SHA-256 digest.
    SIGNATURE_PATTERN = /\A[0-9a-fA-F]{64}\z/

    module_function

    # Returns the hex v1 signature for payload at timestamp (unix seconds).
    def sign(secret:, payload:, timestamp:)
      message = "#{timestamp}.".b + payload.to_s.b
      OpenSSL::HMAC.hexdigest("SHA256", secret.to_s, message)
    end

    # Returns a Groundmail-Signature header value, for testing your own receiver.
    def build_header(secret:, payload:, timestamp: Time.now.to_i)
      "t=#{timestamp},v1=#{sign(secret: secret, payload: payload, timestamp: timestamp)}"
    end

    # Checks a Groundmail-Signature header against the raw request body
    # (request.raw_post in Rails), not parsed and re-serialized JSON. Returns false,
    # never raises, for a missing or malformed header, a timestamp more than
    # tolerance seconds from now (default: the current time) in either direction,
    # or a signature that doesn't match.
    def verify_signature(secret:, payload:, header:, tolerance: DEFAULT_TOLERANCE, now: nil)
      return false if header.nil? || header.empty?

      parts = {}
      header.split(",").each do |part|
        key, separator, value = part.strip.partition("=")
        parts[key] = value unless separator.empty?
      end
      raw_timestamp = parts["t"].to_s
      signature = parts["v1"].to_s
      return false unless TIMESTAMP_PATTERN.match?(raw_timestamp) && SIGNATURE_PATTERN.match?(signature)

      timestamp = Integer(raw_timestamp, 10)
      return false if timestamp.zero?

      current = now.nil? ? Time.now.to_i : now.to_i
      return false if (current - timestamp).abs > tolerance

      secure_compare(signature, sign(secret: secret, payload: payload, timestamp: timestamp))
    end

    # Constant-time comparison of two strings of the same length.
    def secure_compare(given, expected)
      return false unless given.bytesize == expected.bytesize
      return OpenSSL.fixed_length_secure_compare(given, expected) if OpenSSL.respond_to?(:fixed_length_secure_compare)

      xor_compare(given, expected)
    end

    # Fallback for OpenSSL gems without fixed_length_secure_compare: looks at every
    # byte, so the time taken doesn't reveal where the strings differ.
    def xor_compare(given, expected)
      return false unless given.bytesize == expected.bytesize

      result = 0
      given.bytes.zip(expected.bytes) { |a, b| result |= a ^ b }
      result.zero?
    end
  end
end
