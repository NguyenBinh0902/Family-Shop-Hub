package domain

import "familyshop-hub/internal/kernel"

// Business errors.
var (
	ErrCapabilityMissing = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không có chức năng thu chi."}
	ErrEntryNotFound = &kernel.Error{Code: "CASH_ENTRY_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy phiếu thu chi."}
	// ErrNotAdjustable: system entries and adjustments are not adjusted by
	// hand (UC-26, M5 plan Q4).
	ErrNotAdjustable = &kernel.Error{Code: "CASH_ENTRY_NOT_ADJUSTABLE", Kind: kernel.ErrorKindConflict,
		Message: "Chỉ điều chỉnh được phiếu ghi tay gốc."}
	// ErrDocumentIDTaken: the id the client chose belongs to another entry,
	// of another store or with other content (BR-17).
	ErrDocumentIDTaken = &kernel.Error{Code: "DOCUMENT_ID_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Mã phiếu đã được dùng. Hãy tải lại trang rồi thử lại."}
)
