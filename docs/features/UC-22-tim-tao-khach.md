# UC-22 Tìm hoặc tạo khách theo số điện thoại

- **Milestone:** M5 · **Context:** customer · **Capability:** `core.customer` · **Tác nhân:** Nhân viên, Quản lý, Chủ hộ
- **Quy tắc:** BR-20 · **Quyền:** `customer.view`

## Luồng chính
1. Ở POS hoặc màn hình khách hàng, gõ số điện thoại hoặc tên. Hệ thống gợi ý khách trong **cả hộ** (tìm theo đầu số, tên không dấu).
2. Chọn khách có sẵn, hoặc "Thêm khách" với tên + số điện thoại (số điện thoại có thể bỏ trống).
3. Khách được gắn vào đơn đang bán.

## Ngoại lệ
- Tạo khách với số đã có trong hộ → trả khách hiện có (HTTP 200, có cờ `existing=true`), không tạo trùng.
- Số sai định dạng → lỗi trường.

## Tiêu chí chấp nhận
- **Given** khách "Chị Lan 0912345678" được tạo ở tiệm điện thoại **When** nhân viên quán trà sữa cùng hộ gõ "0912" **Then** thấy "Chị Lan".
- **Given** tạo khách số "0912 345 678" khi đã có 0912345678 **Then** không có bản ghi mới.
- **Given** hai hộ khác nhau **Then** khách của hộ này không bao giờ hiện ở hộ kia.
- Kết quả tìm kiếm cho nhân viên chỉ gồm tên và số điện thoại, không kèm lịch sử ở cửa hàng khác.

## Quyết định M5 (plan Q2, Q7)
- Tìm trong cả hộ: `q` khớp đầu số điện thoại (bỏ khoảng trắng, dấu chấm, gạch; `+84` → `0`) hoặc tên không dấu chứa `q`. Tối đa 20 kết quả, xếp theo tên. `owing=true` chỉ lấy khách đang nợ tại cửa hàng này.
- Mỗi kết quả gồm tên, số điện thoại và nợ còn lại **tại cửa hàng này**; không có gì của cửa hàng khác (BR-21).
- Tên 1–120 ký tự, ghi chú ≤ 500. Tạo mới 201; số đã có → 200 `existing=true` với khách cũ, không đổi tên hay ghi chú (BR-20).
- Mọi vai trò có `customer.view` sửa được tên, số điện thoại, ghi chú. Số mới trùng khách khác trong hộ → 409 `PHONE_TAKEN`.

## API gợi ý
`GET /api/v1/stores/{storeId}/customers?q=` · `POST /api/v1/stores/{storeId}/customers` · `PATCH .../customers/{id}`

Đường dẫn qua `storeId` để xác định phạm vi và quyền, dù khách thuộc cấp hộ.
