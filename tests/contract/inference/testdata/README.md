// M1-T03. Isolated inference API and streaming implementation.

# M1-T03 controlled fixtures

All wire payloads are synthetic inline strings in api_test.go and streaming_test.go.
No production credentials, user prompts or external cloud endpoints are used.

The integration constructs an OpenAI adapter against httptest.Server, wraps it in
an explicit fixture backend and serves only an isolated HTTP test server. The
production service constructor has no backend and returns inference_disabled.

Coverage includes byte-fragmented UTF-8 SSE, tool-call deltas, usage with measured
zero input, unknown usage, terminal framing and cancellation after disconnect.
The companion inference and streaming unit tests cover invalid requests, body and
frame bounds, header/body/flush commitment, idle cancellation and failure paths.

Tests have been authored and have not been executed at the user's instruction.
