# Project, Mô hình, Policy và Tổng quan

Người dùng giao sửa trực tiếp theo thứ tự Project → Mô hình → Policy → Tổng quan, kiểm thử đầy đủ trong phạm vi này và ghi rõ phần cần thêm API. Áp dụng product-ui-language, giữ dữ liệu thật từ API và các thay đổi có sẵn trong worktree. Không commit, push hoặc triển khai stack đang dùng.

**Kết quả triển khai**

| Phạm vi | File chính | Hành vi |
|---|---|---|
| Project | features/projects/ProjectDetails.tsx, Projects.tsx | Bấm tên mở chi tiết, lọc API key và mô hình theo project trong dữ liệu được phép đọc. Mô hình có phân trang. Mở quản lý key điền sẵn phạm vi project. Không biến project không nằm trong 100 mục đã tải thành kết luận không tồn tại |
| Mô hình | features/catalog/ModelWorkspace.tsx, Catalog.tsx, Relations.tsx | Mở theo tên mô hình, chọn phiên bản, xem endpoint và bảng giá cùng ngữ cảnh. Model/version/cursor nằm trong URL để mở lại. Lọc endpoint/giá theo cả model_id và version_id trên từng trang. Liên kết trở về project lấy từ dữ liệu model |
| Policy | features/policies/PolicySummary.tsx, Policies.tsx, catalog/Capabilities.tsx | Cùng bản tóm tắt cho nội dung đang soạn và phiên bản đã lưu. Hiển thị alias, khu vực, chiến lược, khả năng bắt buộc, token, fallback ID, hạn mức mỗi yêu cầu/mỗi kỳ và thời gian kỳ. Chuyển micro-unit sang số tiền bằng BigInt, giữ giá trị chính xác |
| Tổng quan | features/overview/SetupStatus.tsx, Overview.tsx | Đọc trang đầu của Project/Provider/Model/Endpoint/Pricing. Báo số mục đã tải và active trong đúng trang đó. Phân biệt đang tải, lỗi/thiếu quyền và danh sách rỗng. Gợi ý bước kiểm tra tiếp theo theo dữ liệu đã đọc |
| Điều hướng key | features/api-keys/Keys.tsx | Liên kết tới project từ metadata key. URL project_id lọc danh sách đã tải và điền sẵn project khi cấp key |

Các đường dẫn features/ trong bảng thuộc web/src/. PageControls dùng chung cho phân trang, không suy next cursor từ số dòng đã lọc. Source/test mapping đầy đủ ở [inventory](changes.json). Có 6 file mới, 11 file sửa trong lượt này và không xóa file. Các sửa đổi của lượt trước được giữ nguyên, baseline hash có trong inventory.

**Phần cần thêm API**

| Nhu cầu | API còn thiếu hoặc cần mở rộng | Cách xử lý hiện tại |
|---|---|---|
| Chi tiết project bất kỳ theo ID | GET /admin/v1/projects/{id}. Path hiện có mới hỗ trợ PATCH | Tra trong danh sách hiện tại. Nếu không đọc được project thì thông báo giới hạn, không tạo tài nguyên giả |
| Project/API key vượt 100 mục | Cursor cho GET projects/API key và bộ lọc project_id cho key | Ghi rõ tối đa 100 và kết quả liên quan có thể chưa đầy đủ |
| Policy liên quan project và tổng trạng thái xuất bản | GET danh sách policy có project_id/cursor, danh sách phiên bản theo policy | Hiển thị giới hạn tại Project/Tổng quan và cho mở policy theo ID có sẵn. Không đếm alias thành tổng policy |
| Tra riêng model/version và lọc danh mục hiệu quả | GET model/version theo ID, lọc endpoint/pricing theo model_id/version_id ở backend | Giữ ID/cursor trên URL, dùng GET versions theo model_id đang có, lọc các trang endpoint/pricing đã tải |
| Yêu cầu, lỗi, độ trễ, chi phí thực tế | Backend thu thập/tổng hợp và hợp đồng báo cáo có phạm vi quyền, khoảng thời gian và đơn vị rõ ràng | Thông báo chưa có báo cáo vận hành cho console. Không dựng biểu đồ hoặc số liệu mẫu |

Các API ở bảng là khoảng trống hoặc đề xuất cho công việc sau. Lượt này không thêm route/backend/schema. Hợp đồng hiện hành được đối chiếu trong api/openapi/admin-m2.yaml và source catalog List/identity/governance. Trạng thái M3–M5 trong matrix vẫn NOT_STARTED. [Scope](scope.json) ghi hash hợp đồng và xác nhận không có diff backend/matrix.

**Kiểm chứng thực thi**

[Commands và exit status](commands.json), [environment](environment.json), [source/test hashes](changes.json), [runtime cuối](runtime.json).

| Lệnh | Kết quả |
|---|---|
| npm run lint | PASS, exit 0 |
| npm run typecheck | PASS, exit 0 |
| npm run test | PASS, exit 0, 23 test / 5 file |
| npm run build | PASS, exit 0 |
| npm run test:e2e | PASS, exit 0, 10 Chromium test |
| go test -count=1 ./tests/contract/admin | PASS, exit 0 |
| Lint/typecheck/E2E sau bổ sung layout toàn bộ màn mới | PASS, exit 0, 10 Chromium test |

- Unit mới kiểm tra chuyển micro-unit chính xác, token/capability/fallback/hạn mức từ spec và thay spec không giữ dữ liệu cũ. Các kiểm tra cũ về int64, key lifecycle, không replay mutation, phiên/cache/secret và thời gian vẫn đạt.
- console.spec.ts chạy gateway Go thật và PostgreSQL 18.6 mới với restricted roles. Model/policy được tạo thuộc project thật của lượt test. Luồng Project → key scope điền sẵn → model → version → endpoint/pricing → reload/readback → project → policy đi qua ứng dụng thật.
- Policy soạn fallback và hạn mức 9007199254740993 micro, kiểm tra tiền 9007199254.740993 USD và đọc lại sau tạo phiên bản. Giữ các assertion 409 authoritative readback, endpoint denied, alias/audit, publication/revoke, tenant isolation và inference vẫn đóng.
- failures.spec.ts là HTTP fixtures có kiểm soát, bổ sung 403/503 tại Tổng quan không trở thành danh sách rỗng và trang mô hình không khớp project vẫn đi tiếp theo cursor. Đây là bằng chứng giao diện cho lỗi HTTP, không dùng làm bằng chứng PostgreSQL.
- runtime-failure.spec.ts thực sự dừng rồi khởi động PostgreSQL của lượt test để kiểm tra outage/recovery.
- Kiểm tra không tràn trang ở 390/768/1440px cho Project, Mô hình, Policy và Tổng quan, giữ kiểm tra API key cũ. Đã xem ảnh Project, Mô hình, Tổng quan và Policy, gồm các ảnh 390px. Bảng rộng vẫn cuộn ngang trong vùng có thể focus.
- Không chụp dialog secret, không bật trace/video. Runtime cuối xác nhận gateway và PostgreSQL đã dừng, credentials không lưu vào artifacts. Cluster đã dừng được giữ trong web/.runtime để điều tra. Lượt E2E đầu và lượt layout bổ sung đều thành công, runtime.json ghi lượt cuối.

Ảnh [Project 390px](project-details-390.png), [Mô hình 390px](model-workspace-390.png), [Policy 390px](policy-preview-390.png), [Tổng quan 390px](overview-setup-390.png). Các bản 768/1440px ở cùng thư mục. Raw logs lint/typecheck/test/build/test-e2e/backend-contract/final-* được giữ cục bộ và gitignored.

**Giới hạn còn lại**

Nguồn dữ liệu hiển thị trong ứng dụng đều từ API hiện hành, không fallback sang demo. Số liệu Tổng quan chỉ thuộc trang đầu và phạm vi key đang dùng. Dữ liệu liên quan Project/Mô hình có thể cần chuyển trang. Policy summary mô tả cấu hình, không chứng minh backend đã thực thi ngân sách/fallback hoặc phát sinh usage.

Đã kiểm chứng frontend/native trong phạm vi UI-03/UI-04/UI-05/UI-06, liên quan GW-M2-T01-R01/R02, GW-M2-T02-R01/R02, GW-M2-T03-R01/R02. Không đổi trạng thái nghiệm thu backend hay production. Chưa chạy lại Docker/Nginx, trình duyệt khác Chromium hoặc đánh giá với người dùng thật. Không chạy full Go/race/vet vì không sửa Go. Chưa có review độc lập. Build còn cảnh báo JavaScript 715.86 KB minified, 138.58 KB gzip.
