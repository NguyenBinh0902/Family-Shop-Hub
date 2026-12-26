# Context: Inventory (`internal/inventory`)

Nhà cung cấp, nhập hàng, tồn kho theo số lượng, đơn vị serial, giá vốn, kiểm kê.

## Thực thể

**Supplier** (cấp hộ): `id`, `household_id`, `name`, `phone` (nullable, không bắt duy nhất), `address`, `note`. Ai có `stock.receive` ở một cửa hàng của hộ thì xem và tạo được (qua route của cửa hàng).

**PurchaseReceipt**: `id` (UUID v7 do client sinh, idempotent), `household_id`, `store_id`, `supplier_id` (nullable), `received_at` (thời điểm server), `created_by`, `note`, `total` (Money), `payment_method` (`CASH` \| `BANK_TRANSFER` \| `EWALLET`), `payment_account_id` (nullable, tài khoản/ví `ACTIVE` của chủ thể, khớp hình thức). Bất biến sau khi ghi.

**PurchaseReceiptLine**: `product_id` (mỗi sản phẩm một dòng), `quantity`, `line_total` (người dùng nhập), `unit_cost` = `round(line_total / quantity)` để hiển thị và làm `unit_cost` của movement; với hàng serial là danh sách `{serial, unit_cost}` (mỗi serial quantity = 1).

**StockLevel**: khóa `(store_id, product_id)`; `on_hand` (Quantity, có thể âm nếu cửa hàng cho bán âm), `avg_cost` (Money, nullable khi chưa từng nhập), `updated_at`.

**StockMovement** (chỉ thêm, BR-37): `id`, `household_id`, `store_id`, `product_id`, `type`, `quantity_delta` (Quantity, có dấu), `unit_cost` (Money), `ref_type`, `ref_id`, `occurred_at`, `created_by`.

| type | Khi nào | Dấu |
| --- | --- | --- |
| `RECEIPT` | Nhập hàng | + |
| `SALE` | Bán sản phẩm `QUANTITY` | − |
| `RECIPE_CONSUMPTION` | Trừ nguyên liệu khi bán món | − |
| `SALE_REVERSAL` | Hủy đơn, hoàn kho | + |
| `ADJUSTMENT` | Kiểm kê | ± |

**SerialUnit**: `id`, `household_id`, `store_id`, `product_id`, `serial`, `unit_cost`, `status`, `receipt_id`, `sold_order_id` + `sold_line_no` (dòng đơn), `sold_at`, `warranty_until` (date), `reserved_deposit_id`, `created_at`.

**StockCount**: `id` (UUID v7 do client sinh, idempotent), `household_id`, `store_id`, `counted_at`, `created_by`, `reason`; dòng `{product_id, system_qty, counted_qty, delta}`, `system_qty` là tồn lúc xác nhận. Kiểm kê là giao dịch kho (BR-08, BR-06).

## Trạng thái SerialUnit

```
IN_STOCK → RESERVED (nhận cọc) → IN_STOCK (hủy cọc)
IN_STOCK → SOLD (bán)          RESERVED → SOLD (bán từ cọc)
SOLD → IN_STOCK (hủy đơn)       SOLD → RESERVED (hủy đơn bán từ cọc, M6)
RETURNED: để dành cho trả hàng sau MVP
```

Duy nhất `(household_id, serial)` với các đơn vị `IN_STOCK`, `RESERVED` (BR-11) — dùng partial unique index. Serial chuẩn hóa: bỏ khoảng trắng và dấu `-`, chữ hoa, rồi chỉ chữ và số, 4–40 ký tự (M6 plan Q6).

Sản phẩm serial không có `StockLevel`: tồn là số máy `IN_STOCK`. Mỗi máy nhập, bán, hoàn có một movement ±1 theo giá nhập của máy, có `serial_unit_id` (BR-37). Giữ cọc và hủy cọc chỉ đổi trạng thái, không có movement (M6 plan Q8). DB chỉ cho role ứng dụng đổi `status`, `sold_*`, `warranty_until`, `reserved_deposit_id`, và trigger chỉ cho các chuyển trạng thái ở trên (M6 plan Q13).

## Giá vốn bình quân (BR-09, BR-28, BR-33)

Khi nhập `q` đơn vị với thành tiền `T` vào sản phẩm đang tồn `Q` với giá vốn `C`:

- Nếu `Q ≤ 0` hoặc `C` rỗng: `C_mới = round(T / q)`.
- Ngược lại: `C_mới = round((Q × C + T) / (Q + q))`, làm tròn tới đồng, nửa lên.

Dùng thành tiền `T` thay vì đơn giá đã làm tròn để không mất phần lẻ trước khi chia: với ml, g, đơn giá vài chục đồng, làm tròn đơn giá trước có thể lệch vài phần trăm. Trong code `Q`, `q` là phần nghìn, nên tử số là `Q × C + 1000 × T` và mẫu số `Q + q` (tính 128 bit, `kernel.MulDivRound`).

Ví dụ: tồn 10 kg giá 50.000 đ/kg, nhập 5 kg thành tiền 280.000 đ → (500.000 + 280.000) / 15 = 52.000 đ/kg.

Ví dụ phần lẻ: tồn 3 ly giá 10.000, nhập 4 ly thành tiền 44.000 → 74.000 / 7 = 10.571,43 → 10.571 đ.

Bán và hoàn kho không thay đổi giá vốn bình quân. Hoàn kho khi hủy đơn dùng giá vốn snapshot của dòng đơn làm `unit_cost` của movement.

`Quantity` là phần nghìn: phép nhân `Quantity × Money` phải chia 1000 sau cùng và làm tròn một lần (đặt trong `kernel`, có test).

## Cung cấp cho Sales (trong cùng transaction)

`inventory/app.StockService`, dựng bằng `NewStockService(repos, clock)` từ repository của transaction bên gọi (ADR-0004): đơn và kho cùng commit hoặc cùng rollback. Bên gọi đã kiểm tra quyền bán; `StockService` chỉ giữ quy tắc kho.

```go
// Trừ kho các dòng QUANTITY của đơn orderID: mỗi dòng một movement SALE (ref_type sales_order),
// trả giá vốn đơn vị để snapshot (BR-10); chưa có giá vốn → UnitCost 0, CostMissing (BR-28).
Consume(ctx, scope, orderID uuid.UUID, lines []ConsumeLine{ProductID, Quantity}) ([]ConsumeResult{UnitCost, CostMissing}, error)
// Hoàn kho phiếu hoàn reversalID: mỗi dòng một movement SALE_REVERSAL (ref_type sales_reversal)
// theo giá vốn snapshot của dòng đơn (BR-15). Giá vốn bình quân không đổi.
Restore(ctx, scope, reversalID uuid.UUID, lines []RestoreLine{ProductID, Quantity, UnitCost}) error
```

- Không đủ tồn và cửa hàng chặn bán âm → lỗi `BR-13`, không ghi gì; mỗi dòng thiếu có lỗi trường `lines[i].quantity` kèm tồn còn lại. Nhiều dòng cùng sản phẩm trừ lần lượt vào cùng một tồn.
- Cửa hàng thiếu `inv.quantity` → `CAPABILITY_MISSING`; tạm ngưng/đóng → `STORE_SUSPENDED`/`BR-05`. Dòng không phải sản phẩm `QUANTITY` của cửa hàng hoặc số lượng ≤ 0 là lỗi lập trình của bên gọi (lỗi thường, 500).
- Bán và hoàn kho là giao dịch kho: đặt `costing_locked_at` (BR-08), `has_transactions` của cửa hàng và sản phẩm.
- Serial (M6): `SellSerials` (khóa máy theo id, `IN_STOCK` → `SOLD`, hoặc `RESERVED` → `SOLD` khi đơn trừ cọc của chính máy đó; trả giá nhập và hạn bảo hành), `UnsellSerials` (hủy đơn), `ReserveSerial`, `ReleaseSerial` (cọc). Máy không đúng trạng thái → `BR-11`.

## Use case

UC-12, UC-13, UC-14, UC-15.
