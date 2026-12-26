# Hybrid AI Gateway

**Hybrid AI Gateway** là hệ thống điều phối AI inference độc lập, hiệu năng cao được viết bằng **Go**, giúp kết nối và quản lý thống nhất giữa các **GPU server nội bộ (local)** và các **cloud AI provider**. Gateway cung cấp một điểm truy cập API thống nhất (tương thích chuẩn OpenAI) cho các nền tảng AI Agent, Advanced RAG, VLM và các ứng dụng doanh nghiệp mà không phụ thuộc vào mã nguồn của từng ứng dụng.

![Hybrid AI Gateway Overview](assets/overview.jpg)

> [!IMPORTANT]
> **Trạng thái hiện tại:** Mã nguồn hiện bao gồm nền tảng **M0**, các fixture inference/provider **M1** và phân hệ quản trị **M2** (Identity, Model Catalog, Policy Publication & Audit). **Public production inference hiện vẫn đang tắt.** Các cổng nghiệm thu chính thức, đóng băng tiên quyết và rà soát độc lập của M2 vẫn đang mở.

---

## Tại sao cần Hybrid AI Gateway?

Khi vận hành nhiều mô hình AI trong môi trường thực tế, các đội ngũ thường gặp phải bài toán phân mảnh giữa hạ tầng tự host (chi phí tối ưu, giữ dữ liệu nhạy cảm nội bộ) và các dịch vụ cloud (năng lực mạnh, mở rộng linh hoạt). Hybrid AI Gateway giải quyết bài toán này qua 3 trụ cột kỹ thuật:

- **Hệ thống phân tán (Distributed Systems):** Kiểm soát đồng thời, cân bằng tải, chịu lỗi (fault tolerance), tách biệt dữ liệu đa khách hàng (multi-tenant isolation) và nhất quán trạng thái.
- **Hạ tầng AI (AI Infrastructure):** Điều phối inference, streaming SSE, quản lý adapter cho cả engine nội bộ (`vLLM`, `SGLang`, `Ollama`) và cloud (`OpenAI`, `Anthropic`, `Gemini`), tiến tới cân bằng tải theo thông số GPU.
- **Kỹ thuật AI (AI Engineering):** Định tuyến thông minh theo capability, độ trễ, chi phí, ràng buộc quyền riêng tư (local-only không fallback ra cloud) và chính sách có phiên bản hóa.

---

## Kiến trúc tổng quan

Hệ thống được thiết kế theo hướng **Modular Monolith** (tách rõ ranh giới **Control Plane** và **Data Plane** ngay từ cấu trúc gói Go) và sẵn sàng mở rộng thành kiến trúc phân tán:

![Hybrid AI Gateway System Architecture](assets/architecture.webp)

### Thành phần & công nghệ chính

| Thành phần | Công nghệ / Thiết kế |
|---|---|
| **Ngôn ngữ & Runtime** | Go **1.26.12** (`cmd/gateway`, `cmd/migrate`, `cmd/identity-bootstrap`, `cmd/healthcheck`) |
| **Cơ sở dữ liệu & SQL** | PostgreSQL 16+ (`pgx/v5`, `goose/v3`, `sqlc`), áp dụng `FORCE RLS` và tách quyền operator / bootstrap / runtime |
| **Provider hỗ trợ (Catalog/Adapter)** | Local (`vLLM`, `SGLang`, `Ollama`), Cloud (`OpenAI`, `Anthropic`, `Gemini`) và dịch vụ tương thích OpenAI được phê duyệt |
| **Quan sát & Triển khai** | OpenTelemetry, Prometheus, Grafana (thiết kế chuẩn); Docker & Compose (cấu hình đi kèm) |

---

## Phạm vi đã triển khai & Lộ trình phát triển

Dự án được chia thành **10 milestone (M0–M9)**, trong đó **M0–M5** là phạm vi MVP và **M6–M9** là các năng lực nâng cao:

### Đã có trong bản mã nguồn hiện tại
- **M1 — Provider & Inference Fixtures:** Hợp đồng chuẩn (canonical contracts), provider adapter và chế độ giả lập cục bộ (`GATEWAY_MODE=fixture`) không cần API key cloud hay phát sinh chi phí.
- **M2-T01 — Tenant Identity:** Quản lý vòng đời tenant/project, cấp phát/xoay vòng/thu hồi API key với xác thực constant-time, kiểm soát phạm vi (exact scopes) và cô lập dữ liệu bằng PostgreSQL RLS.
- **M2-T02 — Model Catalog & Bảo mật Endpoint:** Đăng ký provider, model logic, phiên bản model bất biến, bảng giá micro-unit và kiểm soát kết nối chặt chẽ (operator allowlist, kiểm tra CIDR/DNS/IP pinning, chống DNS rebinding và redirect).
- **M2-T03 — Policy Publication & Audit:** Xuất bản policy bất biến theo revision, đồng bộ alias công khai qua `GET /v1/models`, snapshot bất biến có kiểm tra freshness và nhật ký audit bền vững trong cùng transaction PostgreSQL.

### Lộ trình các giai đoạn tiếp theo
- **M3–M5 (Hoàn thiện MVP):** Routing engine & fallback plan (`M3`), rate limiting / admission / reliability engine (`M4`), ghi nhận usage, dự trữ ngân sách nguyên tử (atomic budget reservation) & đối soát (`M5`).
- **M6–M9 (Nâng cao & Production):** GPU-aware load balancing (`M6`), Python Semantic Routing service (`M7`), cổng vận hành production (`M8`) và đánh giá benchmark hệ thống (`M9`).

> [!NOTE]
> Việc đăng ký model hoặc xuất bản policy trong M2 **chưa kích hoạt routing hay gọi inference thực tế**. Public production inference chỉ được phép bật sau khi hoàn tất các cổng kiểm tra của **M5** và **M8**.

---

## Bắt đầu nhanh (Local Quickstart)

### 1. Yêu cầu môi trường
- **Go 1.26.12**.
- **PostgreSQL 16+** trên mạng riêng (khi chạy các tính năng Identity, Catalog và Policy).

### 2. Build và chạy ở chế độ Fixture (không cần PostgreSQL cho inference giả lập cơ bản)

Chạy từ thư mục gốc của repository:

Linux/macOS:

```sh
go build -buildvcs=false ./...
GATEWAY_MODE=fixture go run -buildvcs=false ./cmd/gateway
```

Windows PowerShell:

```powershell
go build -buildvcs=false ./...
$env:GATEWAY_MODE = 'fixture'
go run -buildvcs=false ./cmd/gateway
```

Cũng có thể dùng `./start.cmd` trên Windows hoặc `sh ./start.sh` trên Linux/macOS;
hai launcher chạy source bằng Go và chọn fixture nếu chưa đặt `GATEWAY_MODE`.
Fixture trả dữ liệu tổng hợp qua upstream loopback, không gọi cloud hoặc cần API key cloud.

Kiểm tra từ terminal khác:

```sh
curl --fail http://127.0.0.1:8081/readyz
```

Trong PowerShell có thể dùng `Invoke-RestMethod http://127.0.0.1:8081/readyz`.

- Chạy trực tiếp không đặt `GATEWAY_MODE` sẽ vào **disabled** (từ chối inference).
- Cổng lắng nghe mặc định: Public `127.0.0.1:8080` và Management `127.0.0.1:8081`.
- Cấu hình native lấy từ biến môi trường của process, không tự đọc `.env`. Docker Compose tự đọc `.env`; xem [.env.example](.env.example) để biết tên biến.
- Đổi listener bằng `GATEWAY_ADDR` và `GATEWAY_MANAGEMENT_ADDR`; dùng địa chỉ IP số và hai cổng khác nhau. Chỉ chấp nhận mode `fixture` hoặc `disabled`.

### 3. Thiết lập PostgreSQL cho Identity, Catalog & Policy (M2)

Đây là thiết lập **native cho development**, dùng khi kiểm thử riêng. Để chạy ứng dụng thường ngày, dùng stack Docker bên dưới. Với native cần PostgreSQL 16+, `psql` và database riêng. Tạo database mới bằng operator trên máy phát triển:

```sh
createdb -h 127.0.0.1 -U postgres hgw_dev
```

Nếu database đã tồn tại, kiểm tra trước hoặc dùng tên khác; không xóa để chạy lại.
Operator migration cần quyền tạo role/schema và chuyển ownership theo migration.
Ba kết nối phải tách riêng:

| Biến môi trường | Tài khoản/kết nối |
|---|---|
| `GATEWAY_MIGRATION_DATABASE_URL` | Operator của database `hgw_dev` |
| `GATEWAY_BOOTSTRAP_DATABASE_URL` | Login `gateway_bootstrap`, chỉ thuộc `hgw_identity_bootstrap` |
| `GATEWAY_IDENTITY_DATABASE_URL` | Login `gateway_app`, chỉ thuộc `hgw_app`; không owner/superuser/BYPASSRLS |

Đặt DSN trong shell, không ghi credential vào repository. Ví dụ PowerShell:
`$env:GATEWAY_MIGRATION_DATABASE_URL = Read-Host 'Operator DSN'`;
Bash: `read -r -s -p 'Operator DSN: ' GATEWAY_MIGRATION_DATABASE_URL; export GATEWAY_MIGRATION_DATABASE_URL`.
DSN loopback cục bộ có dạng `postgres://USER:URL_ENCODED_PASSWORD@127.0.0.1:5432/hgw_dev?sslmode=disable`;
kết nối từ xa cần TLS đã xác minh.

Chạy `go run -buildvcs=false ./cmd/migrate up` **trước khi cấp login**, để tạo group role.
Mở phiên operator bằng `psql "$env:GATEWAY_MIGRATION_DATABASE_URL"` (PowerShell)
hoặc `psql "$GATEWAY_MIGRATION_DATABASE_URL"` (Bash). Với hai login mới, chạy trong `psql`:

```sql
\set ON_ERROR_STOP on
CREATE ROLE gateway_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION;
CREATE ROLE gateway_bootstrap LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION;
GRANT hgw_app TO gateway_app;
GRANT hgw_identity_bootstrap TO gateway_bootstrap;
\password gateway_app
\password gateway_bootstrap
```

`\password` hỏi mật khẩu tương tác. Nếu login đã có, kiểm tra quyền/membership trước khi tái sử dụng.
Lựa chọn Bash khác là [init-roles.sh](deploy/docker/init-roles.sh), chạy sau migration với
`GATEWAY_ADMIN_DATABASE_URL`, `GATEWAY_APP_PASSWORD`, `GATEWAY_BOOTSTRAP_PASSWORD`;
script sẽ đặt lại mật khẩu hai login development.

Đặt hai DSN hạn chế bằng cách nhập biến môi trường tương tự operator, rồi chạy:

```sh
go run -buildvcs=false ./cmd/identity-bootstrap 'My tenant'
```

Giữ `tenant_id` và secret trả về một lần ở nơi riêng, không đưa output vào log/Git.
Để cho phép đăng ký endpoint, tạo file `catalog-policy.local.json` do operator quản lý
ngoài repository, thay `TENANT_ID_FROM_BOOTSTRAP` bằng UUID vừa cấp:

```json
{
  "rules": [{
    "id": "local-vllm",
    "tenant_id": "TENANT_ID_FROM_BOOTSTRAP",
    "kind": "vllm",
    "base_url": "http://127.0.0.1:8000/v1",
    "local": true,
    "private_networks": ["127.0.0.1/32"],
    "allow_loopback": true
  }],
  "egress_cidrs": ["127.0.0.1/32"]
}
```

Đặt đường dẫn tuyệt đối vào `GATEWAY_CATALOG_POLICY_FILE`: PowerShell dùng
`$env:GATEWAY_CATALOG_POLICY_FILE = 'C:\path\catalog-policy.local.json'`, Bash dùng
`export GATEWAY_CATALOG_POLICY_FILE=/absolute/path/catalog-policy.local.json`.
Không có file thì mọi endpoint bị từ chối; file không hợp lệ làm startup thất bại.
Rule gắn đúng tenant/kind/URL, không tự khởi động vLLM hay bật inference thật.

Giữ `GATEWAY_MODE=fixture` như bước 2, đặt `GATEWAY_IDENTITY_DATABASE_URL` của
`gateway_app`, rồi chạy `go run -buildvcs=false ./cmd/gateway`.
`/readyz` trên cổng management kiểm tra kết nối; `/admin/v1/...` và `/v1/models`
cần header `Authorization: Bearer <secret>` với scope phù hợp. Khi bật database,
inference fixture cũng cần xác thực. Cấu hình tự cài vẫn cần kiểm tra trên môi trường đó.

### 4. Chạy kiểm thử

Lệnh unit, contract và PostgreSQL integration cho từng hệ điều hành nằm trong
[tests/README.md](tests/README.md). Kết quả đã chạy và các giới hạn còn mở nằm trong
[evidence/README.md](evidence/README.md).

> [!NOTE]
> Fixture tối giản trước đây được giữ ở `compose.fixture.yaml`: `docker compose -f compose.fixture.yaml up --build`. Compose mặc định hiện chạy đầy đủ console, gateway và PostgreSQL M2 với production build.

---

## Docker — đường chạy mặc định

Docker Linux containers, Compose 2.20+ (đã chạy trên Desktop/Compose 2.23.3 Windows).
Không cần Go/Node/PostgreSQL trên host để chạy stack. Từ gốc repository, khởi tạo secret một lần bằng PowerShell 7:

```powershell
pwsh -File deploy/docker/initialize.ps1
docker compose up --build -d
docker compose ps -a
docker compose run --rm --no-deps bootstrap 'My tenant'
```

Bootstrap trả key đúng một lần cho operator: lưu riêng, nhập vào [console](http://127.0.0.1:5173),
không redirect output vào log/Git. Job bootstrap tắt Docker log driver.
Tùy chọn khi có Node/Playwright: từ `web/`, `node scripts/open-docker.mjs` mở browser;
thêm `--bootstrap` để **tạo tenant mới** và kết nối bằng key trong memory. Đóng browser không dừng Docker.

`compose.yaml` bao gồm `compose.prod.yaml`: Nginx non-root phục vụ build tĩnh, không chạy Vite;
gateway scratch non-root; PostgreSQL chỉ ở network nội bộ, không publish cổng host.
Console/public/management bind loopback 5173/8080/8081, đổi qua `HGW_CONSOLE_PORT`, `HGW_PUBLIC_PORT`, `HGW_MANAGEMENT_PORT`.
Startup: DB healthy → migrate → restricted roles → gateway healthy → console. `migrate`/`roles` Exited (0) là bình thường.
Container có filesystem read-only, tmpfs, cap_drop, no-new-privileges, giới hạn CPU/RAM/PID/log và restart policy.
Password mount theo service tại `/run/secrets/`, pgx dùng `PGPASSFILE`; không nhúng password vào image hoặc DSN environment.
File host trong `deploy/docker/.local/` có ACL riêng, gitignore/build-ignore; đây là file secret local, không phải vault mã hóa.
Initializer giữ nguyên secret có sẵn; giữ thư mục này cùng volume khi restart.

Database dùng volume `hybrid-ai-gateway-prod_postgres_data`.
`docker compose restart` khởi động lại; `docker compose down` dừng nhưng giữ dữ liệu.
Không dùng `down -v` nếu muốn giữ database. Log: `docker compose logs --tail 50 gateway console`.
Catalog mặc định deny endpoint: operator sửa `.local/catalog-policy.json` đúng tenant/kind/URL/CIDR rồi restart gateway.
`127.0.0.1` trong container không phải máy Windows; các target loopback của verification chỉ kiểm tra registration,
không chứng minh có vLLM hoặc provider khỏe. Không bật production inference.

Kiểm chứng Docker từ `web/`: đặt `HGW_DOCKER_ORIGIN=http://127.0.0.1:5173`,
`HGW_MANAGEMENT_ORIGIN=http://127.0.0.1:8081`, `HGW_PUBLIC_ORIGIN=http://127.0.0.1:8080`
rồi `node scripts/verify-docker.mjs`. Verifier tạo tenant riêng và recreate PostgreSQL để thử volume;
chỉ chạy trong môi trường kiểm chứng riêng, không chạy giữa phiên vận hành có người dùng.
[Báo cáo Docker](evidence/docker/REPORT.md) phân biệt kết quả thật và giới hạn còn lại.
TLS/domain/backup vận hành, hosted CI, M3–M9 và nghiệm thu production toàn hệ thống chưa được chứng nhận bởi lượt này.

## Console quản trị local M2 (native, tùy chọn)

Console trong `web/` dùng React/TypeScript/Vite, tiếng Việt. Cần Node.js 22.12+
(lượt triển khai dùng 22.23.2), npm, gateway và PostgreSQL theo bước 3 ở trên.
Fixture không database không có API quản trị.

Trong PowerShell, từ gốc repository, sau khi migration/bootstrap và đặt
`GATEWAY_IDENTITY_DATABASE_URL`, `GATEWAY_CATALOG_POLICY_FILE` như bước 3:

```powershell
$env:GATEWAY_MODE = 'disabled'
$env:GATEWAY_ADDR = '127.0.0.1:8080'
$env:GATEWAY_MANAGEMENT_ADDR = '127.0.0.1:8081'
go run -buildvcs=false ./cmd/gateway
```

Mở PowerShell thứ hai từ gốc repository:

```powershell
Set-Location web
npm ci
npm run dev
```

Mở [console local](http://127.0.0.1:5173), nhập key quản trị đã bootstrap.
Tạo project, cấp key theo scope cần thiết, rồi cấu hình Catalog theo thứ tự
provider → credential reference (nếu cần) → model → model version → endpoint → pricing.
Các trường liên quan có danh sách chọn từ API và cho nhập ID khác nếu cần. Chi tiết endpoint hiển thị provider, mô hình, phiên bản và bảng giá cùng phiên bản. Endpoint chỉ
được tạo khi khớp allowlist do operator cấu hình. Credential reference có dạng
`secret://TENANT_ID/PROVIDER_ID/VERSION` do operator cung cấp; không nhập cloud secret.
Ở Policy, mở bằng ID hoặc tạo mới, sau đó đi qua bốn bước Chọn endpoint → Soạn cấu hình → Xem trước → Xuất bản.
Quay lại giữa các bước giữ dữ liệu đang soạn trong tab; tải lại trang sẽ mất bản soạn chưa lưu.
Tạo phiên bản lưu nội dung bất biến; xuất bản là thao tác riêng sau đó.
Xem alias ở Tổng quan và sự kiện ở Audit. Lưu Policy ID/Version ID để mở lại;
không có API liệt kê toàn bộ policy/version. Revoke publication làm alias mất hiệu lực.

Bấm tên project để xem API key và mô hình liên quan, rồi bấm tên mô hình để chọn phiên bản,
xem endpoint và bảng giá trong cùng ngữ cảnh. Các liên kết giữ ID và cursor cần thiết trong URL để mở lại.
API key từ trang project được lọc theo project và điền sẵn phạm vi cấp key.
Tóm tắt Policy hiển thị khả năng bắt buộc, fallback và hạn mức bằng số tiền chính xác, cả trước khi tạo phiên bản lẫn trước khi xuất bản.

Tổng quan đọc trang đầu của các danh mục để gợi ý bước thiết lập tiếp theo.
Số mục chỉ phản ánh trang đã tải trong phạm vi quyền của API key, không phải tổng tài nguyên.
Danh sách project/API key hiện tối đa 100 và chưa có tải tiếp. Catalog có phân trang, việc lọc theo project/phiên bản thực hiện trên từng trang.
API chưa hỗ trợ tra riêng project bằng GET theo ID, liệt kê policy theo project, hoặc báo cáo usage/lỗi/độ trễ/chi phí cho console.
Các giới hạn này được hiển thị tại màn hình liên quan.

Form cấp API key cho chọn quyền bằng checkbox, ngày/giờ hết hạn và độ lệch UTC.
Độ lệch mặc định lấy từ trình duyệt; giờ được chuyển sang UTC RFC3339 khi gửi. Quyền cấp key vẫn do backend kiểm tra.
Key chỉ giữ trong memory; refresh/ngắt kết nối xóa key và cache. Nhập lại key sau
refresh rồi mở resource bằng ID/URL. Secret cấp/rotate chỉ hiện một lần trong dialog;
đóng dialog là xóa khỏi UI. Không có API lấy lại secret. Vite chỉ bind loopback,
proxy cố định admin sang 8081, alias sang 8080; không cần CORS wildcard.
Dev proxy không phải cấu hình triển khai production. Production inference vẫn đóng.

Nếu thấy 409, đọc trạng thái đã refresh và quyết định lại; không ghi đè revision.
Nếu “Chưa xác định kết quả”, giữ operation/resource ID, đọc lại resource và Audit,
không gửi lại create/rotate/publish khi chưa đối soát. Mất response không chứng minh rollback.

Kiểm chứng từ `web/`: `npm run lint`, `npm run typecheck`, `npm run test`,
`npm run build`, `npm run test:e2e`. Cài browser một lần bằng
`npx playwright install chromium`. E2E cần Go, PostgreSQL native 16+ với
`initdb`, `pg_ctl`, `psql` trên PATH; cổng 8080/8081/5173 phải rảnh.
Runner tạo cluster trust **mới chỉ trên loopback**, restricted roles, bootstrap tenant
và gateway disabled riêng; không dùng database cá nhân. Sau test dừng gateway/cluster,
giữ cluster đã dừng trong `web/.runtime/` để điều tra; Vite chặn truy cập thư mục này.
Không bật screenshot/video/trace cho bước có secret. Chạy toàn bộ với raw evidence:
`pwsh -File scripts/verify.ps1` từ `web/`; kết quả ở `evidence/frontend/<run>/`.
Các test HTTP lỗi được ghi nhãn riêng, không được coi là bằng chứng PostgreSQL.

Trạng thái kiểm chứng hiện hành: [evidence frontend](evidence/frontend/REPORT.md).

## Cấu trúc thư mục chính

- `cmd/` — Các entrypoint CLI: `gateway`, `migrate`, `identity-bootstrap`, `healthcheck`.
- `internal/` — Các module lõi theo kiến trúc feature-first (`app`, `tenant`, `identity`, `catalog`, `governance`, `configuration`, `audit`, `provider`, `inference`, `streaming`, `config`, `platform`).
- `migrations/` & `queries/` — Schema PostgreSQL (`goose`) và truy vấn sinh mã (`sqlc`).
- `api/` — Hợp đồng OpenAPI (`admin.yaml`, `inference.yaml`) và Protobuf (`semantic.proto`).
- Hợp đồng HTTP quản trị M2 hiện hành: [admin-m2.yaml](api/openapi/admin-m2.yaml). `admin.yaml` dành cho M5 chưa triển khai.
- `tests/` — Kiểm thử contract cho Inference API và streaming.
- `evidence/` — Báo cáo M1/M2, metadata kiểm thử và chỉ mục kết quả hiện hành.
- `scaffold/` — Đặc tả dự kiến cho phần chưa triển khai; không phải runtime đã nghiệm thu.
