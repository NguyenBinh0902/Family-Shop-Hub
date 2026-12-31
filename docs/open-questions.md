# Quyết định và câu hỏi mở

## Đã chốt

| Câu hỏi | Quyết định |
| --- | --- |
| Cách đăng nhập | Số điện thoại + mật khẩu; OTP khi quên mật khẩu |
| Nhân viên giảm giá | Cấu hình mức trần theo cửa hàng, mặc định 0% |
| Nguyên liệu theo lô, hạn dùng | Không có trong MVP |
| Trả hàng một phần | MVP chỉ hủy cả đơn; bút toán đảo ghi theo dòng (BR-15) |
| Thu mua máy cũ | Có, nhưng sau MVP |
| Đổi vai trò ở cùng cửa hàng | Chủ hộ thu hồi vai trò cũ rồi gán lại; mỗi người một vai trò mỗi cửa hàng |
| Mật khẩu có dấu tiếng Việt | Frontend chuẩn hóa Unicode NFC trước khi gửi |
| In hóa đơn | In từ trình duyệt, khổ 58 mm và 80 mm |
| Gói dịch vụ | Chưa thu phí; giới hạn 5 cửa hàng, 20 thành viên mỗi hộ |
| Nhân viên xem tồn cửa hàng khác | Không |
| Số repo | Một repo cho cả backend và frontend |
| Nhập giá khi nhập hàng (M3) | Nhập thành tiền dòng; giá vốn bình quân tính từ thành tiền, đơn giá chỉ để hiển thị |
| Kiểm kê khi tồn đổi giữa chừng (M3) | Nháp chỉ ở client; xác nhận gửi tồn đã thấy, khác thì 409 `STOCK_CHANGED` |
| Chứng từ gửi lặp (M3) | Phiếu nhập, kiểm kê idempotent theo `id` UUID v7 do client sinh, như đơn bán (BR-17) |
| Trùng tên, SKU sản phẩm (M3) | Tên: không phân biệt hoa thường, có phân biệt dấu, chỉ giữa sản phẩm đang bán. SKU: duy nhất kể cả ngừng bán |
| Nhóm sản phẩm (M3) | Tên duy nhất trong cửa hàng; xóa nhóm đưa sản phẩm về "Chưa phân nhóm" |
| Giá bán đổi khi đang bấm đơn (M4) | Dòng đơn gửi kèm giá đã thấy; khác giá hiện tại → 409 `PRICE_CHANGED`, POS cập nhật rồi bấm lại |
| Nhân viên xem đơn (M4) | Chỉ đơn mình tạo; doanh thu cả cửa hàng cần `report.store` |
| Giá vốn sản phẩm không theo dõi tồn (M4) | 0, không đánh dấu thiếu giá vốn; món có công thức lấy giá vốn từ nguyên liệu (M7) |
| Tài khoản nhận chuyển khoản/ví khi bán (M4) | Bắt buộc chọn nếu chủ thể có tài khoản (ví) đang dùng cùng loại |
| Chia sẻ hóa đơn (M4) | Ảnh vẽ bằng canvas ở client, không thêm thư viện |
| Nhà cung cấp (M3) | Dữ liệu cấp hộ, xem và tạo qua route cửa hàng với `stock.receive`; SĐT không bắt duy nhất |

## CHƯA CHỐT – không implement

- Cách gom doanh thu nhiều địa điểm của cùng một chủ thể khi kê khai, và mẫu tờ khai thuế. Cần hỏi kế toán thuế. Ảnh hưởng: UC-29 (chỉ phần tạo tờ khai), TAX-06 (giá trị ngưỡng).
- Nhà cung cấp SMS OTP hoặc Zalo ZNS. Ẩn sau port `OTPSender`; khi phát triển dùng adapter ghi mã ra log.

## Phải xử lý trước khi có người dùng thật

- **Quên mật khẩu ở production:** đang tắt (trả 503) cho tới khi chọn nhà cung cấp SMS/Zalo ZNS. Nếu gia đình dùng thử trước đó, cần một cách khác, ví dụ Chủ hộ đặt lại mật khẩu giúp.
- **File Docker Compose cho production:** `docker-compose.yml` hiện mặc định `APP_ENV=development` (cookie không `Secure`, mã OTP ghi ra log). Cần file riêng cho VPS với `APP_ENV=production` và tên miền thật trong Caddyfile.

## Mặc định BA đề xuất – cần chủ repo xem lại

Các mục dưới đây đã được viết vào tài liệu và **được áp dụng** trừ khi chủ repo thay đổi. Chúng là chi tiết cần có để developer không phải tự đoán.

| Mục | Mặc định | Ở đâu |
| --- | --- | --- |
| Giá vốn khi tồn âm hoặc chưa có giá vốn | BR-28 | rules.md |
| Ngày ghi nhận bút toán đảo | Ngày hủy (BR-29) | rules.md |
| Tiền cọc, thu nợ, trả nhà cung cấp | Không phải doanh thu / chi phí vận hành (BR-30, BR-31, BR-32) | rules.md |
| Làm tròn tiền | Tới đồng, nửa lên; số âm làm tròn ra xa số 0 (chủ repo chốt 25/11/2026) (BR-33) | rules.md |
| Đăng ký không xác minh SĐT bằng OTP | Chấp nhận trong MVP vì chưa có nhà cung cấp SMS | UC-01 |
| Mời thành viên | Bằng đường link có mã, Chủ hộ tự gửi qua Zalo; hạn 7 ngày, dùng một lần | UC-03 |
| Phiên đăng nhập | Hết hạn sau 30 ngày không dùng | UC-02 |
| Phiếu nhập sai | Không sửa, không hủy; điều chỉnh bằng kiểm kê | UC-12 |
| Nhập hàng | Coi như trả đủ tiền ngay; công nợ nhà cung cấp ngoài phạm vi | UC-12 |
| Hủy cọc | Quản lý chọn hoàn tiền hoặc giữ tiền cọc | UC-19 |
| Topping trừ nguyên liệu | Tùy chọn có thể mang danh sách nguyên liệu riêng | UC-10 |
| Số đơn hiển thị | `yyMMdd-NNN`, đếm lại mỗi ngày theo từng cửa hàng | domain/sales.md |
| Giảm giá | Chỉ ở cấp đơn (số tiền hoặc %), không giảm theo dòng | UC-16 |
| Tìm khách | Đầu số hoặc tên không dấu, cả hộ, 20 kết quả; kết quả chỉ kèm nợ tại cửa hàng đang xem (M5 plan Q7) | UC-22 |
| Hủy đơn đã thu nợ một phần | Từ chối `DEBT_COLLECTED`; chưa thu thì khoản nợ `VOIDED` (M5 plan Q9) | UC-20 |
| Điều chỉnh phiếu thu chi | Chỉ phiếu tay gốc, nhiều lần, tổng không âm (chủ repo chốt 20/12/2026) | UC-26 |
| Quét IMEI | Máy quét cầm tay và gõ tay; camera qua `BarcodeDetector` khi trình duyệt có, không thêm thư viện (chủ repo chốt 26/12/2026). Quét camera chưa cần ở quy mô hiện tại, làm cụ thể khi cần (chủ repo chốt 27/12/2026) | UC-13, UC-18 |
| Hoàn cọc | Luôn hoàn đủ; hình thức mặc định như lúc nhận, đổi được (chủ repo chốt 26/12/2026) | UC-19 |
| Tồn hàng serial | Không có mức tồn; mỗi máy một movement ±1 theo giá nhập của máy (M6 plan Q8) | domain/inventory.md |
| Lưu đơn mở theo bàn | Bảng riêng, thanh toán thành đơn bán cùng mã (chủ repo chốt 28/12/2026, ADR-0006) | UC-17 |
| Tách đơn | Đơn tách không gắn bàn, thanh toán ngay; mỗi bàn tối đa một đơn mở (chủ repo chốt 28/12/2026) | UC-17 |
| Gọi món theo bàn | Sửa trên máy, bấm "Lưu đơn" mới gửi; tab Bán hàng mở màn Bàn (chủ repo chốt 28/12/2026) | UC-17 |
| Công thức trên sản phẩm nào | Chỉ sản phẩm không theo dõi tồn; nguyên liệu là sản phẩm theo số lượng, nên không lồng (M7 plan Q7) | UC-11 |
