# UC-09 Tạo, sửa, ngừng bán sản phẩm

- **Milestone:** M3 (thuộc tính serial, bảo hành bổ sung ở M6) · **Context:** catalog · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-06, BR-07, BR-26 · **Quyền:** `catalog.manage`

## Luồng chính
1. Nhập: tên, nhóm, đơn vị tính, giá bán, bán trực tiếp hay là nguyên liệu, kiểu theo dõi tồn, mã SKU (tùy chọn), ngưỡng tồn thấp (nếu theo số lượng), số tháng bảo hành (nếu serial và có `serial.warranty`).
2. Form hiển thị thêm các trường động của loại hình (`GET .../product-attributes`).
3. Kiểu theo dõi tồn chỉ gồm lựa chọn mà cửa hàng có capability: `NONE` luôn có; `QUANTITY` cần `inv.quantity`; `SERIAL` cần `inv.serial`.
4. Lưu. Sửa sau được, trừ kiểu theo dõi tồn; đơn vị tính khóa khi sản phẩm đã có giao dịch.
5. **Ngừng bán:** sản phẩm chuyển `DISCONTINUED`, ẩn khỏi POS, vẫn hiện trong lịch sử và báo cáo. Bán lại được bằng thao tác "Bán lại".
6. **Xóa:** chỉ khi sản phẩm chưa có giao dịch nào.
7. Tạo nhanh nhóm sản phẩm ngay trong form. Nhóm sửa tên, xóa, đổi thứ tự được; tên nhóm duy nhất trong cửa hàng (không phân biệt hoa thường); xóa nhóm thì sản phẩm của nhóm về "Chưa phân nhóm".

## Ngoại lệ
- Tên trùng với sản phẩm đang bán trong cửa hàng (không phân biệt hoa thường, có phân biệt dấu) → lỗi trường `name`; "Bán lại" khi đã có sản phẩm đang bán cùng tên cũng vậy. SKU trùng với sản phẩm bất kỳ của cửa hàng (kể cả ngừng bán) → lỗi trường `sku`.
- Đổi đơn vị tính của sản phẩm đã có giao dịch → lỗi trường `unit`.
- Thuộc tính động không có trong định nghĩa của loại hình → lỗi theo trường; trường đã `deprecated` không còn bắt buộc.
- Trường động bắt buộc thiếu hoặc sai kiểu → lỗi theo trường.
- Đổi `stock_tracking` → lỗi `BR-07`.
- Xóa sản phẩm đã có giao dịch → lỗi `BR-06`, gợi ý ngừng bán.

## Tiêu chí chấp nhận
- **Given** cửa hàng `fnb.bakery` (không có `inv.serial`) **When** tạo sản phẩm `SERIAL` **Then** lỗi `BR-07`.
- **Given** sản phẩm đã có trong một đơn **When** xóa **Then** lỗi `BR-06`; **When** ngừng bán **Then** không còn ở danh sách POS nhưng đơn cũ vẫn hiển thị tên.
- **Given** đổi giá bán từ 25.000 lên 28.000 **Then** đơn tạo sau dùng 28.000, đơn cũ giữ 25.000, nhật ký có giá trị trước và sau.
- **Given** Nhân viên **When** gọi API tạo sản phẩm **Then** 403; **When** xem danh sách sản phẩm **Then** được, nhưng không có giá vốn.
- Tìm sản phẩm theo tên không phân biệt dấu và hoa thường ("tra sua" khớp "Trà sữa").

## Quyết định M6 (plan Q14)
- `warrantyMonths` 0–120, chỉ với sản phẩm `SERIAL` ở cửa hàng có `serial.warranty`; khác đi → lỗi trường. Sửa được bất kỳ lúc nào; máy đã bán giữ hạn cũ (BR-12). Nhật ký ghi trước và sau.

## API gợi ý
`GET/POST /api/v1/stores/{storeId}/products` · `GET/PUT/DELETE .../products/{id}` (sửa bằng `PUT` gửi lại cả form, như chủ thể kinh doanh ở M2) · `POST .../products/{id}/discontinue` · `.../reactivate` · `GET/POST .../categories` · `PATCH/DELETE .../categories/{id}` · `PUT .../categories/order` · `GET .../product-attributes`
