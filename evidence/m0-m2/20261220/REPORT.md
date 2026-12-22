# Kiểm chứng và sửa M0–M2 — 20/12/2026

**Kết luận nghiệm thu: CHƯA ĐỦ ĐIỀU KIỆN NGHIỆM THU.** Không milestone nào được chuyển sang `COMPLETED_VERIFIED`. Review độc lập và xác nhận nghiệm thu tiên quyết còn mở; workflow GitHub Actions của working tree chưa được chạy trên hosted runner vì lượt này không được commit/push.

Phạm vi: toàn bộ 23 requirement M0–M2, gồm cross-task wiring. Không đọc `docs/`, `tasks/`, không sửa frontend/M3–M9, không commit/push/merge/deploy. `FRONTEND_PLAN.md` là untracked từ baseline và được giữ nguyên. Agent duy nhất giữ vai trò integration owner của lượt người dùng giao; tự review không được coi là independent review.

## Baseline và thẩm quyền

- Branch: `codex/m2-registry-governance`; HEAD: `d1fc3a0c8f939f319048b2d672a7cf465017b6a7`.
- Working tree baseline: chỉ `?? FRONTEND_PLAN.md`. Không có `.codegraph/`.
- Windows amd64, Go ban đầu 1.26.11, PostgreSQL native 18.6, Docker Desktop engine 24.0.7 / Compose 2.23.3. Docker truy cập được ngoài sandbox; lỗi access denied trong sandbox không phải daemon hỏng.
- Toolchain sau sửa: Go 1.26.12. Linux container có GCC/CGO; PostgreSQL 16.15 và Valkey 8.1.3 chạy trên network riêng. Không dùng database/cluster/container của người dùng.
- Nguồn yêu cầu: yêu cầu hiện tại, README, COMPLETION_POLICY, matrix, tracked contracts và source/test/caller thực tế. Header và manifest chỉ là hướng dẫn dự kiến. Không coi `NOT_STARTED` cũ của M0 là chứng cứ thiếu code.
- [requirements.json](requirements.json) kiểm kê đủ từng ID, hành vi/acceptance, source/caller, tests, kết quả và gate. [commands.json](commands.json) và [source-hashes.json](source-hashes.json) định danh lượt thực thi; revision làm việc bao gồm patch chưa commit.

## Những lỗi đã sửa

1. **Cache tự retry mutation và không có trần kết nối thật.** Với go-redis đang khóa, `MaxRetries=0` chọn ba retry; test TCP/RESP trước sửa đếm **4 SET**. `PoolSize` chỉ là base size; query URL còn có thể đặt `max_active_conns=999` và tắt context deadline. Sau sửa: `MaxRetries=-1`, hard cap `MaxActiveConns`, giới hạn idle/pipeline/pool wait, bật context timeout và ghi đè URL options liên quan. Regression không đổi expected result: đúng một mutation; capped connections và context deadline bật. Bằng chứng: `cache-before.log`, `cache-after.log`, test `TestClientBoundsAndSingleAttempt` trong suite cuối.
2. **CLI migration bỏ qua foundation M0.** `migrations.Files` chỉ nhúng 200/210/220, nên file 1/2 có trên disk nhưng chưa bao giờ chạy qua CLI. Test thật phát hiện `gateway_meta.foundation_info` không tồn tại. Đã nhúng cả năm migration; CLI cho phép backfill migration thiếu dưới version hiện tại để database M2 cũ nhận 1/2. Test database legacy dựng đúng bộ 200/210/220 rồi gọi CLI `migrate up`, kiểm tra foundation và đủ năm version. Không sửa dữ liệu policy/version/pricing bất biến hay nội dung SQL lịch sử.
3. **Vòng rollback M0 sai API Goose.** Test gọi `Down` thêm một lần khi version đã về 0, nhận `ErrNoNextVersion`. Đã kiểm tra version thực trước từng bước; vẫn rollback toàn bộ rồi migrate lại và kiểm tra quyền/transaction-local tenant. Không bỏ assertion hoặc biến failure thành skip. Lỗi gốc và lỗi thiếu foundation sau sửa vòng lặp được giữ trong log các lượt trước.
4. **Toolchain có advisory chưa vá.** Scanner Go 1.26.11 báo GO-2026-7052, GO-2026-7051, GO-2026-7049 có đường gọi tới source. Đã nâng patch Go trong go.mod, Dockerfile và README lên 1.26.12, rebuild và scan lại. Tham chiếu: [release notes chính thức](https://go.dev/doc/devel/release#go1.26.12); log trước sửa `final-linux-vuln.log`. Đây là phát hiện của static call graph, không phải chứng minh khai thác thực tế trong deployment.
5. **Thiếu contract HTTP riêng M2.** Giữ nguyên `api/openapi/admin.yaml` là scaffold M5 ngoài phạm vi; thêm `admin-m2.yaml` OpenAPI 3.1 mô tả 38 operation hiện có, payload, scope, error và DTO/redaction. Giữ nguyên wire quirks đang có: audit dùng tên trường Go của sqlc, policy conflict dùng string error. Test đăng ký handler thật, kiểm tra 38 route và 401 schema, compile toàn bộ schema và đối chiếu JSON DTO. Test này không thay thế authenticated database/process tests; freeze approval vẫn mở.
6. **CI chưa có security step và dùng action tag di động.** Ghim checkout/setup-go bằng SHA đọc từ upstream tag hiện hành; thêm govulncheck phiên bản cố định, timeout và `-p=1` cho integration theo runner chung. Không khẳng định đã tái hiện role collision ở lượt baseline: lỗi xác định của integration baseline là test foundation. Serialization phòng xung đột role giữa package, vẫn giữ concurrency tests trong package.

## Kết quả thực thi

Các command và exit status cuối được ghi trong `commands.json`; raw log nằm cùng thư mục và các thư mục con. Lượt chạy bị lỗi, đang sửa dở hoặc bị chặn toolchain được giữ riêng, không tính pass. `native-commands.json` là baseline, `verified-native/` là source sau sửa; `baseline-linux/`, `final-linux-*` và `toolchain-local-failed/` là lịch sử debug, `verified/` là lượt Linux cuối.

| Kiểm chứng cuối | Môi trường / kết quả |
|---|---|
| gofmt check | Windows và Linux, không có file chưa format; exit 0 |
| `go mod verify` | Windows và Linux qua make check; exit 0 |
| `go build -buildvcs=false ./...` | Windows và Linux; exit 0 |
| `go vet -tags=integration ./...` | Windows và Linux; exit 0 |
| `go test -count=1 -timeout=90s -v ./...` | Windows và Linux; exit 0 |
| `make check` | Linux/GCC/CGO, bao gồm unit/contract race; exit 0 |
| `go test -race -count=1 -timeout=5m -v ./...` | Linux, Go 1.26.12 / GCC 12.2.0; exit 0 |
| `go test -tags=integration -race -p=1 -count=1 -timeout=5m -v ./...` | Linux, PostgreSQL 16.15 + Valkey 8.1.3 thật; exit 0; **22 package pass, 107 test cấp cao nhất pass, 0 skip** |
| Runner PostgreSQL M2 chung | Windows, PostgreSQL 18.6 / Go 1.26.12, cả sáu package; exit 0, cleanup removed. `postgres-result.json` ghi run ID mới |
| Docker build + Compose smoke | Image `sha256:fda68b39a0cb7474829f05e14cca8ea29fd6183e00514033e0c7608e14966699`, project/ports riêng; exit 0 |
| Gateway process failure/recovery/shutdown | `runtime-check.ps1`; exit 0; từng HTTP/exit assertion trong `runtime.json` |
| `go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...` | Linux Go 1.26.12; exit 0, `No vulnerabilities found` tại thời điểm scan |
| License inventory | 62 dependency module có license/notice file và hash; record thứ 63 là chính repository, không phải dependency thiếu license |
| Hosted CI / independent review | **NOT_RUN / BLOCKED**; không có commit/push hay reviewer khác trong lượt này |

`docker-environment.json` ghi digest dependency/image và phạm vi toolchain. Toolchain container ban đầu dùng base Go 1.26.11 có sẵn rồi chọn rõ `GOTOOLCHAIN=go1.26.12`; `go version` và GCC/CGO đã được capture. Dockerfile cuối build từ Go 1.26.12 trong BuildKit. Không nhầm container base cũ với toolchain thực thi. `docker-cleanup.json` xác nhận ba container test và network riêng đã được dọn sau khi xác minh dừng. Image/cache build được giữ làm artifact local.

Các test M2 chạy process gateway riêng, database riêng: identity, catalog/published policy và readback. `TestREADMEQuickstart` chạy bốn executable CLI, migration/role/bootstrap/start, tenant/project/audit readback, public management isolation và disabled inference. `TestFoundationBackfillOnM2Database` kiểm tra database legacy. `runtime.json` ghi healthy → cache outage/readiness 503 + liveness 200 → recovery → SIGTERM exit 0, cùng startup dependency failure exit 1 dự kiến.

Không gọi cloud trả phí; M1 acceptance yêu cầu controlled HTTP fixtures, không yêu cầu live cloud. Fixture không chứng minh chất lượng model, cloud credential, production secret manager hoặc production egress firewall.

## Đối chiếu source, wiring và giới hạn

- **M0:** config → cmd/gateway → app.Run → lifecycle hai listener; readiness kiểm tra dependency, drain state; HTTP response tracker bảo toàn flush/deadline; pool và tenant transaction-local được kiểm tra với PostgreSQL thật; cache thực Valkey. CLI migrate dùng bộ embed đã sửa, bootstrap dùng login riêng, runtime role không owner/superuser/BYPASSRLS. Docker image non-root/read-only Compose, smoke thật.
- **Observability:** private Prometheus registry, status-class label hữu hạn, log không chứa path/query/prompt/key, span ID dùng cùng request context. `app.Run` không cấu hình exporter. Requirement GW-M0-T03-R02 ghi exporter **optional**; constructor nhận exporter đã được test capture spans và shutdown. Không tạo requirement OTLP mới, không tuyên bố app đã gửi trace tới collector.
- **M1:** handler → canonical validation → fixture service → provider.Client → codec/HTTP/SSE → response. Capability/unsupported fields, exact byte boundary, no SDK/redirect retry, fragmented UTF-8, tools/finish/usage/terminal, malformed/truncated streams, pre/postcommit failure, slow socket và cancellation đều có tests đã chạy. App fixture chỉ tự tạo loopback upstream; disabled mode giữ cổng từ chối inference.
- **M2 identity:** auth → context bất biến → transaction lock/recheck → SQL RLS/composite FK → audit/commit marker → commit/readback. Scope exact; key cấp con không vượt quyền/expiry/project của actor; secret chỉ issuance. Unknown commit không tự replay mutation.
- **M2 catalog:** handler/store → capability/ownership checks → immutable versions/pricing → audit cùng transaction; factory chỉ là internal consumer, không nối production dispatch. Operator allowlist gắn tenant/kind/URL, scheme/CIDR/DNS/IP pinning, TLS, redirects/proxy và secret-version binding được test bằng HTTP/TLS peers kiểm soát.
- **M2 governance:** policy version/publish/aliases cùng transaction; cache không cấp quyền, snapshot được build/revalidate từ database authoritative; expiry/revoke/freshness/principal/project/hard constraints và spending feasibility fail closed. Durable audit failure rollback và lost ACK có test. Không tạo M3 router hay M4 attempt executor.
- SQL/query/generated caller được đối chiếu theo các luồng trên, không regenerate SQL vì không đổi query/schema. Không chỉnh immutable historical serialization chỉ để test pass.

Không còn thiếu code đã xác định trong các requirement chức năng được rà soát sau những bản sửa trên. Phần chưa đóng là GW-M0-T04-R02 (hosted CI của patch), GW-M0-T04-R03 (review/closure), và xác nhận nghiệm thu/freeze cùng dependency gates của M1/M2. Không tạo quyết định nghiệp vụ mới từ header/scaffold; xác nhận đã được người dùng duyệt trước đó có thể dùng lại bằng cách dẫn bằng chứng, không yêu cầu duyệt lại chỉ vì tracking chưa điền.

## Gate còn mở và M3

| Gate | Ảnh hưởng | Cách đóng |
|---|---|---|
| Independent review M0–M2 | Chặn formal closure mọi milestone | Reviewer khác kiểm tra patch, contract, raw evidence và chạy lại critical failure paths |
| Nghiệm thu/freeze contract và tiên quyết theo dependency graph | Chưa thể ghi các task/milestone completed | Người có thẩm quyền xác nhận baseline canonical/M2 contract và nghiệm thu theo M0 → M1 → M2 |
| Hosted GitHub Actions cho patch cuối | GW-M0-T04-R02 chưa có kết quả remote của patch | Sau khi người dùng cho phép công bố, chạy workflow trên revision tương ứng và đối chiếu artifacts; local command pass không phải hosted CI pass |
| Native Windows race | Native compiler/CGO không có ở baseline | Linux race thực đóng kiểm chứng concurrency của lượt này; nếu cần chứng nhận Windows race riêng thì chuẩn bị compiler tương thích và chạy lại |

Có thể bắt đầu **phát triển M3 trong phạm vi cô lập** dựa trên các contract hiện có và requirement mapping; điều đó không đóng gate tiên quyết. Trước khi chốt tích hợp M3 cần review/freeze baseline và acceptance M0–M2. Trước M4 cần hoàn thiện routing/plan/hard constraints và recheck authorization ở attempt boundary; trước M5 cần admission/reliability cùng durable accounting/usage/budget/reconciliation theo phạm vi M4/M5. Public production inference vẫn tắt cho tới M5 và các gate M8 áp dụng. Không phát sinh yêu cầu frontend hay live cloud để nghiệm thu fixtures M1.

Danh sách file thêm/sửa/xóa: [changes.json](changes.json). Không xóa file nguồn, không thay `FRONTEND_PLAN.md`; không commit/push/merge/deploy. Raw `.log` bị gitignore: có trên máy, metadata/hash được lưu riêng; không gọi metadata là raw log đã công bố.

Các file triển khai/build/test hiện có được sửa: `.github/workflows/ci.yml`, `Dockerfile`, `README.md`, `go.mod`, `cmd/migrate/main.go`, `internal/platform/cache/redis.go`, `migrations/migrations.go`, `tests/integration/dependencies_test.go`.

Thêm contract/test: `api/openapi/admin-m2.yaml`, `tests/contract/admin/contract_test.go`, `tests/contract/admin/generate.go` (build-ignore), `internal/platform/cache/bounds_test.go`, `tests/integration/quickstart_test.go`. Hồ sơ còn lại gồm matrix/manifest, chỉ mục/báo cáo milestone và artifact trong thư mục lượt này; inventory liệt kê từng file, kể cả các lượt fail/debug.
