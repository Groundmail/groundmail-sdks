# frozen_string_literal: true

require "json"
require "net/http"
require "uri"

module Groundmail
  # A downloaded file: its exact bytes (a binary String), content type and the
  # sender's filename (nil when the response names none).
  RawResponse = Struct.new(:content, :content_type, :filename, keyword_init: true) do
    def size
      content.bytesize
    end
  end

  class HttpClient
    DEFAULT_API_BASE_URL = "https://api.groundmail.dev"

    # What a transport returns when it needs to give request_bytes a status or
    # headers. headers is a Hash with lower-case names ("content-type",
    # "content-disposition"). A transport may also return a plain String (the bytes
    # of a 200 response), or raise Groundmail::Error itself, as it does for request.
    TransportResponse = Struct.new(:status, :body, :headers, keyword_init: true)

    ENCODED_FILENAME = /filename\*=UTF-8''([^;]+)/i
    PLAIN_FILENAME = /filename="([^"]*)"/i

    # Builds a client that sends no Authorization header, for the few calls that
    # need no key (creating an instant mailbox).
    def self.anonymous(base_url: DEFAULT_API_BASE_URL, transport: nil)
      client = allocate
      client.send(:configure, nil, base_url, transport)
      client
    end

    # The filename from a Content-Disposition header, preferring the UTF-8 form;
    # nil without one.
    def self.filename_from_disposition(disposition)
      return nil if disposition.nil? || disposition.empty?

      encoded = disposition[ENCODED_FILENAME, 1]
      if encoded
        begin
          # A literal "+" in the header is a plus, not a space as in form data.
          decoded = URI.decode_www_form_component(encoded.strip.gsub("+", "%2B"), Encoding::UTF_8)
          return decoded if decoded.valid_encoding?
        rescue ArgumentError
          # Malformed percent-encoding: fall through to the plain form.
        end
      end
      disposition[PLAIN_FILENAME, 1]
    end

    def initialize(api_key, base_url: DEFAULT_API_BASE_URL, transport: nil)
      raise ArgumentError, "Groundmail API key must start with gm_" unless api_key.start_with?("gm_")

      configure(api_key, base_url, transport)
    end

    # Sends a JSON request and returns the parsed JSON body ({} when empty).
    # timeout: is the read timeout in seconds for this request only; left out,
    # Net::HTTP's default applies, as before.
    def request(method, path, body: nil, headers: {}, timeout: nil)
      request_headers = build_headers(headers)
      return @transport.call(method, path, body, request_headers) if @transport

      json_response(perform(method, path, body && JSON.generate(body), request_headers, timeout))
    end

    # Sends data as the body, byte for byte, with the given Content-Type, and returns
    # the parsed JSON response ({} when empty). For bodies that aren't plain JSON,
    # such as a CSV file, or JSON already encoded a particular way. Auth, User-Agent
    # and error mapping are the same as request. A transport is given data as the body.
    def request_raw(method, path, data:, content_type:, headers: {}, timeout: nil)
      request_headers = build_headers(headers.merge("Content-Type" => content_type))
      return @transport.call(method, path, data, request_headers) if @transport

      json_response(perform(method, path, data, request_headers, timeout))
    end

    # Sends a request and returns the body undecoded, as a Groundmail::RawResponse.
    # For downloads: the bytes may be any file, so they are never parsed as JSON or
    # read as text. Auth, User-Agent and error mapping are the same as request.
    def request_bytes(method, path, headers: {}, timeout: nil)
      request_headers = build_headers(headers)
      if @transport
        result = @transport.call(method, path, nil, request_headers)
        result = TransportResponse.new(status: 200, body: result, headers: {}) unless result.is_a?(TransportResponse)
        return raw_response(result.status.to_i, result.body.to_s, result.headers || {})
      end

      response = perform(method, path, nil, request_headers, timeout)
      raw_response(
        response.code.to_i,
        response.body.to_s,
        { "content-type" => response["Content-Type"], "content-disposition" => response["Content-Disposition"] }
      )
    end

    def query(params)
      filtered = params.compact
      return "" if filtered.empty?

      "?#{URI.encode_www_form(filtered)}"
    end

    private

    def configure(api_key, base_url, transport)
      @api_key = api_key
      @base_url = base_url.chomp("/")
      @transport = transport
    end

    def build_headers(headers)
      defaults = {
        "Content-Type" => "application/json",
        # Tells our SDK from a plain HTTP call.
        "User-Agent" => "groundmail-ruby/#{VERSION} ruby/#{RUBY_VERSION}"
      }
      defaults = { "Authorization" => "Bearer #{@api_key}" }.merge(defaults) if @api_key
      defaults.merge(headers)
    end

    # payload is the body already encoded (a String), or nil for none.
    def perform(method, path, payload, request_headers, timeout)
      uri = URI.parse("#{@base_url}#{path}")
      http = Net::HTTP.new(uri.host, uri.port)
      http.use_ssl = uri.scheme == "https"
      http.read_timeout = timeout if timeout

      request_class = Net::HTTP.const_get(method.capitalize)
      request = request_class.new(uri.request_uri)
      request_headers.each { |key, value| request[key] = value }
      request.body = payload if payload

      http.request(request)
    end

    def json_response(response)
      parsed = response.body.to_s.empty? ? {} : JSON.parse(response.body)

      raise Error.from_response(response.code.to_i, parsed) if response.code.to_i >= 400

      parsed
    end

    def raw_response(status, body, headers)
      if status >= 400
        parsed =
          begin
            body.empty? ? {} : JSON.parse(body)
          rescue JSON::ParserError
            {}
          end
        raise Error.from_response(status, parsed)
      end

      header = ->(name) { headers[name] || headers[name.split("-").map(&:capitalize).join("-")] }
      RawResponse.new(
        content: body.b,
        content_type: header.call("content-type"),
        filename: self.class.filename_from_disposition(header.call("content-disposition"))
      )
    end
  end
end
