package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Color tells stores apart at a glance; one of a fixed palette.
type Color string

// The eight store colors. The frontend maps them to actual colors.
const (
	ColorRed    Color = "red"
	ColorOrange Color = "orange"
	ColorAmber  Color = "amber"
	ColorGreen  Color = "green"
	ColorTeal   Color = "teal"
	ColorBlue   Color = "blue"
	ColorViolet Color = "violet"
	ColorPink   Color = "pink"
)

// Colors lists the palette in display order.
var Colors = []Color{ColorRed, ColorOrange, ColorAmber, ColorGreen, ColorTeal, ColorBlue, ColorViolet, ColorPink}

// StoreStatus is the state of a store. The zero value is invalid.
type StoreStatus int

// Store statuses (domain/setup.md):
//
//	ACTIVE ⇄ SUSPENDED, ACTIVE → CLOSED, SUSPENDED → CLOSED, never back.
const (
	StoreStatusUnknown StoreStatus = iota
	StoreStatusActive
	StoreStatusSuspended
	StoreStatusClosed
)

// CostingWeightedAverage is the only costing method of the MVP (BR-08).
const CostingWeightedAverage = "WEIGHTED_AVERAGE"

// StoreInfo is the validated, editable description of a store.
type StoreInfo struct {
	Name    string
	Address string
	Phone   kernel.Phone // "" when not given
	Color   Color
}

// ParseStoreInfo validates every field and reports all problems at once.
func ParseStoreInfo(name, address, phone, color string) (StoreInfo, error) {
	var f fieldErrors
	info := StoreInfo{
		Name:    f.text("name", name, 1, 120),
		Address: f.text("address", address, 0, 300),
		Color:   Color(color),
	}
	if p := strings.TrimSpace(phone); p != "" {
		var err error
		if info.Phone, err = kernel.ParsePhone(p); err != nil {
			f.add("phone", "Số điện thoại không đúng định dạng")
		}
	}
	valid := false
	for _, c := range Colors {
		valid = valid || c == info.Color
	}
	if !valid {
		f.add("color", "Hãy chọn một màu")
	}
	return info, f.err()
}

// StoreState is the stored form of a Store.
type StoreState struct {
	ID                 uuid.UUID
	HouseholdID        uuid.UUID
	BusinessEntityID   uuid.UUID
	Info               StoreInfo
	TypeCode           string
	TypeVersion        int
	CostingMethod      string
	CostingLockedAt    *time.Time
	AllowNegativeStock bool
	StaffDiscountCap   int // percent, 0–100
	HasTransactions    bool
	Status             StoreStatus
	CreatedAt          time.Time
	UpdatedAt          time.Time
	ClosedAt           *time.Time
}

// Store is a place of business. All transactions belong to one.
type Store struct{ s StoreState }

// NewStore creates an active store of the given type version (BR-03). The
// version is pinned: later versions of the type do not change this store.
// Selling without stock follows the type's default (BR-13).
func NewStore(id, householdID, entityID uuid.UUID, t StoreType, info StoreInfo, now time.Time) (Store, error) {
	if !t.Available {
		return Store{}, ErrStoreTypeUnavailable
	}
	return Store{StoreState{
		ID: id, HouseholdID: householdID, BusinessEntityID: entityID, Info: info,
		TypeCode: t.Code, TypeVersion: t.Version, CostingMethod: CostingWeightedAverage,
		AllowNegativeStock: t.AllowNegativeStock, Status: StoreStatusActive, CreatedAt: now, UpdatedAt: now,
	}}, nil
}

// RestoreStore rebuilds a stored store.
func RestoreStore(s StoreState) Store { return Store{s} }

// State returns the stored form.
func (s *Store) State() StoreState { return s.s }

// CheckWritable rejects any change to a store that is not active: suspended
// and closed stores are read-only (roles-permissions.md, BR-05).
func (s *Store) CheckWritable() error {
	switch s.s.Status {
	case StoreStatusActive:
		return nil
	case StoreStatusSuspended:
		return ErrStoreSuspended
	default:
		return ErrStoreClosed
	}
}

// StoreSettings are what UC-08 lets an owner edit.
type StoreSettings struct {
	Info               StoreInfo
	BusinessEntityID   uuid.UUID
	AllowNegativeStock bool
	StaffDiscountCap   int
}

// Settings returns the current settings, the starting point of an edit.
func (s *Store) Settings() StoreSettings {
	return StoreSettings{
		Info: s.s.Info, BusinessEntityID: s.s.BusinessEntityID,
		AllowNegativeStock: s.s.AllowNegativeStock, StaffDiscountCap: s.s.StaffDiscountCap,
	}
}

// Update applies new settings (UC-08). The business entity cannot change once
// the store has transactions (BR-04). Selling without stock may be turned on
// even for serial stores: serial products are always blocked (BR-13).
// changed is false when nothing differs.
func (s *Store) Update(set StoreSettings, now time.Time) (changed bool, err error) {
	if err := s.CheckWritable(); err != nil {
		return false, err
	}
	if set.StaffDiscountCap < 0 || set.StaffDiscountCap > 100 {
		return false, kernel.NewValidationError(kernel.FieldError{
			Field: "staffDiscountCapPercent", Message: "Mức trần giảm giá từ 0 đến 100%",
		})
	}
	if set.BusinessEntityID != s.s.BusinessEntityID && s.s.HasTransactions {
		return false, ErrEntityLocked
	}
	if set == s.Settings() {
		return false, nil
	}
	s.s.Info, s.s.BusinessEntityID = set.Info, set.BusinessEntityID
	s.s.AllowNegativeStock, s.s.StaffDiscountCap = set.AllowNegativeStock, set.StaffDiscountCap
	s.s.UpdatedAt = now
	return true, nil
}

// Suspend makes an active store read-only for a while.
func (s *Store) Suspend(now time.Time) error {
	if err := s.CheckWritable(); err != nil {
		return err
	}
	s.s.Status, s.s.UpdatedAt = StoreStatusSuspended, now
	return nil
}

// Resume reopens a suspended store. A closed store never reopens (BR-05).
func (s *Store) Resume(now time.Time) error {
	switch s.s.Status {
	case StoreStatusSuspended:
		s.s.Status, s.s.UpdatedAt = StoreStatusActive, now
		return nil
	case StoreStatusActive:
		return ErrStoreNotSuspended
	default:
		return ErrStoreClosed
	}
}

// Close closes the store for good after the owner typed its name again
// (UC-08). Its data stays readable; it no longer counts towards the store
// limit (BR-05, BR-27).
func (s *Store) Close(confirmName string, now time.Time) error {
	if s.s.Status == StoreStatusClosed || s.s.Status == StoreStatusUnknown {
		return ErrStoreClosed
	}
	if strings.TrimSpace(confirmName) != s.s.Info.Name {
		return kernel.NewValidationError(kernel.FieldError{
			Field: "confirmName", Message: "Tên gõ lại không khớp với tên cửa hàng",
		})
	}
	s.s.Status, s.s.ClosedAt, s.s.UpdatedAt = StoreStatusClosed, &now, now
	return nil
}

// CheckCanAddStore applies BR-27: open counts the household's stores that are
// not closed, max comes from its plan. Count while the household is locked.
func CheckCanAddStore(open, maxStores int) error {
	if open >= maxStores {
		return ErrStoreLimit.WithMessage(fmt.Sprintf("Hộ đã có đủ %d cửa hàng đang hoạt động. Đóng bớt cửa hàng để tạo mới.", maxStores))
	}
	return nil
}

// Open reports whether the store counts towards the store limit (BR-27).
func (s *Store) Open() bool { return s.s.Status != StoreStatusClosed }
