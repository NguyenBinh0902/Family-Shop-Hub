# UC-24 Thu nợ

- **Milestone:** M5 · **Context:** customer (+ cashbook) · **Capability:** `core.customer` · **Tác nhân:** Nhân viên, Quản lý, Chủ hộ
- **Quy tắc:** BR-22, BR-31 · **Quyền:** `debt.collect`

## Luồng chính
1. Tìm khách, hệ thống hiển thị nợ còn lại tại cửa hàng hiện tại và các khoản nợ (cũ nhất trước).
2. Nhập số tiền thu, hình thức (tiền mặt, chuyển khoản, ví).
3. Trong một transaction: tạo DebtCollection, phân bổ vào Receivable cũ nhất trước (khoản trả đủ → `PAID`), tạo CashEntry `INCOME` loại `DEBT_COLLECTION`.
4. In hoặc chia sẻ biên nhận thu nợ (tùy chọn).

## Ngoại lệ
- Số tiền > tổng nợ còn lại tại cửa hàng → lỗi `BR-22`.
- Số tiền ≤ 0 → lỗi.
- Thu nợ của cửa hàng khác → không thể (thao tác luôn trong phạm vi cửa hàng hiện tại).

## Tiêu chí chấp nhận
- **Given** nợ đơn A 100.000 (01/11) và đơn B 80.000 (05/11) **When** thu 150.000 **Then** A `PAID`, B còn 30.000, có CashEntry `DEBT_COLLECTION` 150.000, doanh thu không đổi (BR-31).
- **Given** nợ còn 30.000 **When** thu 50.000 **Then** lỗi `BR-22`.
- **Given** đơn A đã được thu một phần **When** hủy đơn A **Then** bị từ chối (xem UC-20).

## Quyết định M5 (plan Q3, Q10)
- Thu theo cửa hàng hiện tại: vượt tổng nợ còn lại của khách tại cửa hàng → `BR-22` kèm số nợ còn lại; khách không nợ gì ở đây cũng là `BR-22`.
- Khóa các khoản nợ `OPEN` của khách (`FOR UPDATE`), phân bổ cũ nhất trước theo thời điểm tạo rồi id; khoản về 0 → `PAID`.
- Biên nhận có mã UUID v7 do client sinh, gửi lại cùng mã trả 200 với biên nhận cũ (như BR-17); cùng mã khác nội dung → `DOCUMENT_ID_TAKEN`.
- Hình thức `CASH`, `BANK_TRANSFER`, `EWALLET`; luật chọn tài khoản/ví như khi bán (UC-16). Cửa hàng tạm ngưng hoặc đã đóng → `BR-05`.
- Biên nhận in 58/80 mm hoặc chia sẻ ảnh, cùng khuôn với hóa đơn (UC-21).
- Màn chi tiết khách đã có các khoản nợ mở, nên không làm riêng `GET .../receivables`; thêm `GET .../debt-collections/{id}` để in lại biên nhận.

## API gợi ý
`GET /api/v1/stores/{storeId}/customers/{id}/receivables` · `POST /api/v1/stores/{storeId}/debt-collections`
