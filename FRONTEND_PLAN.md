<!-- Purpose: implementation plan for the local M2 management console. Proposed work; not milestone acceptance evidence. -->

# Kế hoạch giao diện Hybrid AI Gateway

## 1. Mục tiêu và phạm vi

Có thể làm giao diện trước M3–M5. Bản đầu tiên là **console quản trị M2 cho development nội bộ**, giúp thao tác với backend đang có: tenant, project, API key, provider, model, endpoint, pricing, policy và audit.

Kết quả cần đạt: người dùng chạy gateway với PostgreSQL, mở console, nhập API key đã được bootstrap, tạo cấu hình catalog, publish policy và đọc lại alias/audit đã lưu. Việc publish policy chưa kích hoạt inference thật.

Snapshot lập kế hoạch ban đầu tại commit `d1fc3a0` được giữ bên dưới để tham khảo.
Lượt triển khai console hiện tại dùng contract riêng `api/openapi/admin-m2.yaml` (38 operation),
giữ nguyên `admin.yaml` dành cho M5. Frontend đã được tạo trong `web/`; không thay đổi
trạng thái nghiệm thu M0–M2. Kết quả thực thi hiện hành xem `evidence/frontend/REPORT.md`.

Phạm vi đầu tiên không bao gồm tài khoản email/password, đăng ký tenant qua web, SSO, dashboard số liệu production, routing thực thi, quota, thanh toán hoặc GPU monitoring. Các phần này phụ thuộc backend sau M2. Giữ public production inference tắt theo gate M5/M8 hiện hành.

## 2. Những giới hạn cần giải quyết đúng từ đầu

| Phát hiện từ source | Ảnh hưởng đến kế hoạch |
|---|---|
| Admin chỉ được đăng ký ở management listener; `/v1/models` ở public listener | Dev proxy phải đi đúng hai cổng, mặc định management `8081`, public `8080` |
| Admin handler chỉ xuất hiện khi có `GATEWAY_IDENTITY_DATABASE_URL` | Chạy fixture không database chưa đủ cho console M2; 404 phải hướng dẫn cấu hình, không tự chuyển sang dữ liệu giả |
| Đã có `api/openapi/admin-m2.yaml` và `tests/contract/admin/` trong working tree hiện hành | Tái sử dụng contract M2; `admin.yaml` giữ nguyên scaffold M5 |
| Chưa có login/session/me API | Console local dùng Bearer API key nhập thủ công; chưa có cơ sở tự nhận diện role hoặc scope của phiên |
| Chưa có API list policy và list policy version | Bản đầu hỗ trợ tạo mới và mở theo ID; trang danh sách đầy đủ cần bổ sung API riêng |
| Nhiều trường catalog bị loại khỏi JSON response | UI không thể mở form sửa đầy đủ từ dữ liệu trả về; không khôi phục URL/reference bằng dữ liệu giả |
| M0 chưa đóng kiểm chứng Valkey/Docker/race | Không cản xây console local; vẫn giữ các gate này khi nghiệm thu nền tảng |

Nguồn wiring: [app.go](internal/app/app.go), [identity.go](internal/app/identity.go). Nguồn hành vi: các handler bên dưới và [runtime test catalog](internal/catalog/runtime_test.go), [runtime test identity](internal/identity/runtime_test.go), [publication tests](internal/governance/publication_test.go).

## 3. Công nghệ và cấu trúc dự kiến

Đề xuất **React + TypeScript + Vite**, React Router cho điều hướng, TanStack Query cho dữ liệu API, CSS với design token dùng chung. Dùng Vitest/Testing Library cho logic và tương tác, Playwright cho luồng trình duyệt. Chốt phiên bản tương thích, Node.js được hỗ trợ và lockfile lúc khởi tạo; không để dependency trôi theo `latest` trong CI.

Console là SPA với Go giữ nghiệp vụ và phân quyền. Chưa cần thêm lớp ứng dụng SSR cho phạm vi local này. React có hướng dẫn dùng build tool cho ứng dụng tự tổ chức; Vite có proxy theo đường dẫn phục vụ development. Tham khảo [React: Creating a React App](https://react.dev/learn/creating-a-react-app) và [Vite: Server Options](https://vite.dev/config/server-options).

Cấu trúc frontend đã được triển khai theo các nhóm sau:

```text
web/
  package.json, package-lock.json, index.html, vite.config.ts
  src/
    app/                 # router, layout, providers
    lib/api/             # fetch, DTO, decode, errors, money
    components/          # table, form, dialog, badge, empty/error states
    features/
      connection/        # key trong memory, kết nối/ngắt kết nối
      overview/
      tenant/
      projects/
      api-keys/
      catalog/           # providers, credential refs, models, versions, endpoints, pricing
      policies/
      audit/
    styles/              # tokens, base, layout
    test/                # setup và HTTP fixtures dùng trong test
  e2e/                   # browser tests với API thật và failure fixtures
```

Giữ một kế hoạch này; hướng dẫn chạy sau triển khai cập nhật vào README gốc. Không tạo thêm README cho từng màn hình.

## 4. Bố cục và màn hình

Console dùng tiếng Việt; giữ tên provider, mã lỗi và tên trường kỹ thuật khi cần đối chiếu API. Sidebar gồm Tổng quan, Project, API key, Catalog, Policy, Audit, Tenant. Header hiển thị tenant hiện tại, môi trường local và trạng thái kết nối. Không có tenant switcher toàn hệ thống vì backend chỉ cho phép tenant gắn với key.

Ưu tiên giao diện sáng, bảng dễ đọc, màu nhấn xanh, trạng thái bằng cả chữ và màu. Sidebar thu gọn ở màn hình nhỏ; form hỗ trợ bàn phím, label rõ, focus trong dialog và lỗi gắn với trường nhập. Không dùng biểu đồ trang trí khi chưa có dữ liệu.

| Màn hình | Hành vi bản đầu | Điều không suy diễn |
|---|---|---|
| Kết nối | Nhập API key; kiểm tra tenant bằng API; ngắt kết nối | Không giả lập đăng nhập email/password hoặc tự gán admin |
| Tổng quan | Readiness, tenant hiện tại, liên kết vào các phân hệ | Không hiển thị tổng request/token/chi phí/latency từ số giả |
| Tenant | Đọc tên/trạng thái; sửa tên và active với xác nhận | Không tạo hoặc liệt kê mọi tenant |
| Project | Danh sách, tạo, sửa tên/trạng thái | Không có xóa project vì backend chưa có route đó |
| API key | Danh sách metadata/scopes/expiry; cấp, rotate, revoke | Secret chỉ xuất hiện một lần sau cấp/rotate; không có xem lại |
| Provider | Danh sách, tạo theo kind, bật/tắt | Không có nút gọi thử provider khi chưa có API tương ứng |
| Credential reference | Tạo reference do operator cung cấp; xem metadata và bật/tắt | Không nhập/lưu API key cloud như thể đã tích hợp secret manager |
| Model | Tạo model/capabilities, visibility, bật/tắt | Catalog visible chưa đồng nghĩa alias đã publish |
| Model version | Chọn model rồi tải version; tạo version mới; bật/tắt | Nội dung version bất biến; không có sửa đè upstream model |
| Endpoint | Tạo endpoint theo allowlist operator; metadata, bật/tắt, historical target | URL nhập khi tạo không có nghĩa được phép gọi hoặc đang healthy |
| Pricing | Tạo phiên bản giá, xem giá lịch sử theo pricing ID, bật/tắt | Chưa phải hóa đơn hoặc usage billing |
| Policy | Tạo policy; mở theo ID; tạo immutable version; preview, publish/revoke | Chưa có danh sách/history đầy đủ; chưa có routing simulator |
| Alias công khai | Xem alias thật từ `/v1/models` sau publication | Không giả định alias đó chạy được trên fixture inference |
| Audit | Tải trang sự kiện, xem action, ID, thời điểm, correlation và outcome | Không có nội dung prompt, response, secret hoặc log inference |

Tenant/project bị vô hiệu hóa hoặc key đang dùng bị revoke có thể làm mất quyền ngay. Dialog xác nhận phải mô tả hậu quả này; không hứa có thể bật lại bằng cùng phiên.

## 5. Ánh xạ màn hình vào API đang có

Tất cả `/admin/v1/...` dùng management listener và `Authorization: Bearer <key>`. Scope là điều kiện cần; backend còn kiểm tra tenant/project, scope cấp con và trạng thái thực tại mỗi thao tác.

| Phân hệ | Route hiện có | Scope chính |
|---|---|---|
| Tenant | `GET/PATCH /admin/v1/tenant` | đọc `identity:read`; ghi `tenant:write` |
| Project | `GET/POST /admin/v1/projects`; `PATCH /admin/v1/projects/{id}` | đọc `identity:read`; ghi `projects:write` |
| API key | `GET/POST /admin/v1/api-keys`; `POST /admin/v1/api-keys/{id}/rotate`; `DELETE /admin/v1/api-keys/{id}` | đọc `identity:read`; ghi `keys:write` |
| Catalog | `GET/POST /admin/v1/{resource}`; `PATCH /admin/v1/{resource}/{id}/state` | `catalog:read`, `catalog:write` |
| Model visibility | `PATCH /admin/v1/models/{id}/visibility` | `catalog:write` |
| Historical pricing | `GET /admin/v1/model-pricing/{id}` | `catalog:read` |
| Historical target | `GET /admin/v1/endpoints/{id}/history` | `catalog:read` |
| Policy | `POST /admin/v1/policies`; `GET /admin/v1/policies/{id}` | ghi `policy:write`; đọc `policy:read` |
| Policy version | `POST /admin/v1/policies/{id}/versions`; `GET /admin/v1/policies/{id}/versions/{version}` | ghi `policy:write`; đọc `policy:read` |
| Publication | `POST /admin/v1/policies/{id}/publish`; `POST /admin/v1/policies/{id}/revoke` | `policy:write` |
| Alias | `GET /v1/models?after=...` trên public listener | `inference:invoke` |
| Audit | `GET /admin/v1/audit?after=...` | `audit:read` |
| Readiness | `GET /readyz` trên management listener | Không chứng minh quyền quản trị hoặc readiness từng provider |

`{resource}` của catalog chỉ gồm `providers`, `provider-credentials`, `models`, `model-versions`, `endpoints`, `model-pricing`. `GET /admin/v1/model-versions` bắt buộc có `model_id`. Giá trị `{version}` của policy là UUID version, không phải ordinal hiển thị.

Nguồn contract: [tenant handler](internal/tenant/handler.go), [identity handler](internal/identity/handler.go), [catalog handler](internal/catalog/handler.go), [governance handler](internal/governance/handler.go), [audit store/handler](internal/audit/store.go), [scopes](internal/tenant/context.go).

### Chi tiết dữ liệu cần giữ đúng

- Catalog trả `data`, `limit`, `next_after`; cursor có thể dẫn tới trang kết thúc rỗng. Không tự suy ra total count hoặc tổng số trang. Mọi tìm kiếm/sort ở client phải ghi rõ chỉ áp dụng dữ liệu đã tải.
- Project/API key hiện giới hạn 100, chưa có continuation API. Không dựng pagination giả hoặc gọi số phần tử trả về là tổng toàn hệ thống.
- Audit trả `data`, `limit`, chưa có `next_after`. DTO đang dùng tên trường Go như `OperationID`, `ResourceID`, `OccurredAt`, `Outcome`; không tự giả định snake_case. Đối chiếu response thực ở bước contract; nếu giữ nguyên API thì adapter map rõ, `after` dùng `OperationID` cuối trang. Không đặt thứ tự cursor thành cam kết sắp xếp theo thời gian.
- Một số `data` có thể là `null`; decoder chuẩn hóa thành mảng rỗng chỉ sau HTTP thành công và đúng schema. Không biến network/authorization error thành trạng thái không có dữ liệu.
- Catalog state/visibility gửi `revision`; policy version/publish/revoke gửi `expected_revision`. Luôn dùng revision đã đọc từ server, xử lý 409 bằng đọc lại và cho người dùng xem thay đổi, không âm thầm ghi đè.
- Pricing/spending dùng số nguyên micro-unit, kèm currency và `unit_tokens`. Dùng decimal string trong form và cách đọc/ghi JSON bảo toàn int64; chọn thư viện phù hợp lúc triển khai. Không cho `JSON.parse`/JavaScript number làm tròn số lớn rồi ghi ngược. Kiểm tra riêng mốc vượt `Number.MAX_SAFE_INTEGER`; UTC/RFC3339 cho thời điểm.
- Capability dùng tên canonical như `context_tokens`, `max_output_tokens`, `structured_output`, `embedding_dimensions`; không dùng tên storage lịch sử trong payload mới.
- Response endpoint không có `base_url`, `credential_id`, `policy_id`, `capacity_domain`; model version không có `upstream_model`; credential reference không có `reference`. Chỉ hiển thị metadata đã trả, xóa input nhạy cảm sau submit, không cache riêng để tạo ảo giác API trả đủ dữ liệu.
- Error hiện có hai dạng: `{error: {code, message, ...}}` và `{error: "policy_conflict"}`/`{error: "policy_snapshot_unavailable"}`. API client phải hiểu cả hai; không yêu cầu đổi toàn backend để phục vụ UI.

## 6. Kết nối, phiên làm việc và mutation

### Development local

Vite chỉ bind loopback. Đề xuất proxy `/gateway-admin/` sang `127.0.0.1:8081/admin/v1/`, `/gateway-models` sang `127.0.0.1:8080/v1/models`, `/gateway-ready` sang `127.0.0.1:8081/readyz`. Rewrite phải giữ path/query đúng; không proxy rộng toàn management listener hoặc nhận URL target tùy ý từ form.

Không bật CORS wildcard hoặc bind cả gateway/Vite ra Internet để nối giao diện. Vite proxy chỉ phục vụ development; chia sẻ cho nhiều người hoặc deploy cần phương án cùng origin, HTTPS, bảo vệ management network và cơ chế phiên phù hợp riêng. Chưa đưa remote deployment vào điều kiện hoàn thành console local.

API key nhập trong UI chỉ giữ trong memory của phiên/tab; refresh phải nhập lại. Không lưu trong localStorage/sessionStorage, URL, build-time `VITE_*`, query cache, log hoặc analytics. Không nhúng bootstrap key cố định vào JavaScript. Xóa key, abort request cũ và clear cache khi ngắt kết nối/đổi key; cache tách theo phiên và project context.

Pilot dùng key quản trị đã bootstrap với quyền phù hợp. UI thử `GET /admin/v1/tenant`; nếu 401 thì báo key không hợp lệ/hết hiệu lực, nếu 403 thì báo thiếu quyền đọc cần cho console, nếu 503 thì báo backend chưa sẵn sàng. Không parse key như JWT hoặc suy ra scope từ key của người khác. Các 403 ở màn hình khác vẫn là quyết định authoritative của backend.

### Các thao tác có tác động

Fetch có timeout và `AbortController`; read chỉ retry hữu hạn với lỗi phù hợp. Mọi mutation tắt tự retry, có trạng thái đang gửi và chặn bấm lặp. Abort/timeout không chứng minh server đã rollback.

`outcome_unknown` hoặc mất kết nối sau khi gửi phải hiện “Chưa xác định kết quả”, giữ `operation_id`/`resource_id` nếu có và hướng dẫn đọc lại resource/audit. Không toast thành công hoặc tự POST lần nữa. Nếu thiếu read/list API để đối soát, dừng retry và chuyển kiểm tra cho operator.

Secret mới cấp/rotate chỉ hiện trong dialog một lần; copy do người dùng chủ động, không giữ trong query cache hoặc artifact test. Nếu response bị mất, không có chức năng lấy lại secret: đối soát trạng thái key trước khi quyết định revoke/cấp mới. Chỉ báo mutation hoàn tất sau response xác nhận; các luồng quan trọng phải đọc lại trạng thái đã lưu.

Với policy, UI tạo candidates từ catalog thật, giữ hard constraints `local_only`, `allow_cloud`, region, capabilities và ID version/pricing. Preview chỉ là nội dung sẽ publish, không mô phỏng kết quả routing. Revoke gửi `expected_revision` và bỏ `version_id`.

## 7. Thứ tự triển khai và tiêu chí đạt

| Bước | Công việc và file chính dự kiến | Điều kiện hoàn thành |
|---|---|---|
| UI-01 — Contract | Tái sử dụng `api/openapi/admin-m2.yaml`; đối chiếu handlers/DTO/test; DTO/decoder sinh từ contract hiện hành | Mapping route/schema khớp response thật; không ghi API dự kiến như đã tồn tại |
| UI-02 — Khung và kết nối | Khởi tạo `web/`, scripts/lockfile, router/layout, styles, `lib/api`, `features/connection`, dev proxy | Chạy được trên Windows; nhập key đọc tenant thật; refresh/ngắt kết nối xóa key/cache; đủ trạng thái loading/401/403/404/503 |
| UI-03 — Identity | `features/tenant`, `projects`, `api-keys`; table/form/secret dialog dùng chung | Tạo project, cấp/rotate/revoke key rồi kiểm tra lại bằng API; quyền thiếu và mất phiên hiển thị đúng |
| UI-04 — Catalog | `features/catalog`; luồng provider → credential reference nếu cần → model → version → endpoint → pricing | Dữ liệu lưu PostgreSQL và tải lại được; endpoint bị từ chối hiển thị đúng; lỗi revision không ghi đè |
| UI-05 — Governance | `features/policies`, `audit`, `overview`; xem alias | Tạo policy/version, publish, thấy alias qua API public và audit; revoke làm alias biến mất; mở lại bằng ID sau reload |
| UI-06 — Kiểm chứng | `web/e2e`, test scripts, README gốc, CI frontend nếu cần và evidence theo lượt | Build/lint/typecheck/test đạt; browser E2E với database cô lập; ghi rõ lỗi và gate chưa chạy |

Bắt đầu bằng UI-01 và UI-02, sau đó làm từng luồng thật theo thứ tự trên. Có thể dùng HTTP fixtures trong test và khi xây component, nhưng console chạy bình thường phải dùng API thật; không fallback sang demo khi backend lỗi.

UI-01 hiện dùng `api/openapi/admin-m2.yaml`, không sửa `admin.yaml` dành cho M5.
DTO TypeScript và schema decoder được sinh bằng `web/scripts/contract.mjs`, đối chiếu với handler/test hiện hành.

### Khoảng trống API để nâng UX sau luồng đầu

Các route sau **chưa tồn tại**, là backlog đề xuất, không được gọi trước khi backend triển khai:

| Đề xuất | Lý do | Bản đầu vẫn dùng được bằng cách |
|---|---|---|
| `GET /admin/v1/policies?after=...` | Khôi phục danh sách policy sau reload | Tạo mới hoặc mở bằng policy ID do người dùng cung cấp |
| `GET /admin/v1/policies/{id}/versions?after=...` | Duyệt toàn bộ lịch sử version | Mở active version hoặc version ID đã biết; không gọi là lịch sử đầy đủ |
| API mô tả principal/scope hiện tại | Điều khiển nút theo scope đã được server xác nhận | Pilot dùng key phù hợp; xử lý 403 từng request |
| Pagination cho project/key nếu vượt 100 | Tránh danh sách bị cắt mà UI không biết | Hiện giới hạn 100; không hứa truy cập mọi bản ghi |

Nếu bổ sung các API này: contract trước, query/handler đúng tenant/project/RLS, test authorization và pagination, rồi mới bật chức năng tương ứng ở UI. Không thêm truy vấn trực tiếp database từ frontend.

## 8. Kiểm thử và Definition of Done

Các script đã có trong `web/package.json`: `npm run lint`, `npm run typecheck`, `npm run test`, `npm run build`, `npm run test:e2e`. Dùng `npm ci` với lockfile để cài lặp lại. Hướng dẫn chạy console trong README gốc; runner `web/scripts/verify.ps1` lưu evidence theo lượt. Lệnh Go và cách chuẩn bị PostgreSQL theo [tests/README.md](tests/README.md).

Kiểm thử bắt buộc theo hành vi:

1. DTO/contract: error hai dạng; data rỗng/null; cursor trang rỗng; audit đúng casing; UTC và int64/micro-unit không mất chính xác.
2. UI: loading, empty, unavailable, forbidden; validation form; bàn phím/focus; pending mutation; 409 và `outcome_unknown`; không retry create/rotate/publish.
3. Browser + PostgreSQL thật: kết nối key A → tạo project/key → tạo catalog → policy/version → publish → alias xuất hiện → audit có event → reload nhập lại key, mở resource đã lưu → revoke alias/key và kiểm tra hiệu lực.
4. Isolation: đổi key/tenant phải xóa dữ liệu phiên cũ; key project không quản trị project khác; không gửi tenant override để vượt quyền. Gateway vẫn không phục vụ `/admin/...` ở public listener.
5. Failure injection có kiểm soát: mất response mutation, key hết hiệu lực giữa phiên, DB down, endpoint denied, revision stale. Phân biệt test fixture với test hạ tầng thật trong báo cáo.
6. Thử layout ở 390px, 768px và desktop; form/table/dialog dùng được, không lộ credential trong console log, URL hoặc ảnh chụp. Playwright trace/video/network artifact phải tắt cho bước chứa secret hoặc được xử lý trước khi lưu.

Hoàn thành console local khi UI-01–UI-06 đạt, người dùng thao tác được luồng thật và đọc lại dữ liệu sau reload, hướng dẫn chạy tái hiện được, không dùng mock để báo tính năng thật đã hoàn thành. Lưu lệnh, exit status, môi trường và log đã che dữ liệu nhạy cảm dưới một lượt `evidence/frontend/`; cập nhật chỉ mục evidence khi đã thực thi. Không đổi trạng thái M0–M2 sang hoàn tất chỉ vì frontend chạy.

## 9. Mở rộng theo backend sau này

| Backend được triển khai | Giao diện bổ sung khi đã có contract/API |
|---|---|
| M3 | Giải thích routing decision, strategy/fallback và simulation nếu có API |
| M4 | Rate limit, admission, circuit breaker, trạng thái hàng đợi |
| M5 | Usage, budget, ledger/reconciliation và billing; sau đó mới xem xét playground inference thật theo gate |
| M6 | GPU pool, capacity và load balancing |
| M7 | Quản lý semantic routing theo quyền được cấp |
| M8–M9 | Vận hành production, rollout, benchmark và evaluation |

Các màn hình tương lai chưa nằm trong navigation chính của bản đầu. Giữ cấu trúc feature để bổ sung khi backend sẵn sàng, tránh tạo hàng loạt trang trống.

## 10. Trạng thái của kế hoạch

Cập nhật 21/12/2026: chạy mặc định bằng Docker Compose production build, không còn dùng Vite runtime.
Decoder dùng validator sinh sẵn khi build để giữ CSP. Xem `evidence/docker/REPORT.md` cho kiểm chứng mới và giới hạn production.

Lượt console local `20261220T120128Z`: **COMPLETED_VERIFIED** trong phạm vi UI-01–UI-06.
Không thay đổi nghiệm thu M0–M2/production. Command, raw log, giới hạn và danh mục file:
[báo cáo frontend](evidence/frontend/REPORT.md).

| Checklist | Trạng thái thực hiện |
|---|---|
| [x] UI-01 | Contract M2 tái sử dụng; DTO/decoder chính xác, exact int64, contract Go pass |
| [x] UI-02 | Kết nối tenant thật, memory-only key, cancellation/cache isolation, fixed dev proxy |
| [x] UI-03 | Tenant/project/key đã nối API; browser project create, issue/rotate/revoke và secret một lần pass |
| [x] UI-04 | Catalog/credential reference/version/endpoint/pricing thật; historical ID, 409 và endpoint deny pass |
| [x] UI-05 | Policy/version theo ID, preview/publish/revoke, aliases/audit, reload/readback pass |
| [x] UI-06 | npm ci/lint/typecheck/17 unit/build/8 browser pass; native PostgreSQL outage/recovery; ảnh 390/768/1440; README/evidence |

- `VERIFIED_SOURCE`: đã đối chiếu composition root, routes, DTO, scope, redaction, revision và các runtime/publication test liên quan.
- Snapshot `NOT_RUN` của lượt lập kế hoạch đã được thay bằng triển khai `web/`; trạng thái kiểm chứng từng UI-0x bên dưới là trạng thái lượt triển khai hiện tại.
- Kết quả kiểm chứng backend trước đây và giới hạn M0–M2 xem [evidence/README.md](evidence/README.md), [báo cáo M2](evidence/m2/REPORT.md).
- Lượt này giữ nguyên các thay đổi backend M0–M2 có trước, không sửa Go/contract/matrix, không commit/push/merge/deploy.
