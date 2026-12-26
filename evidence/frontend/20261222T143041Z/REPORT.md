# Ba ưu tiên giao diện M2

Phạm vi được người dùng giao ngày 22/12/2026 gồm tổ chức lại Policy, hiển thị quan hệ bằng tên và làm form API key dễ dùng hơn. Áp dụng product-ui-language. Thay đổi nằm trên worktree đã có các chỉnh sửa từ lượt trước, được giữ nguyên. Không commit, push hoặc triển khai stack của người dùng.

**Đã triển khai**

| Yêu cầu | Source chính | Kết quả |
|---|---|---|
| Policy theo từng bước | web/src/features/policies/Policies.tsx | Màn mở/tạo tách khỏi editor. Bốn bước Chọn endpoint → Soạn cấu hình → Xem trước → Xuất bản. Quay lại giữ form và endpoint trong memory. Đổi nội dung hủy preview cũ. Tiêu đề bước nhận focus, bước đang chọn có aria-current. Mở phiên bản theo ID vẫn dùng được |
| Quan hệ có tên và ID đối chiếu | web/src/features/catalog/{Relations,ResourceField,Catalog}.tsx và Policy | Dropdown phiên bản kèm tên mô hình. Endpoint đã chọn hiển thị tên mô hình, phiên bản, khu vực và provider từ TargetHistory. Chi tiết endpoint có các bảng giá cùng version_id trong trang đang tải, có chuyển trang. ID ở dòng phụ có nút sao chép và trạng thái thất bại. JSON đặt trong chi tiết kỹ thuật |
| Cấp key bằng lựa chọn | web/src/features/api-keys/{Keys.tsx,key-form.ts} | Checkbox cho 10 scope đúng constants backend, có mô tả. Giữ mặc định inference:invoke. Không suy đoán quyền của key hiện tại. Chọn ngày, giờ và độ lệch UTC, gửi expires_at RFC3339 UTC. Chặn thiếu scope, thiếu ngày/giờ, ngày sai hoặc thời điểm đã qua trước khi gửi |

Endpoint và bảng giá có quan hệ qua phiên bản mô hình. Một endpoint có thể được ghép với nhiều bản giá khi soạn policy, giao diện không khẳng định có một bảng giá mặc định. Không tải tất cả lịch sử của mọi endpoint để gán tên. Chỉ đọc TargetHistory cho endpoint được chọn hoặc đang xem chi tiết.

**Lựa chọn triển khai**

- Form Policy được giữ mounted khi chuyển bước, phần không hiện được ẩn bằng hidden. Bản soạn chỉ giữ trong phiên editor đang mở. Reload/ngắt kết nối không phục hồi bản soạn.
- Múi giờ dùng độ lệch UTC cố định do người dùng chọn, mặc định theo trình duyệt. Không tự áp dụng quy tắc đổi giờ mùa hè của múi giờ theo tên. Nhãn nêu rõ độ lệch UTC.
- Các API danh mục chỉ trả một trang. Khi chưa có tên trong dữ liệu đã tải, hiển thị giới hạn và giữ ID, không tự tạo tên. Nhập ID thủ công vẫn được giữ.
- Secret không đi qua cache hoặc lưu trữ trình duyệt. Sao chép ID chỉ xử lý ID tài nguyên. Backend tiếp tục kiểm tra scope, tenant/project và revision theo hợp đồng đang có.

**Kiểm chứng**

[Lệnh và exit status](commands.json), [môi trường](environment.json), [file sửa/thêm và SHA-256](changes.json), [runtime shutdown](runtime.json).

| Kiểm tra | Kết quả |
|---|---|
| npm run lint | PASS, exit 0 |
| npm run typecheck | PASS, exit 0 |
| npm run test | PASS, exit 0, 21 test trong 4 file |
| npm run build | PASS, exit 0 |
| npm run test:e2e | PASS, exit 0, 8 Chromium test |
| npm run test:e2e sau bổ sung kiểm tra Policy responsive | PASS, exit 0, 8 Chromium test |

Unit mới kiểm tra chuyển ngày khi quy đổi UTC, offset âm và offset 45 phút, bỏ trống expiry, ngày thiếu/sai, offset sai và thời điểm đã qua. Các unit có trước về exact int64, mutation không replay, cache/secret isolation vẫn đạt.

Browser console.spec.ts dùng gateway Go thật và PostgreSQL 18.6 riêng với restricted roles. Cấp key từ checkbox inference:invoke và catalog:read, kiểm tra payload expires_at cho 03:30 ngày 02/01/2030 ở UTC+07 thành 20:30 UTC ngày 01/01/2030. Kiểm tra rotate/revoke, authoritative 409, endpoint deny, exact money, tạo policy, quay lại qua các bước vẫn giữ alias và candidate, hủy preview sau khi sửa, tạo phiên bản, xuất bản, reload/readback, gỡ publication và tenant isolation.

Endpoint history kiểm tra tên mô hình, phiên bản, khu vực, liên kết tới phiên bản và bảng giá khớp dữ liệu thật. Các bước dùng credential không bật trace/video/screenshot. Ảnh chỉ chụp sau khi dialog secret đã đóng.

failures.spec.ts dùng HTTP fixtures có kiểm soát cho pagination, 401/403/404/503 và unknown outcome. runtime-failure.spec.ts thực sự dừng/khởi động PostgreSQL của lượt test để kiểm tra outage/recovery. Không coi HTTP fixtures là bằng chứng hạ tầng.

Đã kiểm tra không tràn trang ở 390/768/1440px cho bước xem trước Policy và trang API key. Đã xem trực tiếp ảnh [Policy 390px](policy-preview-390.png), [Policy desktop](policy-preview.png) và [API key 390px](console-390.png). Ảnh [Policy 1440px](policy-preview-1440.png) thuộc lượt responsive cuối. Raw logs lint/typecheck/test/build/test-e2e/test-e2e-layout được giữ cùng thư mục run và gitignored. Hai lượt browser đều kết thúc thành công, runtime.json ghi lượt cuối.

**Phạm vi và giới hạn**

Mapping UI-03/UI-04/UI-05/UI-06 và GW-M2-T01-R01/R02, GW-M2-T02-R01/R02, GW-M2-T03-R01/R02. Đã đối chiếu api/openapi/admin-m2.yaml, IssueRequest, TargetHistory và tenant.Scope* trong source Go. Không sửa API contract, Go, SQL hoặc TRACEABILITY_MATRIX. Có 3 file source/test mới và 7 file source/test/README được sửa trong lượt này, không xóa file. Các sửa đổi từ lượt giao diện trước không được tính là mới trong inventory.

Chưa chạy lại Docker/Nginx hoặc trình duyệt khác Chromium, chưa có review độc lập hoặc đánh giá với người dùng thật. Chưa chạy full Go/race vì không thay backend. Build còn cảnh báo bundle JavaScript 701.53 KB minified, 135.59 KB gzip. Public production inference vẫn tắt và trạng thái nghiệm thu backend theo matrix hiện hành.
