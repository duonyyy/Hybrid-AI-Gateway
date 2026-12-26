# Console quản trị M2 local

**Cập nhật 22/12/2026, lượt 144502Z** — [Project, Mô hình, Policy và Tổng quan](20261222T144502Z/REPORT.md) đã đạt lint/typecheck, 23 unit test, build, 10 Chromium test và contract M2. Luồng native gateway/PostgreSQL và bố cục 390/768/1440px đã kiểm chứng. Báo cáo ghi rõ các API còn thiếu và giới hạn danh sách. Docker chưa chạy lại.

**Cập nhật 22/12/2026, lượt 143041Z** — [Ba ưu tiên giao diện](20261222T143041Z/REPORT.md) đã triển khai Policy theo bước, quan hệ tài nguyên có tên và form cấp key bằng checkbox/ngày giờ. Lint/typecheck, 21 unit test, build và 8 Chromium test đạt. Gateway/PostgreSQL native được kiểm chứng, Docker chưa chạy lại.

**Cập nhật 22/12/2026** — [Rà soát câu chữ và luồng thao tác](20261222T093131Z/REPORT.md) đã đạt 19 unit test và 8 Chromium test trên gateway/PostgreSQL native. Lượt này chưa chạy lại Docker. Các kết quả và hash bên dưới là lịch sử.

**Cập nhật 21/12/2026:** đường chạy mặc định hiện là [Docker production build](../docker/REPORT.md).
Validator được biên dịch sẵn để đáp ứng CSP không unsafe-eval; 17 unit test và browser Docker đã chạy lại.
Các run/hash bên dưới là bằng chứng native lịch sử 20/12, không phải hash của bản Docker mới.

Phạm vi UI-01–UI-06: frontend `web/`, cấu hình development/test, README và evidence.
Không sửa Go, SQL, API contract, matrix hoặc bật production inference. Không commit/push/merge/deploy.
Branch `codex/m2-registry-governance`, HEAD `d1fc3a0c8f939f319048b2d672a7cf465017b6a7`.
Các thay đổi M0–M2 có trước được giữ nguyên; `FRONTEND_PLAN.md` đã tồn tại untracked trước lượt này.

## Lượt kiểm chứng hiện hành

Run: [20261220T120128Z](20261220T120128Z/commands.json).
Môi trường: Windows, Node 22.23.2, npm 10.9.8, Go 1.26.12, PostgreSQL native 18.6.
Trạng thái console local: **COMPLETED_VERIFIED** trong phạm vi UI-01–UI-06 của lượt này.
Không chuyển trạng thái nghiệm thu milestone backend hoặc production.
Không coi các lượt fail/debug trước đây là kết quả pass.

| Lệnh | Kết quả cuối |
|---|---|
| `npm ci` | PASS, exit 0; lockfile, 0 advisory tại thời điểm chạy |
| `npm run lint` | PASS, exit 0 |
| `npm run typecheck` | PASS, exit 0 |
| `npm run test` | PASS, exit 0; 17 test / 2 file |
| `npm run build` | PASS, exit 0 |
| `npm run test:e2e` | PASS, exit 0; 8 test, không skip, không retry |
| `go test -count=1 ./tests/contract/admin` | PASS, exit 0; contract M2 không đổi |

[Lệnh/exit/timestamps](20261220T120128Z/commands.json), [môi trường](20261220T120128Z/environment.json),
[raw browser log](20261220T120128Z/test-e2e.log), [runtime shutdown](20261220T120128Z/runtime.json).
Raw log lint/typecheck/test/build/ci ở cùng thư mục, được giữ cục bộ vì `*.log` đang gitignored.
Ảnh đã kiểm tra layout: [390px](20261220T120128Z/console-390.png),
[768px](20261220T120128Z/console-768.png), [1440px](20261220T120128Z/console-1440.png).

## Luồng đã triển khai

| ID | Source/caller | Kiểm chứng hành vi |
|---|---|---|
| UI-01 | `web/scripts/contract.mjs`, `src/lib/api/{contract.ts,schema.json,client.ts}` ← `api/openapi/admin-m2.yaml` | DTO/schema sinh từ contract M2 hiện hành, runtime decode; exact int64/money, null/empty, hai dạng error, audit PascalCase và redaction |
| UI-02 | `src/app/`, `features/connection/`, `vite.config.ts`, `lib/api/hooks.ts` | Kết nối tenant thật, abort và chặn late response, cache theo session UUID, ngắt kết nối/đổi key/reload, deadline 12s, response tối đa 2 MiB; read retry tối đa 1, mutation một attempt |
| UI-03 | `features/{tenant,projects,api-keys}/` | Đọc/cập nhật tenant/project; project creation, issue/rotate/revoke key, old/revoked key 401; secret chỉ ở dialog; xác nhận các thao tác có thể mất quyền. E2E chính tập trung create project và vòng đời key, không tuyên bố đã chạy mọi tổ hợp chỉnh sửa tenant/project |
| UI-04 | `features/catalog/` | Provider, credential reference, model/capabilities/visibility, immutable model version/pricing, endpoint, state theo revision, history theo ID; PostgreSQL thật, stale revision 409 đọc lại và endpoint allowlist deny thật |
| UI-05 | `features/{policies,overview,audit}/` | Policy theo ID/URL; candidate từ endpoint/pricing thật, hard constraints/capabilities/spending, immutable version preview/create/publish/revoke; aliases và audit thật; reload nhập lại key đọc lại policy/version/history |
| UI-06 | `src/**/*.test.*`, `web/e2e/`, `scripts/verify.ps1` | Unit, browser PostgreSQL, controlled HTTP failures, layout 390/768/1440; README hướng dẫn Windows; per-run command/exit/raw log |

Test nguồn: `client.test.ts`, `console.test.tsx`; browser `console.spec.ts`, `failures.spec.ts`,
`runtime-failure.spec.ts`. Các đường dẫn `src/` ở bảng thuộc `web/`.
Requirement backend được sử dụng: GW-M2-T01-R01/R02, GW-M2-T02-R01/R02, GW-M2-T03-R01/R02;
không đổi trạng thái nghiệm thu các requirement này.

## Phân biệt bằng chứng

- `console.spec.ts`: gateway executable thật, PostgreSQL cluster mới, restricted app/bootstrap roles. Tạo project/key, rotate, credential reference/catalog, exact money `9007199254740993`, stale state 409, endpoint denied, publication, aliases/audit, reload/readback, revoke, tenant isolation và responsive layout. Public admin route với key hợp lệ trả 404; inference vẫn 503.
- `runtime-failure.spec.ts`: dừng đúng PostgreSQL cluster của lượt test; management readiness 503, console báo unavailable; restart cluster, nhập lại key và đọc tenant đã lưu. Không dùng database của người dùng.
- `failures.spec.ts`: HTTP fixtures được ghi nhãn rõ cho 401/403/404/503, null page, cursor trang cuối rỗng và `outcome_unknown`; không tính là PostgreSQL proof.
- Unit kiểm tra network/lost response không replay create/rotate/publish, pending deduplication, 409 authoritative readback, abort/late response, đổi tenant không còn cache cũ, secret xóa sau đóng và schema/int64.
- Contract Go không đổi: [lệnh và exit](20261220T115551Z/backend-contract.json), [raw log](20261220T115551Z/backend-contract.log) chạy trong lượt triển khai này. Không chạy lại full Go/race suite vì không sửa Go/contract; bằng chứng nền tảng M0–M2 hiện hành vẫn độc lập.

Screenshot/video/trace tự động tắt; sau test xóa credential-bearing DOM trước error context.
Chỉ chụp ảnh layout sau khi dialog secret đã đóng. Không lưu bootstrap/issued secret trong artifacts.
`runtime.json` ghi xác minh gateway dừng và PostgreSQL status=3, không còn postmaster.pid.
Cluster đã dừng được giữ trong `.runtime/` (gitignored, Vite deny) để điều tra, không xóa dữ liệu cá nhân.

## Các failure đã xử lý

1. Build CLI Go lạnh vượt deadline 120s: tái hiện build riêng, tăng deadline chuẩn bị lên 300s; không tăng deadline HTTP 12s và không bỏ assertion.
2. Label của select bao gồm option text: gắn `aria-labelledby` vào visible label; có regression accessible-name test.
3. Test điền vào form của route trước trong lúc transition: chờ heading của resource mới và kiểm tra native validity trước submit.
4. Create catalog gọi refetch thừa sau khi hook đã await invalidation/readback: bỏ request lặp; test chờ mutation hết pending trước khi tạo stale revision.
5. Public admin request thiếu key nhận 401 trước dispatch: test dùng key hợp lệ rồi vẫn yêu cầu 404, không đổi backend.
6. Runner PowerShell splat scalar `ci` thành ký tự: ép `[string[]]`; lượt fail giữ ở `20261220T115524Z`.
7. Locator Catalog trùng sidebar và nội dung Tổng quan, locator header dùng exact text chứa cả tenant ID: sửa scope locator, giữ nguyên assertion dữ liệu/cursor/recovery. Các lượt `20261220T115551Z`, `20261220T115835Z` giữ nguyên log fail.

## Chạy lại và giới hạn

Từ `web/`: `npm ci`, `npx playwright install chromium`, `pwsh -File scripts/verify.ps1`.
Cần Go/PostgreSQL CLI trên PATH, cổng loopback 8080/8081/5173 rảnh. Test tự bootstrap key trong memory.
Người dùng mở console với database development riêng theo [README](../../README.md#console-quản-trị-local-m2),
chạy gateway disabled rồi `npm run dev`, mở `http://127.0.0.1:5173`, nhập key đã bootstrap.

Console chỉ dành local development. Không có list policy/version, login/session/me, cloud secret manager,
provider health, production inference, metrics request/token/chi phí hoặc deployment trong phạm vi.
Chưa chạy browser khác Chromium, hosted CI hoặc review độc lập; đây không phải nghiệm thu M0–M2/production.
Giá hiển thị micro-unit nguyên chính xác; không diễn giải thành usage/billing.

[Danh mục file](20261220T120128Z/changes.json) và [source hashes](20261220T120128Z/source-hashes.json)
của lượt này; không nhận các thay đổi backend có trước là của frontend.
