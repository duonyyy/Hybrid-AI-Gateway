# M1 handoff

Read README.md to run the included Windows or Linux binary. The default start
scripts use explicit synthetic fixture mode. Native mode without an environment
setting is disabled. Docker Compose is an alternative source-build path.

M1 code has passed the checks recorded in M1_REPORT.md and evidence/m1/. OpenAPI is
aligned with the transport; SDK dependencies are pinned. The selected official
OpenAI SDK provides generic HTTP/SSE for the provider codecs. See the implementation
decision document for the evaluated native-provider SDK alternatives.

Windows execution, Docker execution, real cloud calls, independent review and full
prerequisite/production gates remain outside this local verification. Source and
binary checksums are included. Stop here at M1.
