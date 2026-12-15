# UC-12 Nhập hàng theo số lượng

- **Milestone:** M3 · **Context:** inventory (+ cashbook) · **Capability:** `inv.quantity` · **Tác nhân:** Nhân viên, Quản lý, Chủ hộ
- **Quy tắc:** BR-08, BR-09, BR-28, BR-32, BR-33, BR-34, BR-37 · **Quyền:** `stock.receive`

## Luồng chính
1. Chọn nhà cung cấp (tìm trong hộ, hoặc tạo nhanh) hoặc bỏ trống.
2. Thêm dòng: sản phẩm `QUANTITY`, số lượng, **thành tiền của dòng** (người dùng thường mua "1 hộp 1.000 ml giá 36.000"). Hệ thống hiện đơn giá suy ra (thành tiền ÷ số lượng, làm tròn tới đồng) và tổng phiếu. Mỗi sản phẩm một dòng.
3. Chọn hình thức trả tiền nhà cung cấp (tiền mặt, chuyển khoản, ví). Với chuyển khoản/ví có thể chọn tài khoản/ví đang dùng của chủ thể của cửa hàng (không bắt buộc).
4. Xác nhận. Phiếu có `id` UUID v7 do client sinh; gửi lại cùng `id` trả phiếu đã có, không nhập kho hai lần. Trong một transaction:
   - tạo PurchaseReceipt và dòng;
   - mỗi dòng: tạo `StockMovement` `RECEIPT`, cập nhật `on_hand` và `avg_cost` theo công thức ở `domain/inventory.md`;
   - tạo CashEntry `EXPENSE` loại `PURCHASE_PAYMENT` bằng tổng phiếu (BR-32);
   - đặt `costing_locked_at` cho cửa hàng nếu chưa có (BR-08), đánh dấu `has_transactions`.

## Ngoại lệ
- Sản phẩm không phải `QUANTITY`, hoặc thuộc cửa hàng khác → lỗi.
- Số lượng ≤ 0 hoặc thành tiền < 0 → lỗi trường. Hai dòng cùng sản phẩm → lỗi trường.
- Cửa hàng không `ACTIVE` → từ chối.
- Phiếu đã ghi không sửa, không hủy; sai thì điều chỉnh bằng kiểm kê (UC-14).
- `id` không phải UUID v7 → lỗi trường `id`. `id` đã dùng cho phiếu của cửa hàng khác → 409 `DOCUMENT_ID_TAKEN`.
- Phiếu tổng 0 đ (hàng tặng) vẫn nhập kho nhưng không tạo CashEntry, vì không có tiền ra.

## Tiêu chí chấp nhận
- **Given** sữa tồn 10.000 ml giá vốn 30 đ/ml **When** nhập 5.000 ml giá 36 đ/ml **Then** tồn 15.000 ml, giá vốn 32 đ/ml.
- **Given** tồn hiện tại −200 ml (đã bán âm) **When** nhập 1.000 ml giá 35 đ/ml **Then** tồn 800 ml, giá vốn 35 đ/ml (BR-28).
- **Given** tồn 3 giá 10.000 **When** nhập 4 giá 11.000 **Then** giá vốn 10.571 (BR-33).
- **Given** phiếu tổng 1.250.000 đ trả tiền mặt **Then** có CashEntry `PURCHASE_PAYMENT` 1.250.000 đ, và báo cáo chi phí vận hành không tăng.
- **Given** phiếu nhập đầu tiên của cửa hàng **Then** `costing_locked_at` được đặt.
- Nhân viên nhập được và thấy giá nhập trên phiếu mình nhập, nhưng màn hình tồn kho không hiện giá vốn bình quân. Lịch sử nhập hàng của Nhân viên chỉ gồm phiếu mình tạo; Quản lý, Chủ hộ thấy mọi phiếu.
- **Given** gửi cùng một phiếu hai lần (cùng `id`) **Then** chỉ có một phiếu, tồn và phiếu chi chỉ tăng một lần.

## API gợi ý
`POST /api/v1/stores/{storeId}/purchase-receipts` (201 phiếu mới, 200 khi gửi lại cùng `id`) · `GET .../purchase-receipts` · `GET .../purchase-receipts/{id}` · `GET/POST /api/v1/stores/{storeId}/suppliers` (nhà cung cấp của cả hộ, quyền `stock.receive`) · `GET .../payment-accounts` (tài khoản/ví đang dùng, chỉ hiện 4 số cuối)
