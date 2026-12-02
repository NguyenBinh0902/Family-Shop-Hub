package domain

import "familyshop-hub/internal/kernel"

// Business errors. Codes are unique because kernel.Error matches by code.
var (
	ErrInvalidCredentials = &kernel.Error{Code: "INVALID_CREDENTIALS", Kind: kernel.ErrorKindUnauthenticated,
		Message: "Số điện thoại hoặc mật khẩu không đúng."}
	ErrLoginLocked = &kernel.Error{Code: "NFR-12", Kind: kernel.ErrorKindTooManyRequests,
		Message: "Bạn đã nhập sai quá nhiều lần. Vui lòng thử lại sau 15 phút."}
	ErrPhoneTaken = (&kernel.Error{Code: "PHONE_TAKEN", Kind: kernel.ErrorKindConflict,
		Message: "Số điện thoại đã được đăng ký. Bạn hãy đăng nhập."}).
		WithFields(kernel.FieldError{Field: "phone", Message: "Số điện thoại đã được đăng ký"})

	ErrOTPInvalid = &kernel.Error{Code: "OTP_INVALID", Kind: kernel.ErrorKindInvalid,
		Message: "Mã xác nhận không đúng hoặc đã hết hạn."}
	ErrTooManyOTPRequests = &kernel.Error{Code: "OTP_LIMIT", Kind: kernel.ErrorKindTooManyRequests,
		Message: "Bạn đã yêu cầu mã quá nhiều lần. Vui lòng thử lại sau 1 giờ."}

	ErrPasswordResetUnavailable = &kernel.Error{Code: "PASSWORD_RESET_UNAVAILABLE", Kind: kernel.ErrorKindUnavailable,
		Message: "Chức năng quên mật khẩu chưa sẵn sàng."}

	ErrMemberLimit = &kernel.Error{Code: "BR-27", Kind: kernel.ErrorKindConflict,
		Message: "Hộ đã đủ số thành viên tối đa."}
	ErrLastOwner = &kernel.Error{Code: "BR-36", Kind: kernel.ErrorKindConflict,
		Message: "Hộ phải còn ít nhất một Chủ hộ."}
	ErrHouseholdSuspended = &kernel.Error{Code: "HOUSEHOLD_SUSPENDED", Kind: kernel.ErrorKindForbidden,
		Message: "Hộ đang tạm ngưng, chỉ xem được dữ liệu."}

	ErrAlreadyMember = &kernel.Error{Code: "ALREADY_MEMBER", Kind: kernel.ErrorKindConflict,
		Message: "Bạn đã là thành viên."}
	ErrHasRoleAtStore = &kernel.Error{Code: "HAS_ROLE_AT_STORE", Kind: kernel.ErrorKindConflict,
		Message: "Người này đã có vai trò khác ở cửa hàng. Hãy thu hồi vai trò cũ trước."}
	ErrMembershipRevoked = &kernel.Error{Code: "MEMBERSHIP_REVOKED", Kind: kernel.ErrorKindConflict,
		Message: "Vai trò này đã được thu hồi."}

	ErrInvitationNotFound = &kernel.Error{Code: "INVITATION_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Link mời không hợp lệ."}
	ErrMemberNotFound = &kernel.Error{Code: "MEMBER_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy thành viên này trong hộ."}
	ErrStoreNotFound = (&kernel.Error{Code: "STORE_NOT_FOUND", Kind: kernel.ErrorKindInvalid,
		Message: "Cửa hàng không tồn tại."}).WithFields(kernel.FieldError{Field: "storeId", Message: "Cửa hàng không tồn tại"})
	ErrStoreClosed = &kernel.Error{Code: "STORE_CLOSED", Kind: kernel.ErrorKindConflict,
		Message: "Cửa hàng đã đóng, không thêm người vào được."}

	ErrInvitationExpired = &kernel.Error{Code: "INVITATION_EXPIRED", Kind: kernel.ErrorKindConflict,
		Message: "Link mời đã hết hạn. Bạn hãy xin link mới."}
	ErrInvitationUsed = &kernel.Error{Code: "INVITATION_USED", Kind: kernel.ErrorKindConflict,
		Message: "Link mời đã được sử dụng. Bạn hãy xin link mới."}
	ErrInvitationRevoked = &kernel.Error{Code: "INVITATION_REVOKED", Kind: kernel.ErrorKindConflict,
		Message: "Link mời đã bị thu hồi. Bạn hãy xin link mới."}
)
