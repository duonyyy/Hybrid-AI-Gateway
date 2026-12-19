# M1 — Handoff hiện tại

Implementation: IMPLEMENTED_UNVERIFIED. Closure: BLOCKED.

Code và scoped tests đã hoàn tất. Xem [M1_REPORT.md](M1_REPORT.md) và evidence/m1/current/commands.json để xem sửa đổi, source/test mapping, raw evidence và các gate chưa qua.

Binary Windows hiện tại: bin/gateway-windows-amd64.exe, start.cmd chọn fixture mode khi chưa đặt GATEWAY_MODE. Fixture dùng dữ liệu synthetic và upstream loopback; không có public production dispatch.

Cần hoàn tất race (GCC/CGO), PostgreSQL/Valkey integration, prerequisite M0 và review độc lập trước khi đóng milestone.
