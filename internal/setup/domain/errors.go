package domain

import "familyshop-hub/internal/kernel"

// Business errors. Codes are unique because kernel.Error matches by code.
var (
	ErrEntityHasStores = &kernel.Error{Code: "ENTITY_HAS_STORES", Kind: kernel.ErrorKindConflict,
		Message: "Chủ thể này còn cửa hàng, không xóa được."}
	ErrEntityLocked = &kernel.Error{Code: "BR-04", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đã có giao dịch, không đổi được chủ thể kinh doanh."}
	ErrStoreTypeUnavailable = &kernel.Error{Code: "STORE_TYPE_UNAVAILABLE", Kind: kernel.ErrorKindInvalid,
		Message: "Loại hình này không có hoặc chưa mở."}
	ErrStoreSuspended = &kernel.Error{Code: "STORE_SUSPENDED", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đang tạm ngưng, chỉ xem được. Hãy mở lại trước."}
	// ErrOpenOrdersPending: a store with open orders is not suspended or
	// closed (UC-08, M7 plan Q12); the message says how many.
	ErrOpenOrdersPending = &kernel.Error{Code: "OPEN_ORDERS_PENDING", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng còn đơn mở theo bàn. Hãy thanh toán hoặc xóa các đơn đó trước."}
	ErrStoreClosed = &kernel.Error{Code: "BR-05", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đã đóng, chỉ xem được và không mở lại được."}
	ErrStoreNotSuspended = &kernel.Error{Code: "STORE_NOT_SUSPENDED", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đang hoạt động."}
	ErrEntityNotFound = &kernel.Error{Code: "ENTITY_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy chủ thể kinh doanh."}
	ErrAccountNotFound = &kernel.Error{Code: "ACCOUNT_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy tài khoản."}
	ErrStoreLimit = &kernel.Error{Code: "BR-27", Kind: kernel.ErrorKindConflict,
		Message: "Hộ đã có đủ số cửa hàng tối đa."}
	ErrStoreNotFound = &kernel.Error{Code: "STORE_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy cửa hàng."}
	ErrAccountInactive = &kernel.Error{Code: "ACCOUNT_INACTIVE", Kind: kernel.ErrorKindConflict,
		Message: "Tài khoản này đã ngưng dùng."}
)
