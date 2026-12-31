package domain

import "familyshop-hub/internal/kernel"

// Business errors.
var (
	// ErrPriceChanged: the price the till showed is no longer the price
	// (M4 plan Q1). The fields give the new price of each line that moved.
	ErrPriceChanged = &kernel.Error{Code: "PRICE_CHANGED", Kind: kernel.ErrorKindConflict,
		Message: "Giá bán đã thay đổi. Hãy xem lại giỏ hàng rồi thanh toán lại."}
	// ErrDiscountCap: staff gave more discount than the store allows (Q8).
	ErrDiscountCap = &kernel.Error{Code: "DISCOUNT_CAP", Kind: kernel.ErrorKindForbidden,
		Message: "Giảm giá vượt mức cho phép."}
	ErrPaymentMismatch = &kernel.Error{Code: "BR-18", Kind: kernel.ErrorKindInvalid,
		Message: "Tổng các khoản thanh toán phải bằng tiền đơn."}
	// ErrDepositMismatch: a DEPOSIT payment does not match the deposit it
	// names (BR-18, UC-19). The fields say what to fix.
	ErrDepositMismatch = &kernel.Error{Code: "BR-18", Kind: kernel.ErrorKindInvalid,
		Message: "Khoản trừ cọc không khớp phiếu cọc."}
	ErrDebtNeedsCustomer = &kernel.Error{Code: "BR-19", Kind: kernel.ErrorKindInvalid,
		Message: "Bán nợ phải chọn khách hàng."}
	// ErrCustomerNotFound: the order names no customer of the household.
	ErrCustomerNotFound = &kernel.Error{Code: "CUSTOMER_NOT_FOUND", Kind: kernel.ErrorKindInvalid,
		Message: "Không tìm thấy khách hàng. Hãy chọn lại khách."}
	// ErrDebtCollected: part of the order's debt was collected, so the order
	// can no longer be cancelled (UC-20, M5 plan Q9).
	ErrDebtCollected = &kernel.Error{Code: "DEBT_COLLECTED", Kind: kernel.ErrorKindConflict,
		Message: "Khách đã trả một phần nợ của đơn này nên không hủy được đơn."}
	// ErrNoDeposits: the store does not take deposits (serial.deposit).
	ErrNoDeposits = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không nhận cọc."}
	ErrSerialUnitNotFound = &kernel.Error{Code: "SERIAL_UNIT_NOT_FOUND", Kind: kernel.ErrorKindInvalid,
		Message: "Không tìm thấy máy này ở cửa hàng."}
	ErrDepositNotFound = &kernel.Error{Code: "DEPOSIT_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy phiếu cọc."}
	// ErrDepositNotActive: the deposit was already taken off an order or
	// cancelled (UC-19).
	ErrDepositNotActive = &kernel.Error{Code: "DEPOSIT_NOT_ACTIVE", Kind: kernel.ErrorKindConflict,
		Message: "Phiếu cọc đã được trừ vào đơn hoặc đã hủy."}
	ErrOrderNotCompleted = &kernel.Error{Code: "ORDER_NOT_COMPLETED", Kind: kernel.ErrorKindConflict,
		Message: "Chỉ hủy được đơn đã hoàn tất."}
	ErrOrderNotFound = &kernel.Error{Code: "ORDER_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy đơn."}
	ErrCapabilityMissing = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không có chức năng bán tại quầy."}
	// ErrDocumentIDTaken: the id the client chose belongs to another order,
	// of another store or with other content (BR-17, Q7).
	ErrDocumentIDTaken = &kernel.Error{Code: "DOCUMENT_ID_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Mã đơn đã được dùng cho một đơn khác. Hãy tải lại trang rồi thử lại."}
	// ErrVersionConflict: the open order changed since the till read it
	// (UC-17); the till loads it again.
	ErrVersionConflict = &kernel.Error{Code: "VERSION_CONFLICT", Kind: kernel.ErrorKindConflict,
		Message: "Đơn vừa được sửa ở máy khác. Hãy tải lại đơn rồi làm lại."}
	ErrOpenOrderNotFound = &kernel.Error{Code: "OPEN_ORDER_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy đơn đang mở. Có thể đơn đã được thanh toán hoặc xóa."}
	ErrTableNotFound = &kernel.Error{Code: "TABLE_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy bàn."}
	// ErrTableTaken: moving or merging needs the target table free, or a
	// table's open order.
	ErrTableTaken = &kernel.Error{Code: "TABLE_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Bàn này đang có đơn."}
	// ErrTableBusy: a table with an open order is not archived (Q10).
	ErrTableBusy = &kernel.Error{Code: "TABLE_BUSY", Kind: kernel.ErrorKindConflict,
		Message: "Bàn đang có đơn mở, chưa ngưng dùng được."}
	ErrNoTables = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không bán theo bàn."}
	// ErrOpenOrdersPending: a store with open orders is not suspended or
	// closed (UC-08, M7 plan Q12).
	ErrOpenOrdersPending = &kernel.Error{Code: "OPEN_ORDERS_PENDING", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng còn đơn mở theo bàn. Hãy thanh toán hoặc xóa các đơn đó trước."}
	// ErrOrderOverflow guards sums that would leave int64; no real shop gets
	// near it, so it means bad input.
	ErrOrderOverflow = &kernel.Error{Code: "ORDER_OVERFLOW", Kind: kernel.ErrorKindInvalid,
		Message: "Số lượng hoặc số tiền quá lớn."}
)
