# M1 implementation and local verification

The current implementation covers T01 canonical contracts, T02 provider adapters
and T03 streaming/API, together with a local runtime and downloadable binaries.
All local code checks recorded in this delivery passed. Status remains
IMPLEMENTED_UNVERIFIED under repository completion policy because full M0 closure
and independent review are not part of this local evidence.

## Verified commands

- format exited 0 with evidence in evidence/m1/format.log
- modules exited 0 with evidence in evidence/m1/modules.log
- build exited 0 with evidence in evidence/m1/build.log
- vet exited 0 with evidence in evidence/m1/vet.log
- unit exited 0 with evidence in evidence/m1/unit.log
- race exited 0 with evidence in evidence/m1/race.log
- linux_binary exited 0 with evidence in evidence/m1/linux_binary.log
- healthcheck_binary exited 0 with evidence in evidence/m1/healthcheck_binary.log
- windows_binary exited 0 with evidence in evidence/m1/windows_binary.log

The uncached JSON test run recorded 134 passing test/subtest events in
8 packages containing tests. This includes nested test cases. Race-detector
execution also passed. Raw outputs are retained in evidence/m1/.

The compiled Linux amd64 gateway was started as a process in fixture and disabled
modes. Health/readiness, healthcheck binary, chat with unknown usage, synthetic
embeddings, SSE completion, unsupported-field rejection, disabled dispatch and
clean SIGTERM were checked. evidence/m1/smoke.json contains the case results.

The release ZIP was extracted into a fresh directory. Its binary checksums,
start.sh startup, readiness, chat and SIGTERM exit were checked successfully.
The result is recorded in evidence/m1/extracted-release.json.

## T01

Canonical contracts remain provider-SDK independent. Presence-aware usage,
capability intersection, checked context/output limits, strict JSON, schema
vocabulary validation, local schema references, dispatch certainty and independent
stream finish/usage/terminal state are covered. External JSON Schema references
are blocked through an empty loader. Structured-output names and strict settings
are preserved where supported.

OpenAPI 3.1 now documents actual OpenAI-compatible request, completion, embeddings,
error and SSE chunk schemas separately from domain contracts. HTTP paths use the
transport schemas. Contract tests validate actual handler output against these
schemas.

## T02

Official OpenAI Go SDK v3.111.0 is the single selected generic HTTP/SSE execution
layer for all protocol codecs. The previous manual SSE scanner was removed.
Anthropic, Gemini, OpenAI and compatible codecs retain their wire translations.
Compatible tests cover vLLM, SGLang, Ollama /v1 and generic OpenAI-compatible modes.
Native Ollama /api is outside this adapter dialect.

SDK retries are zero and a guarded transport prevents a second dispatch even if
an SDK path attempts it. Selected origin and credential headers are fixed. Ambient
SDK keys and headers, redirects, GetBody replay and fallback are excluded from the
outbound path. Upstream bodies have a cumulative byte budget. Stream truncation at
EOF is detected before Gemini's EOF-success normalization. Tests count actual
upstream requests on 429/502/503, timeout, cancellation and malformed streams.

The downloaded Anthropic and GenAI SDKs were evaluated and are not retained as
unused dependencies. docs/M1_IMPLEMENTATION_DECISIONS.md records why one generic
SDK execution layer with raw-response normalization was selected. Dependency
versions and checksums are recorded in go.mod/go.sum.

## T03

Strict bounded request handling, normalized errors, SSE encoding, synchronous
backpressure, read/write/idle deadlines and cancellation are implemented. Headers,
body attempts and flush commit the response. Precommit failures use HTTP JSON.
Postcommit failures emit an error frame and close without [DONE]. A successful
terminal marker is deferred until the adapter returns successfully. Missing usage
remains unknown, independent of inference completion or accounting.

## Downloaded runtime

start.cmd prefers the included Windows amd64 binary. start.sh prefers the Linux
amd64 binary. Both explicitly select fixture mode unless an existing mode is set.
No Docker or Go install is required for those included native architectures.
Other architectures can use Go 1.26 or Docker Compose. The Dockerfile downloads
pinned Go modules using go.mod and go.sum. README includes full startup examples.

## Remaining verification boundaries

- Docker image and Compose execution were not run because this environment has no Docker engine.
- Windows amd64 binary was cross-built successfully and has not been executed on Windows.
- No real cloud API calls or charges were made. Provider verification uses controlled HTTP fixtures.
- Full M0 prerequisite closure, independent review and production M2-M5/M8 gates remain pending.
- The local application exposes only disabled and synthetic fixture modes. Real billable dispatch is unavailable.

An initial build/vet attempt encountered an unrelated enclosing Git-workspace VCS
status error. Archive build commands now disable VCS stamping, and the final
recorded build/vet/binary commands passed. These local checks establish the current
runnable fixture implementation; they do not close unrelated milestone criteria.
