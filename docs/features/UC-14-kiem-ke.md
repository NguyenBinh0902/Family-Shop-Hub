# UC-14 Kiểm kê và điều chỉnh tồn

- **Milestone:** M3 · **Context:** inventory · **Capability:** `inv.quantity` · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-26, BR-34, BR-37 · **Quyền:** `stock.adjust`

## Luồng chính
1. Tạo phiếu kiểm kê, chọn sản phẩm cần đếm (một nhóm hoặc tất cả sản phẩm `QUANTITY`).
2. Hệ thống hiển thị tồn trên hệ thống tại thời điểm mở phiếu; người dùng nhập số đếm thực tế.
3. Nhập lý do (bắt buộc), xác nhận.
4. Mỗi dòng có chênh lệch: `StockMovement` `ADJUSTMENT` với `unit_cost` = giá vốn bình quân hiện tại (0 nếu sản phẩm chưa từng có giá vốn); cập nhật `on_hand`. Giá vốn bình quân không đổi. Ghi nhật ký. Kiểm kê là giao dịch kho: đặt `costing_locked_at` (BR-08) và `has_transactions` của cửa hàng và sản phẩm như nhập hàng. Phiếu có `id` do client sinh như UC-12.

## Ngoại lệ
- Có giao dịch kho xảy ra sau khi mở phiếu → chênh lệch tính theo tồn **lúc xác nhận**, và hiển thị cho người dùng thấy tồn đã thay đổi trước khi xác nhận. Cách làm: phiếu nháp chỉ ở client; khi xác nhận, mỗi dòng gửi kèm tồn hệ thống người dùng đã thấy; khác tồn hiện tại → lỗi 409 `STOCK_CHANGED` kèm tồn mới, người dùng xem lại rồi xác nhận lần nữa.
- Số đếm âm → lỗi.
- Gửi lại cùng `id` (mất phản hồi, bấm hai lần) → trả phiếu đã ghi, không điều chỉnh lần hai (Q7).

## Chi tiết đã chốt (M3 bước 6)
- Nhật ký: một mục `stock_count.confirmed` cho cả phiếu, có lý do và các dòng lệch (tồn hệ thống, số đếm, chênh lệch). Phiếu không lệch dòng nào vẫn được lưu và vẫn ghi nhật ký.
- Mọi sản phẩm trên phiếu được đánh dấu đã có giao dịch, kể cả dòng không lệch: dòng phiếu trỏ tới sản phẩm nên sản phẩm không xóa được nữa (BR-06).
- Sản phẩm ngừng bán vẫn kiểm kê được (hàng có thể còn trên kệ). Sản phẩm không theo dõi số lượng hoặc của cửa hàng khác → lỗi trường `lines[i].productId`.
- Lỗi 409 `STOCK_CHANGED` có lỗi theo trường `lines[i].expectedSystemQty` cho từng dòng lệch, message ghi tồn hiện tại.
- Lịch sử kiểm kê: mới nhất trước, `limit` + `cursor`; chỉ người có `stock.adjust` xem được.

## Tiêu chí chấp nhận
- **Given** sữa trên hệ thống 2.300 ml **When** đếm được 2.000 ml **Then** movement `ADJUSTMENT` −300 ml, tồn 2.000 ml, nhật ký có lý do.
- **Given** sản phẩm số đếm bằng tồn **Then** không tạo movement.
- **Given** Nhân viên **When** gọi API kiểm kê **Then** 403.

## Ngoài phạm vi
Kiểm kê hàng serial.

## API gợi ý
`POST /api/v1/stores/{storeId}/stock-counts` · `GET .../stock-counts` · `GET .../stock-counts/{countId}` · `GET /api/v1/stores/{storeId}/stock` (danh sách tồn). Sơ đồ: `docs/flows/uc-14-kiem-ke.flow.json`.
