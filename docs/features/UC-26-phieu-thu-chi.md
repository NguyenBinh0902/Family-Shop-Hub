# UC-26 Ghi phiếu thu chi

- **Milestone:** M5 · **Context:** cashbook · **Capability:** `core.cashbook` · **Tác nhân:** Quản lý, Chủ hộ
- **Quy tắc:** BR-23, BR-26, BR-32 · **Quyền:** `cash.entry`

## Luồng chính
1. Chọn "Chi" hoặc "Thu", danh mục (lương, mặt bằng, điện nước, chi khác / thu khác), số tiền, hình thức, ngày (mặc định hôm nay, không chọn ngày tương lai), ghi chú.
2. Lưu. Phiếu bất biến.
3. Sổ thu chi: danh sách phiếu theo khoảng ngày, lọc theo danh mục; phiếu hệ thống (trả nhà cung cấp, thu nợ, cọc) hiển thị kèm liên kết tới chứng từ gốc.
4. **Điều chỉnh:** từ một phiếu tay, tạo phiếu điều chỉnh (số tiền chênh lệch, có thể âm) với lý do bắt buộc.

## Ngoại lệ
- Số tiền ≤ 0 ở phiếu thường → lỗi.
- Ngày tương lai → lỗi.
- Điều chỉnh phiếu hệ thống → không cho phép.

## Tiêu chí chấp nhận
- **Given** ghi chi mặt bằng 5.000.000 ngày 01/12 **Then** báo cáo chi phí vận hành tháng 12 tăng 5.000.000.
- **Given** phiếu ghi nhầm 5.000.000 thay vì 4.500.000 **When** điều chỉnh −500.000 **Then** phiếu gốc không đổi, chi phí vận hành tháng còn 4.500.000, nhật ký có lý do.
- **Given** gọi API sửa hoặc xóa phiếu **Then** không tồn tại endpoint đó.
- **Given** Nhân viên **When** ghi phiếu chi **Then** 403.

## Quyết định M5 (plan Q4, Q11, Q12)
- Phiếu tay chỉ dùng danh mục `SALARY`, `RENT`, `UTILITIES`, `OTHER_EXPENSE` (chi), `OTHER_INCOME` (thu); danh mục hệ thống → lỗi trường. Số tiền > 0, ngày ≤ hôm nay giờ Việt Nam, không giới hạn lùi. Mã phiếu UUID v7 do client sinh, gửi lại an toàn. Luật chọn tài khoản/ví như UC-16; cửa hàng tạm ngưng → `BR-05`.
- Điều chỉnh: chỉ phiếu `MANUAL` gốc, bao nhiêu lần cũng được; phiếu gốc + Σ điều chỉnh ≥ 0 (về 0 coi như hủy phiếu). Phiếu điều chỉnh có cùng hướng, danh mục, hình thức, tài khoản với phiếu gốc, ngày = hôm nay, ghi chú = lý do (bắt buộc), nhật ký `cash_entry.adjusted` (BR-26). Điều chỉnh phiếu hệ thống hoặc phiếu điều chỉnh → 409 `CASH_ENTRY_NOT_ADJUSTABLE`.
- Sổ: lọc `from`/`to` (mặc định đầu tháng tới hôm nay) và danh mục, mới nhất trước, có phân trang; kèm tổng thu, tổng chi của khoảng đã tính điều chỉnh. Phiếu hệ thống có liên kết tới phiếu nhập hoặc biên nhận thu nợ.

## API gợi ý
`GET/POST /api/v1/stores/{storeId}/cash-entries` · `POST .../cash-entries/{id}/adjustments`
