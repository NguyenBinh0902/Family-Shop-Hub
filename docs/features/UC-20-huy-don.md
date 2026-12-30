# UC-20 Hủy đơn đã hoàn tất

- **Milestone:** M4 · **Context:** sales (+ inventory, customer) · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-15, BR-26, BR-29, BR-37 · **Quyền:** `sale.cancel`

## Luồng chính
1. Mở đơn `COMPLETED`, chọn "Hủy đơn", nhập lý do (bắt buộc).
2. Trong một transaction:
   - tạo Reversal với đủ mọi dòng (số lượng, thành tiền, giá vốn snapshot), `created_at` = bây giờ (BR-29);
   - hoàn kho: dòng `QUANTITY` và nguyên liệu → `StockMovement` `SALE_REVERSAL` với `unit_cost` = giá vốn snapshot; serial → `IN_STOCK`;
   - (M5) Receivable của đơn → `VOIDED`;
   - (M6) phiếu cọc đã áp → `ACTIVE`, serial → `RESERVED`;
   - đơn → `CANCELLED`, gắn `reversal_id`; nội dung đơn không đổi.
3. Ghi nhật ký.

## Ngoại lệ
- Đơn không `COMPLETED` → lỗi.
- Đơn bán nợ đã thu một phần → từ chối (ngoài phạm vi MVP).
- Đơn đã có `einvoice_ref` (sau MVP) → phải xử lý hóa đơn điện tử trước.

## Chi tiết đã chốt (M4)
- Lý do 1–500 ký tự. Đơn bị khóa (`FOR UPDATE`) trong lúc hủy: hai lần hủy cùng lúc thì lần sau nhận 409 `ORDER_NOT_COMPLETED`, như hủy lần hai.
- Cửa hàng tạm ngưng hoặc đã đóng → từ chối (BR-05). Hủy được đơn của bất kỳ ngày nào; phiếu đảo ghi vào ngày hủy (BR-29).
- **Đơn ghi nợ (M5 plan Q9):** khoản nợ chưa thu đồng nào → Receivable `VOIDED` trong cùng transaction hủy; đã thu một phần → 409 `DEBT_COLLECTED`, không đổi gì.
- **Đơn serial, đơn từ cọc (M6 plan Q10, Q11):** máy về `IN_STOCK` kèm movement `SALE_REVERSAL` +1 theo giá vốn snapshot, bỏ ngày bán và hạn bảo hành; đơn có khoản `DEPOSIT` thì phiếu cọc về `ACTIVE` và máy về `RESERVED`, không có phiếu thu chi mới.
- **Đơn có công thức, tùy chọn mang nguyên liệu (M7 plan Q9):** mỗi movement `RECIPE_CONSUMPTION` của đơn được đảo thành `SALE_REVERSAL` cùng số lượng và giá vốn.
- Nhật ký `sales_order.cancelled` kèm lý do (BR-26).
- DB chỉ cho role ứng dụng đổi ba cột `status`, `cancelled_at`, `reversal_id` của đơn, và trigger chỉ cho chuyển `COMPLETED → CANCELLED`; dòng đơn, thanh toán, phiếu đảo không UPDATE/DELETE được (BR-15).

## Tiêu chí chấp nhận
- **Given** đơn 30.000 hoàn tất ngày 01/12, 2 bánh mì **When** hủy ngày 02/12 **Then** đơn `CANCELLED`, tồn tăng lại 2, báo cáo ngày 01/12 vẫn 30.000, ngày 02/12 ghi −30.000.
- **Given** đơn đã hủy **When** hủy lần nữa **Then** lỗi.
- **Given** Nhân viên **When** gọi API hủy **Then** 403.
- **Given** gọi hủy **Then** không có câu lệnh UPDATE nào thay đổi `total`, dòng đơn hay thanh toán (kiểm bằng test so sánh trước và sau).

## API gợi ý
`POST /api/v1/stores/{storeId}/orders/{id}/cancel` (body: `reason`) · `GET .../orders?status=` (danh sách đơn theo ngày)
