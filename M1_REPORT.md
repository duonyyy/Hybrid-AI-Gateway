# M1 — Kết quả triển khai và kiểm chứng

Status: IMPLEMENTED_UNVERIFIED. Formal closure: BLOCKED.

Đã hoàn thiện phần code M1 hiện có và sửa các lỗi tích hợp được xác minh. Các file M0 người dùng liệt kê là thiếu đã có sẵn trong working tree trước lượt làm việc này; chúng được giữ nguyên, chỉ sửa phần chặn build/test M1.

## Thay đổi

- M0: thêm Header và FlushError cho ResponseTracker, giữ lỗi flush/deadline xuyên middleware; sửa telemetry test sử dụng exporter đúng interface.
- M1-T01: sửa tên trường JSON canonical khớp OpenAPI. Capability cũ vẫn đọc được, tên cũ/mới xung đột bị từ chối. Giữ định dạng lưu trữ capability M2 tại catalog.store để không vi phạm constraint migration 00210. Không chạy hoặc đổi migration.
- M1-T02: sửa đọc response vừa đúng giới hạn byte; từ chối stream Anthropic sai thứ tự. Thêm HTTP contract tests cho tools, ảnh, finish, usage và SSE của OpenAI, Anthropic, Gemini và vLLM/SGLang/Ollama/generic compatible. Không tải ảnh từ URL fixture.
- M1-T03: dùng cùng request ID cho context, response và access log. Test socket client không đọc, cancellation/disconnect, precommit/postcommit và UTF-8 phân mảnh. Test app.Run thực trên Windows với hai listener loopback, chat, embeddings synthetic, SSE, management isolation và shutdown bằng context cancellation.

## Bằng chứng hiện tại

| Check | Kết quả |
|---|---|
| Format, go mod verify, build ./..., vet -tags=integration | PASS, exit 0 |
| go test -count=1 -timeout=60s ./... | PASS, exit 0; completion-unit.log |
| Test toàn bộ package M1, app và tương thích storage catalog | PASS, exit 0; acceptance.log |
| Build bin/gateway-windows-amd64.exe | PASS, exit 0; không khẳng định đã chạy executable riêng |
| Race | BLOCKED: CGO mặc định tắt; bật CGO vẫn thiếu gcc |
| PostgreSQL/Valkey integration | BLOCKED: thiếu DSN cô lập và Docker daemon |
| Independent review / M0 prerequisite closure | Chưa hoàn tất |

Lệnh chính xác, môi trường Windows amd64 / Go 1.26.11, exit status, raw log và hash nguồn: [commands.json](evidence/m1/current/commands.json). Test trước sửa được giữ tại baseline.log và regressions-before.log. Các lượt bị ngắt hoặc lỗi import configuration khi file đang được sửa không được tính là pass; acceptance.log là lượt kiểm tra theo phạm vi đã thành công.

Provider verification dùng HTTP fixture có server thật trên loopback, không gọi cloud trả phí. Embeddings runtime là dữ liệu synthetic. Production inference vẫn disabled; fixture mode chỉ dùng upstream loopback do app tạo. Không dùng test fixture để tuyên bố đã qua các gate production M5/M8 hoặc hạ tầng M0.

## Inventory của lượt làm việc

Modified source/test:

- `internal/platform/httpserver/http.go`
- `internal/platform/httpserver/upgrade_test.go`
- `internal/platform/observability/telemetry_test.go`
- `internal/inference/contracts.go`
- `internal/inference/contracts_test.go`
- `internal/inference/handler.go`
- `internal/inference/handler_test.go`
- `internal/provider/provider.go`
- `internal/provider/anthropic/adapter.go`
- `internal/provider/anthropic/adapter_test.go`
- `internal/catalog/store.go`
- `tests/contract/inference/api_test.go`
- `tests/contract/inference/openapi_test.go`

Added source/test:

- `internal/app/app_test.go`
- `internal/catalog/capability_storage_test.go`
- `internal/provider/bounds_test.go`
- `internal/provider/rich_contract_test.go`

Deleted: không có. Thay đổi có sẵn ngoài các sửa nhỏ nêu trên được bảo toàn; xem evidence/m1/current/changes.json. Tài liệu được cập nhật gồm báo cáo này, TRACEABILITY_MATRIX.json và REPORT/VERIFICATION/HANDOFF/ACCEPTANCE của ba task M1. Không sửa requirement, không duyệt ADR thay người dùng, không commit/push.

## Handoff

Có thể chạy start.cmd bằng binary Windows vừa build, hoặc GATEWAY_MODE=fixture go run -buildvcs=false ./cmd/gateway. Chế độ native mặc định vẫn disabled khi không chọn fixture.

Để đóng milestone: cung cấp môi trường GCC/CGO cho race và PostgreSQL/Valkey cô lập cho integration; chạy lại các gate bị chặn, hoàn tất prerequisite M0 và review độc lập. Các checkbox acceptance cho yêu cầu chức năng đã được cập nhật; checkbox chứa race, review và prerequisite vẫn để mở.

Các file docs/tasks đang bị gitignore theo cấu hình sẵn có. Chúng tồn tại tại máy nhưng không tự được đưa vào commit; chưa thay đổi quy tắc này.
