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

```mermaid
flowchart LR
    Client["AI Agents / RAG / Apps"] --> Public["Public HTTP / Inference API"]
    Public --> Auth["Identity & Governance (RLS / Scopes)"]
    Auth --> Plan["Routing & Policy Snapshot"]
    Plan --> Exec["Execution & Admission (M3–M5)"]
    Exec --> Adapter["Provider Adapter"]
    Adapter --> Local["Local Engines (vLLM / SGLang / Ollama)"]
    Adapter --> Cloud["Cloud Providers (OpenAI / Anthropic / Gemini)"]

    Admin["Private Control Plane"] --> Catalog["Catalog & Policy Publication"]
    Catalog --> PG[("PostgreSQL 16+")]
    Auth --> PG
```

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
- **Go 1.26.11** (các file thực thi M2-T01 cũ đã bị loại bỏ để tránh chạy nhầm bản cũ).
- **PostgreSQL 16+** trên mạng riêng (khi chạy các tính năng Identity, Catalog và Policy).

### 2. Build và chạy ở chế độ Fixture (không cần PostgreSQL cho inference giả lập cơ bản)

Chạy từ thư mục gốc của repository:

```sh
go build -buildvcs=false ./...
go run -buildvcs=false ./cmd/gateway
```

- Chế độ mặc định của gateway là **disabled** (từ chối inference).
- Để thử nghiệm luồng inference giả lập cục bộ không cần API key cloud, đặt biến môi trường `GATEWAY_MODE=fixture`.
- Cổng lắng nghe mặc định: Public `127.0.0.1:8080` và Management `127.0.0.1:8081`.

### 3. Thiết lập PostgreSQL cho Identity, Catalog & Policy (M2)

Hệ thống tách biệt 3 kết nối cơ sở dữ liệu theo nguyên tắc tối thiểu đặc quyền:
1. **Migrate** bằng DSN của operator (`GATEWAY_MIGRATION_DATABASE_URL`).
2. **Bootstrap tenant** bằng tài khoản bootstrap hạn chế (`GATEWAY_BOOTSTRAP_DATABASE_URL`).
3. **Chạy Gateway** bằng tài khoản ứng dụng không phải owner (`GATEWAY_IDENTITY_DATABASE_URL`) cùng danh sách endpoint cho phép do operator kiểm soát (`GATEWAY_CATALOG_POLICY_FILE`, mặc định fail-closed nếu thiếu allowlist).

```sh
go run -buildvcs=false ./cmd/migrate up
go run -buildvcs=false ./cmd/identity-bootstrap 'My tenant'
go run -buildvcs=false ./cmd/gateway
```

### 4. Chạy kiểm thử

```sh
go test ./...
go test -race ./...
go vet ./...
PG_BINDIR=/path/to/postgresql/bin bash internal/governance/testdata/run-postgres.sh -v -race
```

> [!NOTE]
> Có thể build và chạy nhanh chế độ giả lập (`GATEWAY_MODE=fixture`) bằng Docker Compose (`docker compose up --build`). Việc chạy thực tế toàn bộ stack PostgreSQL M2 trên Docker và Windows chưa được xác minh đầy đủ.

---

## Cấu trúc thư mục chính

- `cmd/` — Các entrypoint CLI: `gateway`, `migrate`, `identity-bootstrap`, `healthcheck`.
- `internal/` — Các module lõi theo kiến trúc feature-first (`app`, `tenant`, `identity`, `catalog`, `governance`, `configuration`, `audit`, `provider`, `inference`, `streaming`, `config`, `platform`).
- `migrations/` & `queries/` — Schema PostgreSQL (`goose`) và truy vấn sinh mã (`sqlc`).
- `api/` — Hợp đồng OpenAPI (`admin.yaml`, `inference.yaml`) và Protobuf (`semantic.proto`).
- `tests/` — Kiểm thử contract cho Inference API và streaming.
