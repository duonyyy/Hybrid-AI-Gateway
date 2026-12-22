# Kiểm tra và hoàn thiện M2 Registry/Governance

**Cập nhật 20/12/2026:** xem [lượt kiểm chứng M0–M2 mới](../m0-m2/20261220/REPORT.md), gồm contract HTTP M2 riêng, migration foundation/backfill, bản vá Go và kiểm chứng runtime/race mới. Nội dung bên dưới được giữ làm lịch sử. Nghiệm thu chính thức vẫn BLOCKED vì review và xác nhận tiên quyết chưa đóng.

Kết quả tại lượt kiểm chứng M2: đã có triển khai và wiring cho cả ba task. Đã sửa ba vấn đề cụ thể và chạy lại kiểm thử trên source của lượt đó. Trạng thái nghiệm thu được ghi là BLOCKED; không tự chuyển sang COMPLETED_VERIFIED.

Báo cáo ghi lượt kiểm chứng M2; xem [chỉ mục evidence](../README.md) để biết các lượt chạy mới hơn và phần việc còn mở. Các đường dẫn source bên dưới được tính từ gốc repository.

## Các lỗi đã sửa

1. Policy lịch sử không đọc được sau lượt sửa tên trường capability ở M1. Ví dụ record chứa required_capabilities.context__tokens, nhưng versionRow serialize thành context_tokens trước khi so digest, nên trả ErrInvalid. Lượt sửa M1 trước đã bỏ sót tương thích này. Reader hiện dựng lại đúng serialization lịch sử khi record chứa đủ bốn tên trường cũ, rồi kiểm tra digest đầy đủ. Không sửa record bất biến, không bỏ kiểm tra integrity; dữ liệu bị thay đổi hoặc digest sai vẫn bị từ chối. TestHistoricalPolicyVersion kiểm tra cả định dạng hiện tại và lịch sử, bao gồm JSON được sắp lại key như jsonb.
2. Audit tạo UUID mới dù HTTP middleware đã cấp request ID. Correlate hiện dùng ID hợp lệ trong context server; không lấy X-Request-ID do client gửi. Khi không có ID tin cậy, vẫn tạo UUID mới. TestAuditPreservesServerRequestID và test chống spoof hiện có đều pass.
3. Hai test gateway process build file tên gateway không có .exe, nên Windows không tìm được executable. Đã sửa tên output thành gateway.exe; chạy lại cả hai test process thực đều pass. Không bỏ test hoặc đổi expected response.

## Kiểm chứng

Môi trường: Windows amd64, Go 1.26.11, PostgreSQL native 18.6. Runner tạo cluster mới chỉ bind loopback và port riêng; fixtures tạo database/role riêng; cluster đã dừng sạch sau khi test kết thúc. Không sử dụng database có sẵn của người dùng.

| Check | Kết quả |
|---|---|
| Hai regression test trước sửa | FAIL đúng dự kiến, exit 1 |
| go test -count=1 -timeout=90s ./... | PASS, exit 0 |
| go vet -tags=integration ./... | PASS, exit 0 |
| gofmt và git diff --check | PASS |
| Native PostgreSQL integration toàn bộ M2 | PASS, exit 0 |
| Race detector | BLOCKED, CGO_ENABLED=0, exit 2 |

Lệnh chạy lại database: pwsh -File tests/integration/run-m2-postgres.ps1. Có thể thêm -Race sau khi chuẩn bị compiler C/CGO. Runner dùng -p=1 để tránh xung đột role cấp cluster giữa package; các test concurrency bên trong package vẫn chạy. Package timeout 5 phút cho phép build gateway lần đầu trên Windows; không thay request deadline hoặc assertion.

Sau lượt dọn runner, Bash dùng chung tại tests/integration/run-postgres.sh thay cho ba script trong feature/testdata. Hai runner ghi các lượt mới vào evidence/local/postgres/ và tự dừng/xóa cluster khi xác minh shutdown thành công; các log/metadata evidence/m2/current bên dưới vẫn thuộc lượt kiểm chứng ban đầu.

Integration gồm identity/auth, RLS/FK/role, rotate/revoke và expiry, lost COMMIT ACK, audit rollback, migration down/up; catalog capabilities/exact pricing/immutable history, TLS/DNS/redirect/proxy/egress guard; publication đồng thời, aliases, snapshot consistency/cache payload, project/principal binding, local-only/fallback, policy/key revocation và spending feasibility. Hai gateway process thực đã chạy qua TestGatewayIdentityRuntime và TestCatalogGatewayRuntime. Các provider/transport test dùng upstream có kiểm soát, không gọi cloud trả phí.

Per-ID mapping và kết quả lệnh: evidence/m2/current/commands.json. Raw evidence được giữ cục bộ trong unit.log, postgres.log; lỗi Windows trước sửa trong postgres-before-portability-fix.log và regression trước sửa trong regressions-before.log. Các file *.log, docs/ và tasks/ đang được .gitignore loại khỏi bản đẩy; báo cáo này cùng metadata JSON và exit code được đưa lên GitHub.

## Ánh xạ sáu requirement

| ID | Bằng chứng chính |
|---|---|
| GW-M2-T01-R01 | TestPostgresIdentity, key tests, lost ACK, TestGatewayIdentityRuntime |
| GW-M2-T01-R02 | RLS missing/invalid context, role restrictions, composite FK, tenant/project isolation và audit rollback |
| GW-M2-T02-R01 | TestPostgresCatalog, TestCatalogGatewayRuntime, capability storage compatibility |
| GW-M2-T02-R02 | Endpoint/security tests và TestCatalogFactoryActualTransport |
| GW-M2-T03-R01 | Publication/concurrency/audit/lost ACK, TestHistoricalPolicyVersion, TestAuditPreservesServerRequestID |
| GW-M2-T03-R02 | Snapshot/cache/revocation/privacy/fallback/feasibility scope tests |

## File thay đổi

Sửa:

- internal/governance/store.go
- internal/audit/event.go
- internal/identity/runtime_test.go
- internal/catalog/runtime_test.go

Thêm:

- internal/governance/version_compatibility_test.go
- internal/audit/correlation_test.go
- tests/integration/run-m2-postgres.ps1

Không xóa file, không thêm dependency hoặc migration. Các thay đổi/evidence M1 đã có được giữ nguyên. Task reports, handoffs, VERIFICATION và traceability được cập nhật với lượt thực thi mới; báo cáo Linux/PostgreSQL 16 cũ được giữ làm lịch sử.

## Các giới hạn còn mở

Race chưa chạy được; prerequisite M0/M1, freeze sign-off và review độc lập chưa hoàn tất. PostgreSQL 18.6/Windows của lượt này không thay cho xác nhận lại PostgreSQL 16/Linux. Không kiểm chứng Docker, egress firewall triển khai, secret manager production hoặc các gate production M5/M8. Không chạy lại sqlc hay vulnerability scan vì không sửa query/schema/dependency.

Tại thời điểm lượt kiểm chứng này, AGENTS cũ tham chiếu hai tài liệu không có sẵn; lượt đó dùng header/manifest và các contract sẵn có, không tự sửa yêu cầu để đóng gate. AGENTS đã được cập nhật sau đó để không phụ thuộc docs/tasks; đây là ghi nhận lịch sử, không phải blocker hiện hành.

Không triển khai M3, không bật production inference. Thay đổi M2 được công bố trên nhánh riêng codex/m2-registry-governance; việc công bố không đóng các gate nghiệm thu còn mở.
