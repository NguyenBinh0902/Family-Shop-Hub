# Context: Sales (`internal/sales`)

Đơn bán, thanh toán, hủy đơn (bút toán đảo), phiếu cọc, bàn, hóa đơn. Là nơi ghi nhận doanh thu.

## Thực thể

**SalesOrder**

| Trường | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID v7 | Do client sinh (BR-17) |
| household_id, store_id | UUID | |
| number | string | `yyMMdd-NNN`, NNN đếm lại mỗi ngày nghiệp vụ theo cửa hàng (bảng `sales_order_counters`, khóa tới khi đơn commit nên không nhảy số); cấp khi hoàn tất |
| business_date | date | Ngày `Asia/Ho_Chi_Minh` của `completed_at` (BR-25) |
| status | `COMPLETED` \| `CANCELLED` | `OPEN` có trong CHECK nhưng không dùng: đơn mở ở bảng riêng (ADR-0006) |
| customer_id | UUID, nullable | Khách của hộ (M5) |
| customer_name, customer_phone | string, nullable | Snapshot tên và số điện thoại khách lúc bán, như tên sản phẩm trên dòng (BR-10); sửa khách sau không đổi hóa đơn cũ |
| subtotal | Money | Tổng dòng |
| discount_type | `NONE` \| `AMOUNT` \| `PERCENT` | Giảm giá cấp đơn |
| discount_value | int64 | Số tiền hoặc phần trăm (0–100) |
| discount_amount | Money | Đã quy đổi, làm tròn (BR-33) |
| total | Money | `subtotal − discount_amount` ≥ 0 |
| note | string | |
| request_hash | bytes | sha256 nội dung đơn lúc gửi: cùng `id` khác nội dung bị từ chối (BR-17) |
| created_by, created_at | | |
| completed_by, completed_at | | Thời điểm ghi nhận doanh thu (BR-25) |
| cancelled_at, reversal_id | | |
| einvoice_ref | string, nullable | TAX-05 |

**OrderLine**: `order_id`, `line_no`, `product_id`, `product_name` và `unit` (snapshot), `options` (jsonb snapshot `[{optionId, group, name, priceDelta}]`), `quantity`, `unit_price` (giá bán + tổng price_delta), `line_total`, `unit_cost` (snapshot, BR-10), `cost_missing` (bool, BR-28), `serial_unit_id`, `serial` (snapshot).

Giá vốn của dòng món có công thức = tổng (định lượng nguyên liệu × giá vốn bình quân nguyên liệu) của công thức và tùy chọn, tính lúc hoàn tất.

Giảm giá cấp đơn không phân bổ xuống dòng trong MVP; báo cáo lợi nhuận dùng `total` của đơn và tổng `unit_cost × quantity` các dòng.

**Payment**: `order_id`, `payment_no`, `method` (`CASH` \| `BANK_TRANSFER` \| `EWALLET` \| `DEBT` \| `DEPOSIT`), `account_id` (tài khoản/ví của chủ thể, nullable), `amount` (> 0), `tendered` (khách đưa, chỉ `CASH`, để in tiền thối).

**Reversal**: `id`, `household_id`, `store_id`, `order_id`, `reason` (bắt buộc), `created_by`, `created_at` (ngày ghi nhận âm, BR-29), dòng `{order_line_id, quantity, amount, unit_cost}` (MVP: đủ mọi dòng), `total`.

**Deposit** (tiền nhận cọc ghi bằng CashEntry `DEPOSIT_RECEIVED`, mang hình thức và tài khoản; không tạo Payment): `id`, `household_id`, `store_id`, `customer_id` (bắt buộc), `serial_unit_id`, `amount`, `status` (`ACTIVE` \| `APPLIED` \| `CANCELLED`), `applied_order_id`, `cancel_mode` (`REFUND` \| `FORFEIT`), `cancel_reason`, `refund_method`, `refund_account_id` (hoàn qua đâu, mặc định như lúc nhận, M6 plan Q5), `cancelled_at`, `cancelled_by`, `method`, `account_id` (lúc nhận), `request_hash`, `created_by`, `created_at`. Payment `DEPOSIT` mang `deposit_id`. Trạng thái: `ACTIVE → APPLIED` (bán), `APPLIED → ACTIVE` (hủy đơn), `ACTIVE → CANCELLED`; DB chỉ cho các chuyển này (M6 plan Q13).

**DiningTable**: `id`, `store_id`, `name`, `sort_order`, `status` (`ACTIVE` \| `ARCHIVED`). Một bàn có tối đa một đơn mở.

**OpenOrder** (fnb.table, ADR-0006): bản nháp của một đơn theo bàn, sửa tự do (BR-35). `id` (UUID v7 của client, thành mã đơn bán khi thanh toán), `store_id`, `table_id` (rỗng với đơn tách để thanh toán riêng), `customer_id`, `note`, `version` (khóa lạc quan, +1 mỗi lần sửa), `created_by`, `created_at`, `updated_at`. Dòng: `line_no`, `product_id`, `product_name`, `unit`, `quantity`, `unit_price` (chốt lúc lưu, gồm tùy chọn), `options` (snapshot như OrderLine). Không phải doanh thu, không trừ kho.

## Trạng thái đơn

```
(fnb.table) OpenOrder → thanh toán: tạo đơn COMPLETED cùng id, xóa OpenOrder
            OpenOrder → bị xóa (chưa ghi gì, không cần bút toán)
(bán tại quầy) tạo thẳng COMPLETED
COMPLETED → CANCELLED (tạo Reversal)
```

## Hoàn tất đơn (một transaction DB)

1. Kiểm tra cửa hàng `ACTIVE`, quyền, giảm giá trong mức trần.
2. Kiểm tra thanh toán: tổng = `total` (BR-18); có `DEBT` thì phải có khách (BR-19); `DEPOSIT` phải khớp phiếu cọc của chính serial trong đơn.
3. Gọi Inventory: trừ kho, trừ nguyên liệu của công thức và tùy chọn (M7), bán serial, lấy giá vốn.
4. Ghi đơn `COMPLETED`, dòng (snapshot), thanh toán; cấp số đơn.
5. Có `DEBT` → gọi Customer tạo Receivable. Có `DEPOSIT` → phiếu cọc `APPLIED`.
6. Đánh dấu `has_transactions` cho cửa hàng và sản phẩm.
7. Sau commit: gọi `InvoiceIssuer` (no-op trong MVP; lỗi không làm hỏng đơn, chỉ log).

Idempotent: đọc đơn theo `id` trước, rồi đọc lại sau khi khóa bộ đếm số đơn (trước khi trừ kho, nên request trùng không bao giờ chạm tới kho); hai request cùng lúc va nhau ở khóa chính, request thua đọc lại đơn của request thắng. Đơn đã có với cùng `store_id` và cùng `request_hash` thì trả đơn đó (HTTP 200); khác cửa hàng hoặc khác nội dung → 409 `DOCUMENT_ID_TAKEN`.

Bất biến ở DB: role ứng dụng không UPDATE/DELETE được dòng đơn, thanh toán, phiếu đảo; của đơn chỉ đổi được `status`, `cancelled_at`, `reversal_id`, và trigger chỉ cho `COMPLETED → CANCELLED`. Đơn mở không nằm ở đây (ADR-0006).

## Hủy đơn

Tạo Reversal (đủ dòng), gọi Inventory hoàn kho/serial, gọi Customer đảo Receivable chưa thu. Nếu khách đã trả một phần nợ của đơn này thì từ chối hủy trong MVP (lỗi rõ ràng; hoàn tiền nợ đã thu là ngoài phạm vi). Đơn có `DEPOSIT` khi hủy: phiếu cọc chuyển lại `ACTIVE` và serial về `RESERVED`. Nguyên liệu đã trừ (`RECIPE_CONSUMPTION`) được trả lại theo đúng movement của đơn (M7 plan Q9).

## Ghi chú cho Reporting

Doanh thu = đơn `COMPLETED` (theo `completed_at`) trừ Reversal (theo `created_at`). Không lưu bảng tổng hợp riêng (BR-24).

## Use case

UC-16, UC-17, UC-18, UC-19, UC-20, UC-21.
