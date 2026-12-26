package domain

import "familyshop-hub/internal/kernel"

// Business errors.
var (
	// ErrCapabilityMissing: the store keeps no customers.
	ErrCapabilityMissing = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không có chức năng khách hàng."}
	ErrCustomerNotFound = &kernel.Error{Code: "CUSTOMER_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy khách hàng."}
	// ErrPhoneTaken: another customer of the household has the phone
	// (BR-20, M5 plan Q2).
	ErrPhoneTaken = &kernel.Error{Code: "PHONE_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Số điện thoại này đã là của khách khác trong hộ."}
	// ErrOverCollection: more than the customer owes at this store (BR-22).
	ErrOverCollection = &kernel.Error{Code: "BR-22", Kind: kernel.ErrorKindInvalid,
		Message: "Số tiền thu lớn hơn số nợ còn lại tại cửa hàng."}
	// ErrDebtCollected: an order whose debt was partly collected cannot be
	// cancelled (UC-20, M5 plan Q9).
	ErrDebtCollected = &kernel.Error{Code: "DEBT_COLLECTED", Kind: kernel.ErrorKindConflict,
		Message: "Đơn này đã thu nợ một phần nên không hủy được."}
	ErrCollectionNotFound = &kernel.Error{Code: "DEBT_COLLECTION_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy biên nhận thu nợ."}
	// ErrDocumentIDTaken: the id the client chose belongs to another
	// collection, of another store or with other content (BR-17).
	ErrDocumentIDTaken = &kernel.Error{Code: "DOCUMENT_ID_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Mã biên nhận đã được dùng. Hãy tải lại trang rồi thử lại."}
)
