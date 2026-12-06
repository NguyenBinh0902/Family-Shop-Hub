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
	ErrStoreClosed = &kernel.Error{Code: "BR-05", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đã đóng, chỉ xem được và không mở lại được."}
	ErrStoreNotSuspended = &kernel.Error{Code: "STORE_NOT_SUSPENDED", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đang hoạt động."}
	ErrAccountInactive = &kernel.Error{Code: "ACCOUNT_INACTIVE", Kind: kernel.ErrorKindConflict,
		Message: "Tài khoản này đã ngưng dùng."}
)
