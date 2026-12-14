package domain

import "familyshop-hub/internal/kernel"

// Business errors.
var (
	ErrInsufficientStock = &kernel.Error{Code: "BR-13", Kind: kernel.ErrorKindConflict,
		Message: "Không đủ tồn kho và cửa hàng không cho bán khi thiếu hàng."}
	// ErrStockChanged: stock moved after the count was opened (UC-14). The
	// fields name the lines and give the current stock, so the user can
	// review them and confirm again.
	ErrStockChanged = &kernel.Error{Code: "STOCK_CHANGED", Kind: kernel.ErrorKindConflict,
		Message: "Tồn kho đã thay đổi từ lúc mở phiếu kiểm kê. Hãy xem lại rồi xác nhận."}
	ErrCapabilityMissing = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không có chức năng kho theo số lượng."}
	ErrReceiptNotFound = &kernel.Error{Code: "RECEIPT_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy phiếu nhập."}
	ErrStockCountNotFound = &kernel.Error{Code: "STOCK_COUNT_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy phiếu kiểm kê."}
	// ErrStockOverflow guards sums that would leave int64; no real shop gets
	// near it, so it means bad input.
	ErrStockOverflow = &kernel.Error{Code: "STOCK_OVERFLOW", Kind: kernel.ErrorKindInvalid,
		Message: "Số lượng hoặc số tiền quá lớn."}
)

// ErrDocumentIDTaken reports that the id the client generated belongs to a
// document it cannot see. With UUID v7 this only happens to a misbehaving
// client.
var ErrDocumentIDTaken = &kernel.Error{Code: "DOCUMENT_ID_TAKEN", Kind: kernel.ErrorKindConflict,
	Message: "Mã chứng từ đã được dùng. Hãy tải lại trang rồi thử lại."}
