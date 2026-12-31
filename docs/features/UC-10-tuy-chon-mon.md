# UC-10 Cấu hình tùy chọn món

- **Milestone:** M7 · **Context:** catalog · **Capability:** `fnb.options` · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-14, BR-16 · **Quyền:** `catalog.manage`

## Luồng chính
1. Tạo nhóm tùy chọn: tên (Size, Topping...), chọn một hay nhiều, bắt buộc hay không, số lựa chọn tối đa (nếu chọn nhiều).
2. Thêm lựa chọn: tên, giá cộng thêm (≥ 0), nguyên liệu kèm theo (tùy chọn, ví dụ "Trân châu" trừ 30 g trân châu).
3. Gắn nhóm tùy chọn vào sản phẩm, sắp thứ tự hiển thị.

## Ngoại lệ
- Nguyên liệu kèm theo không phải sản phẩm `QUANTITY` của cùng cửa hàng → lỗi.
- Xóa nhóm/lựa chọn đã được dùng trong đơn → chuyển ngưng dùng (đơn cũ có snapshot).

## Tiêu chí chấp nhận
- **Given** "Trà sữa" 25.000 có Size (bắt buộc, chọn một: M +0, L +6.000) và Topping (chọn nhiều, tối đa 3: Trân châu +5.000) **When** POS chọn L + Trân châu **Then** đơn giá dòng là 36.000 và snapshot ghi cả hai lựa chọn.
- **Given** Size bắt buộc **When** thêm món không chọn size **Then** server từ chối dòng đó.
- **Given** chọn 4 topping khi tối đa 3 **Then** server từ chối.
- **Given** "Trân châu" mang 30 g nguyên liệu trân châu **When** hoàn tất đơn có 2 ly kèm trân châu **Then** kho trân châu giảm 60 g.

## Quyết định M7 (plan Q5, Q6, Q13, Q14)
- Nhóm: tên 1–60 ký tự, duy nhất trong các nhóm đang dùng của cửa hàng (không phân biệt hoa thường); `maxSelect` chỉ cho `MULTI`. Lựa chọn: tên duy nhất trong nhóm, giá cộng 0–100.000.000, tối đa 10 nguyên liệu kèm, mỗi nguyên liệu là sản phẩm `QUANTITY` cùng cửa hàng.
- Sửa nhóm bằng một lệnh gồm cả danh sách lựa chọn: lựa chọn có id thì giữ, không id thì thêm, vắng thì xóa. Nhóm hoặc lựa chọn đã có trong đơn mở hay đơn bán thì chuyển ngưng dùng thay vì xóa.
- Trên dòng đơn: lựa chọn phải thuộc nhóm gắn với sản phẩm và đang dùng, không chọn trùng; `SINGLE` tối đa một; `required` ít nhất một; `MULTI` tối đa `maxSelect`. Sai → lỗi trường `lines[i].optionIds`.
- Đơn giá = giá bán + tổng giá cộng. Client gửi đơn giá nó hiển thị; lệch → `PRICE_CHANGED`. Snapshot `options` = `[{optionId, group, name, priceDelta}]` (BR-16).
- Nhóm tùy chọn mẫu của loại hình nạp khi tạo cửa hàng; cửa hàng có `fnb.options` tạo trước M7 được nạp bù một lần lúc khởi động. Xóa hết nhóm sau đó thì không nạp lại.
- Hóa đơn in các lựa chọn dưới tên món; giá cộng đã nằm trong đơn giá.
- Màn "Tùy chọn" mở từ link cạnh "Nhóm" ở tab Sản phẩm; form sản phẩm có mục "Tùy chọn món".

## API gợi ý
`GET/POST /api/v1/stores/{storeId}/option-groups` · `PUT .../option-groups/order` · `PUT/DELETE .../option-groups/{id}` · `GET/PUT .../products/{id}/option-groups`
