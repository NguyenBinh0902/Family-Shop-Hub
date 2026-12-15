# Ví dụ: UC-12 Nhập hàng

File: `docs/flows/uc-12-nhap-hang.flow.json`. Xem: `make flows` rồi mở http://localhost:8099/viewer/#/uc-12-nhap-hang/flow.

- **Node** theo layer: `user` → `h.tenant`, `h.create` (adapter vào) → `uc.receive` (ReceiveStock, ngoài transaction) và `uc.receiveTx` (receive, trong transaction) cùng hai hàm phụ `uc.qstore`, `uc.refs` → sáu port → domain `dom.newReceipt`, `dom.apply`, `dom.receive`, `dom.cashEntry` → adapter `ad.setup`, `ad.catalog`, `ad.cash` gọi app của setup/catalog/cashbook (`x.*`) → repository postgres → bảng.
- **Transaction:** các bước 5–56 có `"group": "tx"`; bước 1–4 (middleware, handler, dựng phiếu từ form) và trả kết quả nằm ngoài.
- **Nhánh alt:** gửi lại cùng id (bước 7, trả 200), phiếu 0 đ bỏ qua phiếu chi (bước 42), request song song thua ở khóa chính (bước 34: rollback, đọc lại trong transaction đọc, trả 200).
- **Nhánh error:** mỗi lỗi vẽ từ node phát hiện nó về `user` với `order` của bước đó, và có mục trong `errors` trỏ biến lỗi hoặc hàm kiểm tra.
- **Rules:** BR-09/BR-28/BR-33 ở `StockLevel.Receive` và `kernel.MulAddDivRound`, BR-37 ở `Apply`, BR-32 ở adapter cashbook, Q7 ở `ReceiveStock`, khóa theo thứ tự ở query `LockStockLevels`.
- **Entity:** PurchaseReceipt (struct `ReceiptState`), ReceiptLine, StockLevel, Movement, CashEntry, với field, bất biến và quan hệ.
