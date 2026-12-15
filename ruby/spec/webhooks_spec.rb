# frozen_string_literal: true

require "minitest/autorun"
require "groundmail"

class WebhooksTest < Minitest::Test
  # The shared vector, signed by the Node SDK: every SDK's tests assert these same literals.
  SECRET = "whsec_shared_test_vector"
  BODY = '{"type":"email.delivered","created_at":"2026-12-15T12:00:00.000Z","data":{"email_id":"msg_vector_1","to":["ada@example.com"]}}'
  TIMESTAMP = 1_765_800_000
  SIGNATURE = "01c682240da9a327af1aa8d1bc9f925a7c6f79106ba0f1bf2f53f2f4a0281a4c"
  HEADER = "t=#{TIMESTAMP},v1=#{SIGNATURE}"

  def verify(header, secret: SECRET, payload: BODY, now: TIMESTAMP, **options)
    Groundmail::Webhooks.verify_signature(secret: secret, payload: payload, header: header, now: now, **options)
  end

  def test_signs_the_shared_vector
    assert_equal SIGNATURE, Groundmail::Webhooks.sign(secret: SECRET, payload: BODY, timestamp: TIMESTAMP)
    assert_equal HEADER, Groundmail::Webhooks.build_header(secret: SECRET, payload: BODY, timestamp: TIMESTAMP)
  end

  def test_verifies_the_shared_vector_at_its_timestamp
    assert_equal true, verify(HEADER)
  end

  def test_accepts_spaces_after_commas
    assert_equal true, verify("t=#{TIMESTAMP}, v1=#{SIGNATURE}")
  end

  def test_accepts_up_to_the_tolerance
    assert_equal true, verify(HEADER, now: TIMESTAMP + 300)
    assert_equal true, verify(HEADER, now: TIMESTAMP - 300)
    assert_equal false, verify(HEADER, now: TIMESTAMP + 11, tolerance: 10)
  end

  def test_rejects_without_raising
    cases = {
      "tampered body" => -> { verify(HEADER, payload: "#{BODY} ") },
      "wrong secret" => -> { verify(HEADER, secret: "whsec_wrong") },
      "301s late" => -> { verify(HEADER, now: TIMESTAMP + 301) },
      "301s early" => -> { verify(HEADER, now: TIMESTAMP - 301) },
      "no header" => -> { verify(nil) },
      "empty header" => -> { verify("") },
      "malformed header" => -> { verify("garbage") },
      "only separators" => -> { verify(",,,=,") },
      "missing t" => -> { verify("v1=#{SIGNATURE}") },
      "missing v1" => -> { verify("t=#{TIMESTAMP}") },
      "non-numeric t" => -> { verify("t=abc,v1=#{SIGNATURE}") },
      "zero t" => -> { verify("t=0,v1=#{SIGNATURE}", now: 0) },
      "short signature" => -> { verify("t=#{TIMESTAMP},v1=#{SIGNATURE[0..-3]}") },
      "long signature" => -> { verify("t=#{TIMESTAMP},v1=#{SIGNATURE}00") },
      "non-hex signature" => -> { verify("t=#{TIMESTAMP},v1=#{'z' * 64}") },
      "huge t" => -> { verify("t=#{'9' * 10_000},v1=#{SIGNATURE}") }
    }
    cases.each { |name, check| assert_equal false, check.call, name }
  end

  def test_uses_the_real_clock_by_default
    fresh = Groundmail::Webhooks.build_header(secret: SECRET, payload: BODY)
    assert_equal true, Groundmail::Webhooks.verify_signature(secret: SECRET, payload: BODY, header: fresh)
    assert_equal false, Groundmail::Webhooks.verify_signature(secret: SECRET, payload: BODY, header: HEADER)
  end

  def test_secure_compare
    assert Groundmail::Webhooks.secure_compare("abc", "abc")
    refute Groundmail::Webhooks.secure_compare("abc", "abd")
    refute Groundmail::Webhooks.secure_compare("abc", "abcd")
    assert Groundmail::Webhooks.xor_compare(SIGNATURE, SIGNATURE.dup)
    refute Groundmail::Webhooks.xor_compare(SIGNATURE, SIGNATURE.reverse)
    refute Groundmail::Webhooks.xor_compare("abc", "abcd")
  end

  def test_client_webhooks_verify
    client = Groundmail::Client.new("gm_test_key", transport: ->(*) { {} })
    assert_equal true, client.webhooks.verify(secret: SECRET, payload: BODY, header: HEADER, now: TIMESTAMP)
    assert_equal false, client.webhooks.verify(secret: SECRET, payload: BODY, header: HEADER, now: TIMESTAMP + 301)
  end
end
