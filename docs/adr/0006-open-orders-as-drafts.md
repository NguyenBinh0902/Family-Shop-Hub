# ADR-0006: Đơn mở theo bàn là bản nháp ở bảng riêng

- **Trạng thái:** Đã chấp nhận
- **Ngày:** 2026-12-28

## Bối cảnh

UC-17 cần đơn mở (`OPEN`) ở quán có `fnb.table`: thêm, sửa, bớt món tự do, chuyển, gộp, tách bàn, rồi mới thanh toán (BR-35). Đơn đã hoàn tất thì bất biến (BR-15). M4 dựng `sales_orders` và các bảng dòng, thanh toán theo hướng chỉ thêm: role ứng dụng không UPDATE/DELETE được dòng đơn, trigger chỉ cho `COMPLETED → CANCELLED`. `sales_orders` có sẵn cột `status OPEN`, `version`, `table_id` dự trù cho M7, và số đơn `yyMMdd-NNN` gắn với ngày hoàn tất.

Có hai cách:

1. Đơn mở nằm luôn trong `sales_orders` với `status = OPEN`, dòng sửa được khi đơn còn mở.
2. Đơn mở là bản nháp ở bảng riêng (`open_orders`, `open_order_lines`), lúc thanh toán mới thành đơn bán.

## Quyết định

Dùng **bảng riêng** (chủ repo chốt 28/12/2026, M7 plan Q1).

- `open_orders` giữ bàn, khách, ghi chú, `version` (khóa lạc quan). `open_order_lines` giữ món, số lượng, tùy chọn và đơn giá lúc lưu. Role ứng dụng được UPDATE/DELETE các bảng này.
- Thanh toán (`POST .../open-orders/{id}/complete`) dựng `OrderDraft` từ đơn mở và chạy đúng luồng tạo đơn của UC-16 với **cùng id**, rồi xóa đơn mở, trong một transaction. Trừ kho, nguyên liệu, giá vốn, số đơn, công nợ, cọc đều đi qua một đường duy nhất.
- Gửi lại lệnh thanh toán khi đơn mở đã thành đơn bán thì trả đơn bán đó (BR-17).
- Các cột `OPEN`, `version`, `table_id` dự trù trong `sales_orders` không dùng tới; một đơn bán luôn được tạo thẳng `COMPLETED`.

## Hệ quả

- `sales_orders` và các bảng của nó giữ nguyên quyền và trigger của M4: không mở lỗ nào cho BR-15.
- Số đơn cấp lúc hoàn tất, nên không nhảy số dù đơn mở bị xóa.
- Báo cáo doanh thu không cần lọc bỏ đơn `OPEN`; đơn mở không bao giờ là doanh thu (BR-35).
- Có hai cấu trúc dòng (đơn mở, đơn bán). Chấp nhận được: dòng đơn mở chỉ là bản nháp, chuyển sang dòng đơn bán qua `OrderDraft`.
- Đơn mở đã xóa không còn dấu vết trong bảng; nhật ký `open_order.deleted` giữ các dòng của nó (BR-26).

## Phương án đã loại

- **Chung `sales_orders`:** phải nới GRANT và trigger của các bảng bất biến cho trạng thái `OPEN`, mọi truy vấn doanh thu phải nhớ bỏ đơn `OPEN`, và số đơn phải cấp lúc mở hoặc đổi lúc hoàn tất.
