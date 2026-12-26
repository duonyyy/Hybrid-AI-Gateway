# Rà soát câu chữ và luồng console M2

Ngày thực hiện 22/12/2026. Phạm vi được giao là giải nén và áp dụng product-ui-language để sửa trực tiếp giao diện hiện có. Console dành cho người vận hành kỹ thuật, dùng tiếng Việt theo quy ước hiện hành. Giữ các tên Project, API key, Catalog, Policy, Audit và Tenant trong điều hướng.

## Thay đổi và hành vi

| Vị trí | Trước đây | Hành vi sau sửa |
|---|---|---|
| `components/common.tsx`, `features/connection/` | Mọi lỗi đều dẫn tới Audit bằng liên kết tải lại trang, làm mất key trong memory | Chỉ lỗi chưa rõ kết quả ghi có liên kết Audit. Điều hướng nội bộ giữ phiên. Kết nối lỗi đưa focus về ô API key, giải thích quyền identity:read |
| `components/common.tsx`, các form feature | Nút Lưu dùng cả cho đọc, xem trước và ghi | Nút nêu việc sẽ làm, gồm Tạo project, Cấp API key, Tra cứu, Xem trước, Tạo phiên bản và Xuất bản phiên bản này |
| `features/api-keys/`, `projects/`, `tenant/` | Rotate/Revoke và xác nhận chung, không chỉ rõ đối tượng | Thay API key/Thu hồi, xác nhận theo đúng thao tác và đối tượng. Cấp key yêu cầu chọn phạm vi rõ ràng. Secret chỉ hiện một lần |
| `features/catalog/ResourceField.tsx` và `Catalog.tsx` | Nhập nhiều ID thủ công dù đã có API danh mục | Chọn provider, project, mô hình, phiên bản, bản ghi xác thực từ API. Có lựa chọn Nhập ID khác khi tài nguyên nằm ngoài trang tải về. Chọn mô hình để xem phiên bản. URL danh mục không hợp lệ về Provider |
| `features/policies/` | Người dùng có thể chọn bảng giá khác phiên bản endpoint. Bản xem trước còn tồn tại sau khi sửa form | Danh sách bảng giá lọc theo phiên bản endpoint. Nêu lý do khóa nút. Sửa nội dung hoặc danh sách endpoint hủy bản xem trước. Đổi Policy ID làm mới bộ soạn. Không cho xuất bản lại phiên bản đang hoạt động |
| `features/overview/`, `audit/`, danh sách | JSON kỹ thuật là nội dung chính, trang trống thiếu ngữ cảnh, tải lại từ trang sau có thể đọc cursor cũ | Tổng quan hiển thị trạng thái có chữ và chi tiết mở rộng. Mỗi danh sách có thông báo trống riêng. Về trang đầu đổi cursor trước khi đọc. Audit hiển thị mã để đối chiếu |
| `lib/api/client.ts` | Mọi 409 được gọi là thay đổi revision, hiển thị exception bất kỳ | Phân biệt xung đột policy/alias và endpoint bị từ chối. Thông báo phụ thuộc tình huống kết nối. Không hiển thị raw exception. Giữ mã lỗi và mã đối chiếu hợp lệ |

## Thuật ngữ

| Khái niệm | Hiển thị cho người vận hành | Tên kỹ thuật giữ nguyên |
|---|---|---|
| Giá trị bí mật xác thực gateway | API key, chỉ xem một lần | secret, api_key |
| Tạo key thay thế và thu hồi key cũ | Thay API key | rotate |
| Bỏ hiệu lực key | Thu hồi | revoke |
| Tên mô hình tại nguồn cung cấp | Tên mô hình tại provider | upstream_model |
| Phiên bản giá theo token | Bảng giá, đơn vị micro | model-pricing, *_micros |
| Tham chiếu tới bí mật do operator cung cấp | Đường dẫn tham chiếu | reference, secret:// |
| Cấu hình policy bất biến | Phiên bản, tạo và xuất bản là hai bước | PolicyVersion, publish |

## Kiểm chứng

[Lệnh và exit code](commands.json), [môi trường](environment.json), [file nguồn/test và SHA-256](source-files.json), [gói skill đã giải nén](skill-package.json).

- `npm run lint`, `npm run typecheck`, `npm run test`, `npm run build`, `npm run test:e2e` đều exit 0.
- Sau khi bổ sung hồi quy, chạy lại lint/typecheck/unit đều exit 0. Unit cuối có 19 test trong 3 file. Hai test mới kiểm tra FormData của lựa chọn server/ID thủ công và ngăn raw exception xuất hiện trong thông báo.
- 8 Chromium browser test đạt, không retry hoặc skip. `console.spec.ts` dùng gateway Go thật và PostgreSQL 18.6 mới, restricted roles, kiểm tra create/readback, int64, 409, endpoint denied, policy publication/reload/revoke, thu hồi key và tenant isolation. Thêm kiểm tra bản xem trước bị hủy khi sửa form và phiên bản đang xuất bản bị khóa nút xuất bản.
- `failures.spec.ts` là HTTP fixture có kiểm soát cho pagination, 401/403/404/503 và outcome_unknown. Thêm kiểm tra focus ô key, không điều hướng Audit tại màn kết nối và mở Audit bằng bàn phím vẫn giữ phiên, mutation chỉ gửi một lần.
- `runtime-failure.spec.ts` thực sự dừng rồi khởi động lại PostgreSQL của lượt test, kiểm tra outage/recovery.
- Kiểm tra chống tràn trang ở 390/768/1440px trong browser. Đã xem trực tiếp ảnh [390px](console-390.png) và [1440px](console-1440.png). Bảng rộng cuộn ngang bằng vùng có thể focus. Ảnh chỉ chụp khi dialog secret đã đóng.
- [Runtime](runtime.json) xác nhận gateway và PostgreSQL đã dừng, key không được ghi vào artifacts. Cluster đã dừng giữ tại web/.runtime để điều tra.
- Raw log `lint.log`, `typecheck.log`, `test.log`, `build.log`, `test-e2e.log`, `final-*.log` lưu tại thư mục run, bị gitignore. Lượt sandbox [092932Z](../20261222T092932Z/result.json) bị dừng do lệnh treo, được ghi riêng, không tính là pass.

Mapping phạm vi UI-02 đến UI-06. Hợp đồng đọc từ `api/openapi/admin-m2.yaml`, đối chiếu source Go tenant/identity/catalog/governance. Các yêu cầu backend liên quan là GW-M2-T01-R01/R02, GW-M2-T02-R01/R02, GW-M2-T03-R01/R02. Không thay Go, SQL, API contract hoặc TRACEABILITY_MATRIX. Không có file bị xóa. Danh sách file sửa/thêm đầy đủ ở source-files.json.

## Giới hạn

Đã kiểm chứng phạm vi giao diện native trên Chromium. Chưa chạy lại Docker image/Nginx, trình duyệt khác, full Go/race hoặc review độc lập. Bản build thành công còn cảnh báo JavaScript khoảng 691 KB sau minify, vượt ngưỡng cảnh báo 500 KB. Danh sách lựa chọn Catalog chỉ tải trang đầu tối đa 100 mục, có nhập ID cho các mục còn lại. Policy phân trang endpoint và bảng giá riêng, người vận hành có thể cần chuyển trang để tìm bảng giá cùng phiên bản. Không có đánh giá với người dùng thật.

Các trạng thái nghiệm thu backend và production vẫn theo matrix hiện hành. Inference production vẫn tắt. Không commit, push hoặc triển khai stack của người dùng trong lượt này.

ZIP đã giải nén vào `evidence/local/skills/product-ui-language/` và kiểm tra ba tệp trùng SHA-256 với skill đã cài tại `C:/Users/Admin/.codex/skills/product-ui-language/`. Thư mục giải nén nằm trong vùng local gitignored.
