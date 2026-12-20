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
| **Ngôn ngữ & Runtime** | Go **1.26.11** (`cmd/gateway`, `cmd/migrate`, `cmd/identity-bootstrap`, `cmd/healthcheck`) |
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
- **Go 1.26.11**.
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

Đây là thiết lập **native cho development**; Compose đi kèm chỉ chạy fixture và chưa cấu hình PostgreSQL M2. Cần PostgreSQL 16+, `psql` và database riêng. Tạo database mới bằng operator trên máy phát triển:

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
> Có thể build và chạy nhanh chế độ giả lập (`GATEWAY_MODE=fixture`) bằng Docker Compose (`docker compose up --build`). Việc chạy thực tế toàn bộ stack PostgreSQL M2 trên Docker và Windows chưa được xác minh đầy đủ.

---

## Cấu trúc thư mục chính

- `cmd/` — Các entrypoint CLI: `gateway`, `migrate`, `identity-bootstrap`, `healthcheck`.
- `internal/` — Các module lõi theo kiến trúc feature-first (`app`, `tenant`, `identity`, `catalog`, `governance`, `configuration`, `audit`, `provider`, `inference`, `streaming`, `config`, `platform`).
- `migrations/` & `queries/` — Schema PostgreSQL (`goose`) và truy vấn sinh mã (`sqlc`).
- `api/` — Hợp đồng OpenAPI (`admin.yaml`, `inference.yaml`) và Protobuf (`semantic.proto`).
- `tests/` — Kiểm thử contract cho Inference API và streaming.
- `evidence/` — Báo cáo M1/M2, metadata kiểm thử và chỉ mục kết quả hiện hành.
- `scaffold/` — Đặc tả dự kiến cho phần chưa triển khai; không phải runtime đã nghiệm thu.
