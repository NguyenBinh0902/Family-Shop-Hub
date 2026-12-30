# UC-11 Khai báo công thức nguyên liệu

- **Milestone:** M7 · **Context:** catalog · **Capability:** `fnb.recipe` · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-10, BR-14, BR-34 · **Quyền:** `catalog.manage`

## Luồng chính
1. Mở sản phẩm, chọn "Công thức".
2. Thêm dòng: nguyên liệu (sản phẩm `QUANTITY` cùng cửa hàng) và định lượng theo đơn vị của nguyên liệu (ví dụ 200 ml sữa, 15 g trà).
3. Hệ thống hiển thị giá vốn ước tính của một phần theo giá vốn bình quân hiện tại (chỉ người có `cost.view`).
4. Lưu. Áp dụng cho đơn hoàn tất sau thời điểm lưu.

## Ngoại lệ
- Nguyên liệu chính là sản phẩm đó, hoặc nguyên liệu có công thức → lỗi (không lồng công thức).
- Định lượng ≤ 0 → lỗi.

## Tiêu chí chấp nhận
- **Given** "Trà sữa" có công thức 200 ml sữa + 15 g trà **When** hoàn tất đơn 3 ly **Then** kho sữa giảm 600 ml, trà giảm 45 g, mỗi nguyên liệu có một `StockMovement` loại `RECIPE_CONSUMPTION`.
- **Given** sữa giá vốn 30 đ/ml, trà 400 đ/g **Then** giá vốn snapshot của dòng là 200 × 30 + 15 × 400 = 12.000 đ/ly.
- **Given** định lượng 0,5 g **Then** lưu chính xác là 500 phần nghìn (BR-34).
- **Given** sửa công thức sau khi đã bán **Then** đơn cũ không đổi giá vốn.

## Quyết định M7 (plan Q7, Q8)
- Chỉ sản phẩm không theo dõi tồn (`NONE`) có công thức; nguyên liệu là sản phẩm `QUANTITY` cùng cửa hàng, khác chính nó. Vì vậy công thức không thể lồng nhau.
- Tối đa 30 dòng, mỗi nguyên liệu một dòng. Lưu là thay cả công thức; danh sách rỗng là bỏ công thức. Nhật ký `product.recipe_changed`.
- Giá vốn ước tính chỉ trả cho người có `cost.view`.
- Sản phẩm đang là nguyên liệu (của công thức hoặc lựa chọn) thì không xóa được và không đổi được kiểu theo dõi tồn.
- Lúc hoàn tất, mỗi dòng trừ (công thức + nguyên liệu của các lựa chọn) × số lượng, làm tròn nửa lên tới phần nghìn (BR-33, BR-34); mỗi (dòng, nguyên liệu) một movement `RECIPE_CONSUMPTION` theo giá vốn bình quân. Thiếu tồn ở cửa hàng cấm bán âm → `BR-13` ở dòng đó.
- Giá vốn dòng = giá vốn của chính sản phẩm (nếu `QUANTITY`) + tổng (định lượng một phần × giá vốn bình quân), làm tròn tới đồng. Nguyên liệu chưa có giá vốn → dòng `cost_missing` (BR-28).
- Công thức và tùy chọn áp theo lúc hoàn tất, kể cả với đơn mở theo bàn.

## API gợi ý
`GET/PUT /api/v1/stores/{storeId}/products/{id}/recipe`
