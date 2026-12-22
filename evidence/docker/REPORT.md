# Docker M2 — production build, local deployment

Lượt 21/12/2026: đã chuyển ứng dụng sang Docker Compose mặc định và để stack chạy.
URL thực tế: `http://127.0.0.1:5173`; project `hybrid-ai-gateway-prod`.
Console/Nginx, gateway, PostgreSQL **healthy**; migration và roles **Exited (0)**.
Browser đã kết nối tenant Docker. Supervisor native cũ xác nhận stopped; cluster cũ giữ nguyên.
Không commit/push/merge/deploy lên môi trường từ xa. Không phát lệnh stop/remove container của dự án khác.

## Kết quả thực thi

[Docker E2E/commands](20261221T143741Z/commands.json), [browser raw log](20261221T143741Z/browser.log),
[persistent volume result](20261221T143741Z/result.json), [cổng/trạng thái cuối](20261221T143741Z/final-containers.json),
[hardening](20261221T143741Z/hardening.json), [role restrictions](20261221T143741Z/role-check.txt),
[HTTP 200](20261221T143741Z/http-check.txt).

- **PASS** build container React/TypeScript/Vite và Go; Nginx chỉ phục vụ static dist, không có Vite runtime.
- **PASS** browser E2E thật trên Docker/Nginx/gateway/PostgreSQL: project create, issue/rotate/revoke,
  credential reference/catalog/model version/endpoint/pricing, exact int64, 409 refresh, endpoint denied,
  policy/version/publish, aliases/audit, reload/manual key/readback và revoke.
- **PASS** recreate container PostgreSQL (không xóa volume), sau đó dùng cùng key đọc lại project ID đã commit.
- **PASS** SPA deep link `/policies?id=...`, CSP/security headers; không thêm `unsafe-eval`.
- **PASS** `npm run lint`, `typecheck`, `test` (17 test), `build`; raw logs `frontend-*.log` cùng run.
- **PASS** fixture Compose regression ở project/cổng riêng, đã cleanup project regression:
  [lệnh/exit](20261221T143741Z/fixture-smoke.json), [raw log](20261221T143741Z/fixture-smoke.log).
- **PASS** Compose config; gateway_app/bootstrap đều `superuser=false`, `bypassrls=false`, `createrole=false`, `createdb=false`.

E2E chạy ở cổng tạm 15173/18080/18081 trước cutover; final chuyển về 5173/8080/8081 và kiểm tra HTTP/health riêng.
Đây là browser/PostgreSQL thật, không dùng fixture để báo hạ tầng pass. Không chạy lại toàn bộ Go/race suite:
không đổi Go source, migration hoặc API; Docker build dùng đúng toolchain đã ghim và fixture regression đã chạy.

## Cấu hình và phạm vi

- `compose.yaml` include `compose.prod.yaml`; fixture cũ giữ nguyên chức năng ở `compose.fixture.yaml`.
- Multi-stage build; base Go/Node/Nginx/PostgreSQL ghim digest. Gateway UID 10001, Nginx UID 101,
  PostgreSQL user postgres UID 70. Read-only, tmpfs, cap_drop ALL, no-new-privileges, CPU/memory/PID/log bounds,
  healthchecks/restart và thứ tự PostgreSQL → migration → roles → gateway → console.
- PostgreSQL không publish host port; network database internal; console và listener bind host loopback.
  Nginx proxy cố định admin/models/readiness, mutation không proxy retry, timeouts hữu hạn.
- Secret files host ACL riêng, gitignored/build-ignored; Compose mount riêng cho operator/app/bootstrap.
  PGPASSFILE đã có sẵn trong pgx được tái sử dụng, không thêm DSN password vào Compose/image/env.
  Bootstrap tắt Docker logging; plaintext API key chỉ trong memory, không lưu artifact.
- Secret file local chưa phải secret manager mã hóa. Volume dữ liệu và file secret phải được giữ/backup cùng nhau.
- [Danh mục file](20261221T143741Z/changes.json), [source hashes](20261221T143741Z/source-hashes.json).
  Giữ nguyên các thay đổi M0–M2 có trước; Dockerfile giữ Go 1.26.12 từ patch trước, chỉ bổ sung digest/comment.

## Lỗi thật đã sửa

1. Nginx read-only khởi động lỗi `fastcgi_temp` ở `/var/cache/nginx`: chuyển toàn bộ temp path sang tmpfs `/tmp`,
   giữ non-root/read-only thay vì nới quyền.
2. CSP production làm trang trắng: Ajv runtime dùng Function constructor. Sinh standalone validators khi build,
   static ESM import ở client, giữ schema checks và exact int64. Không bật `unsafe-eval` để che lỗi.
   Unit và toàn bộ browser flow Docker sau sửa pass. Lượt fail trước sửa giữ ở `20261221T143425Z`.
3. Lint quét script local ignored `.runtime`: loại đúng generated runtime directory khỏi ESLint;
   không bỏ kiểm tra source. Clipboard/key/cache behavior giữ nguyên.

Standalone validators tăng chunk raw lên khoảng 679 kB (gzip 130 kB); Vite còn warning chunk >500 kB.
Không đổi ngưỡng để giấu warning; code splitting là cải thiện hiệu năng tiếp theo, không chặn chức năng đã kiểm chứng.

## Chạy và giới hạn production

Lệnh chạy, bootstrap, stop/restart và giữ volume nằm trong README gốc. Docker services chạy độc lập browser,
không còn cần native Go/PostgreSQL/Vite. Cluster native và dữ liệu debug cũ không bị xóa.
Tenant Docker dùng cho người dùng tách khỏi tenant verification; không giả provider đang khỏe hoặc có model server.
Rule loopback do verification thêm chỉ cho tenant verification, không cấp quyền cho tenant khác.

**Không tuyên bố toàn hệ thống production-ready.** M2 local được chạy bằng production build/hardening;
TLS/domain, backup/restore diễn tập, secret manager, hosted CI, independent acceptance và M3–M9 còn ngoài scope.
Production inference vẫn disabled theo gate M5/M8. Không tự thêm route M3–M9 hoặc endpoint login/list backlog.

Tham chiếu triển khai: [Compose secrets](https://docs.docker.com/compose/how-tos/use-secrets/),
[dependency health/completion](https://docs.docker.com/compose/how-tos/startup-order/),
[Ajv standalone cho CSP](https://ajv.js.org/standalone.html).
