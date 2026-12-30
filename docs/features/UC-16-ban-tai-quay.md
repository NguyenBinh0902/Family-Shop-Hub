# UC-16 Bán tại quầy

- **Milestone:** M4 (gắn khách và bán nợ bổ sung ở M5, tùy chọn món ở M7) · **Context:** sales (+ inventory, customer, setup) · **Capability:** `core.pos` · **Tác nhân:** Nhân viên, Quản lý, Chủ hộ
- **Quy tắc:** BR-10, BR-13, BR-14, BR-16, BR-17, BR-18, BR-19, BR-25, BR-28, BR-33, TAX-02, TAX-04, NFR-03, NFR-04 · **Quyền:** `sale.create`, `sale.discount`

## Mục tiêu
Bán một đơn nhanh nhất có thể; một đơn thường dưới 15 giây.

## Luồng chính
1. Màn hình POS hiển thị sản phẩm `is_sellable`, `ACTIVE`, nhóm theo danh mục, có ô tìm kiếm.
2. Nhân viên chạm sản phẩm để thêm (chạm lại tăng số lượng). Nếu có nhóm tùy chọn → hộp chọn tùy chọn (M7).
3. (M5) Gắn khách theo số điện thoại (UC-22).
4. (Tùy chọn) Giảm giá cấp đơn: số tiền hoặc %.
5. Bấm "Thanh toán", chọn một hoặc nhiều hình thức: tiền mặt (nhập tiền khách đưa → hiện tiền thối), chuyển khoản (chọn tài khoản của chủ thể), ví, (M5) ghi nợ.
6. Client gửi đơn với `id` UUID v7 sinh từ trước (BR-17).
7. Server hoàn tất đơn theo các bước ở `domain/sales.md`.
8. Hiển thị "Đã bán" kèm nút In (UC-21) và "Đơn mới".

## Ngoại lệ
- Tồn không đủ: cửa hàng cho bán âm → vẫn bán, tồn âm; cửa hàng chặn → lỗi `BR-13` chỉ rõ sản phẩm thiếu.
- Tổng thanh toán ≠ tổng tiền → lỗi `BR-18`.
- Ghi nợ không có khách → lỗi `BR-19`.
- Nhân viên giảm giá vượt mức trần → lỗi 403 kèm mức trần.
- Mạng lỗi khi gửi → client gửi lại cùng `id`; server trả đơn đã có nếu đã tạo.
- Cửa hàng không `ACTIVE` → từ chối.

## Chi tiết đã chốt (M4)
- **Giá đổi giữa chừng:** mỗi dòng gửi kèm giá POS đang hiển thị (`unitPrice`). Khác giá hiện tại → 409 `PRICE_CHANGED`, mỗi dòng lệch có lỗi trường `lines[i].unitPrice` ghi giá mới, không ghi gì. POS cập nhật giỏ rồi cho bấm lại.
- **Gửi lại cùng `id` (BR-17):** server lưu dấu nội dung đơn (`request_hash`). Cùng cửa hàng, cùng nội dung → 200 kèm đơn cũ; khác nội dung hoặc khác cửa hàng → 409 `DOCUMENT_ID_TAKEN`. Client chỉ gửi lại cùng `id` khi lỗi mạng; sau một câu trả lời rõ ràng của server mà giỏ đổi thì sinh `id` mới.
- **Dòng đơn:** số lượng thập phân tối đa 3 chữ số lẻ như M3; một sản phẩm một dòng (trùng → lỗi trường). Sản phẩm phải của cửa hàng, đang bán, `is_sellable`. Sản phẩm serial bị từ chối cho tới M6; POS ẩn chúng.
- **Giá vốn:** sản phẩm `QUANTITY` lấy giá vốn bình quân lúc bán (BR-10, BR-28). Sản phẩm không theo dõi tồn ghi `unit_cost` 0 và **không** đánh dấu thiếu giá vốn; từ M7, món có công thức lấy giá vốn từ nguyên liệu (UC-11).
- **Giảm giá:** Quản lý và Chủ hộ giảm tới `subtotal`. Nhân viên: `discount_amount × 100 ≤ mức trần × subtotal`, vượt → 403 `DISCOUNT_CAP` kèm mức trần. Phần trăm quy ra tiền bằng `DivRound(subtotal × %, 100)` (BR-33).
- **Thanh toán:** mỗi khoản > 0; tối đa một khoản tiền mặt; `tendered ≥ amount` và chỉ với tiền mặt. Chuyển khoản/ví **bắt buộc chọn tài khoản/ví** nếu chủ thể có tài khoản (ví) đang dùng cùng loại, không có thì bỏ trống được; có chọn thì phải đúng loại và đang dùng. `DEBT` (Ghi nợ, M5) gộp được với các hình thức khác; đơn có khoản `DEBT` phải có `customerId` của hộ, không có → `BR-19`, khách không có trong hộ → `CUSTOMER_NOT_FOUND`. Nợ của đơn = Σ khoản `DEBT`, tạo đúng một Receivable `OPEN` trong cùng transaction (M5 plan Q1). `DEPOSIT` → lỗi trường (M6).
- **Tùy chọn (M7):** dòng mang `optionIds`; luật chọn, đơn giá và snapshot theo UC-10. Cùng món khác tùy chọn là hai dòng.
- **Khách (M5):** `customerId` tùy chọn, gắn cả khi không ghi nợ; hóa đơn in tên và số điện thoại khách, khoản `DEBT` in là "Ghi nợ" (M5 plan Q14).
- **Số đơn:** `yyMMdd-NNN`, đếm từ 1 mỗi ngày nghiệp vụ theo cửa hàng; quá 999 thành 4 chữ số. Số cấp trong transaction của đơn nên đơn lỗi không làm nhảy số.
- Bán không tạo phiếu thu chi; tiền vào đọc từ thanh toán của đơn (`domain/reporting.md`).
- Sau khi commit gọi `InvoiceIssuer` (no-op trong MVP, TAX-04); lỗi chỉ ghi log.
- **Ai xem đơn nào:** Nhân viên chỉ thấy đơn mình tạo (danh sách và chi tiết, đơn khác → 404); Quản lý và Chủ hộ thấy mọi đơn. Danh sách lọc theo ngày nghiệp vụ (mặc định hôm nay) và trạng thái, mới nhất trước, `limit` + `cursor`.
- **Doanh thu hôm nay trên trang chủ:** người có `report.store` thấy doanh thu và số đơn cả cửa hàng (đơn hoàn tất hôm nay trừ phiếu đảo hôm nay, BR-29); Nhân viên thấy số đơn và tổng tiền đơn của mình.
- **Dữ liệu cho POS:** `GET .../pos/catalog` trả nhóm, sản phẩm bán được kèm giá và tồn (sản phẩm `QUANTITY`), tài khoản/ví nhận tiền (tên + 4 số cuối), `allowNegativeStock` và mức giảm tối đa của người đang xem; không có giá vốn.

## Tiêu chí chấp nhận
- **Given** "Bánh mì" `QUANTITY` 15.000 tồn 10 **When** bán 2, trả tiền mặt 50.000 **Then** đơn `COMPLETED` tổng 30.000, Payment `CASH` 30.000 với `tendered` 50.000, tồn còn 8, có movement `SALE` −2.
- **Given** cùng đơn gửi hai lần với cùng `id` **Then** chỉ có một đơn, tồn chỉ giảm một lần, lần hai trả 200 với đơn cũ.
- **Given** cửa hàng chặn bán âm, tồn 1 **When** bán 2 **Then** lỗi `BR-13`, không ghi gì.
- **Given** đơn 100.000, giảm 15% **Then** `discount_amount` 15.000, `total` 85.000.
- **Given** đơn 33.333, giảm 10% **Then** `discount_amount` 3.333 (BR-33).
- **Given** nhân viên, mức trần 0% **When** giảm 5.000 **Then** 403.
- **Given** trả 50.000 chuyển khoản + 35.000 tiền mặt cho đơn 85.000 **Then** hai Payment đúng hình thức, chuyển khoản gắn `account_id`.
- **Given** sản phẩm chưa từng nhập (chưa có giá vốn) **When** bán **Then** dòng có `unit_cost` 0 và `cost_missing=true` (BR-28).
- **Given** đơn hoàn tất lúc 23:30 ngày 01/12 giờ Việt Nam (16:30 UTC) **Then** báo cáo tính vào ngày 01/12 và số đơn có dạng `261201-NNN`.
- Có test chạy song song 20 request cùng `id` chỉ tạo một đơn.

## API gợi ý
`POST /api/v1/stores/{storeId}/orders` (tạo và hoàn tất) · `GET .../orders/{id}` · `GET .../pos/catalog` (dữ liệu tối giản cho POS: sản phẩm, giá, tùy chọn)

## Ghi chú UI
Lưới sản phẩm nút lớn; giỏ hàng luôn thấy trên máy tính bảng, kéo lên từ dưới trên điện thoại. Hỏi chủ repo bố cục trước khi làm (frontend.md mục 6).
