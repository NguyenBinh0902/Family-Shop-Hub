# ADR-0005: Đọc dữ liệu trước khi biết hộ mà vẫn giữ RLS

- **Trạng thái:** Đã chấp nhận
- **Ngày:** 2026-12-03

## Bối cảnh

Mọi bảng tenant có RLS theo `app.household_id` (ADR-0003, ADR-0004). Nhưng có ba chỗ phải đọc dữ liệu tenant khi chưa biết hộ:

1. `GET /me` liệt kê các hộ của người dùng (từ M2: kèm các cửa hàng được vào).
2. Middleware tenant kiểm tra người dùng có membership trong hộ ở URL không; với URL `/stores/{storeId}` (M2) còn phải tìm cửa hàng thuộc hộ nào.
3. Người nhận lời mời chỉ có mã, chưa biết mã thuộc hộ nào.

Dùng role ứng dụng có `BYPASSRLS` hoặc kết nối riêng không RLS cho các chỗ này sẽ mở một đường vòng qua lớp chặn thứ hai.

## Quyết định

- Thêm biến `app.user_id` (hàm `app_current_user()`), do `db.TxRunner.InUserTx` đặt, transaction **chỉ đọc**. Mỗi transaction chỉ đặt một trong hai biến, vì các policy gộp bằng OR.
- `memberships` và `households` có thêm policy **chỉ SELECT**: người dùng thấy membership `ACTIVE` của chính mình và các hộ tương ứng. Policy này không bao giờ cho ghi.
- `stores` (M2) có policy chỉ SELECT `own_stores`: thấy cửa hàng nếu là Chủ hộ của hộ đó, hoặc có membership `ACTIVE` tại chính cửa hàng đó. Bộ chuyển cửa hàng trong `/me` và middleware `/stores/{storeId}` đọc qua policy này, nên Nhân viên cửa hàng A không biết cả sự tồn tại của cửa hàng C.
- Lời mời: hàm `find_invitation_household(code_hash)` là `SECURITY DEFINER`, cố định `search_path`, thu hồi quyền của PUBLIC, chỉ trả `household_id` của một mã. Sau đó mọi thao tác chạy trong `InTx` của hộ đó như bình thường.

## Hệ quả

- Không có kết nối hay role nào bỏ qua RLS; test quét catalog bảo đảm mọi bảng có `household_id` đều bật RLS.
- Biết mã mời thì biết được `household_id`. Chấp nhận được: mã 256 bit không đoán được, và người có mã vốn được mời vào hộ đó.
- Middleware đọc membership ở mỗi request: thêm một truy vấn nhỏ, đổi lại thu hồi quyền có hiệu lực ngay (UC-04).
