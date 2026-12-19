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
	ErrDebtNeedsCustomer = &kernel.Error{Code: "BR-19", Kind: kernel.ErrorKindInvalid,
		Message: "Bán nợ phải chọn khách hàng."}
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
	// ErrOrderOverflow guards sums that would leave int64; no real shop gets
	// near it, so it means bad input.
	ErrOrderOverflow = &kernel.Error{Code: "ORDER_OVERFLOW", Kind: kernel.ErrorKindInvalid,
		Message: "Số lượng hoặc số tiền quá lớn."}
)
