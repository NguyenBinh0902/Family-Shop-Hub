package domain

import (
	"fmt"
	"slices"
	"strings"
)

// Capability is a block of business functionality (store-types.md). Store
// types are configuration; capabilities are code, so the list is fixed here.
// Code asks "does this store have capability X", never "is it type Y".
type Capability string

// MVP capabilities.
const (
	CoreCatalog    Capability = "core.catalog"
	CorePOS        Capability = "core.pos"
	CoreCashbook   Capability = "core.cashbook"
	CoreCustomer   Capability = "core.customer"
	InvQuantity    Capability = "inv.quantity"
	InvSerial      Capability = "inv.serial"
	SerialWarranty Capability = "serial.warranty"
	SerialDeposit  Capability = "serial.deposit"
	FnbOptions     Capability = "fnb.options"
	FnbRecipe      Capability = "fnb.recipe"
	FnbTable       Capability = "fnb.table"
)

type capabilityInfo struct {
	name, description string
	dependsOn         []Capability
}

// capabilities describes every known capability. Names and descriptions use
// everyday Vietnamese because they appear on the store type cards (UC-06).
var capabilities = map[Capability]capabilityInfo{
	CoreCatalog:    {"Danh mục hàng hóa", "Sản phẩm, nhóm hàng, giá bán", nil},
	CorePOS:        {"Bán tại quầy", "Tạo đơn, thu tiền, in hóa đơn", []Capability{CoreCatalog}},
	CoreCashbook:   {"Thu chi", "Ghi các khoản thu, chi ngoài bán hàng", nil},
	CoreCustomer:   {"Khách hàng, công nợ", "Lưu khách quen, bán ghi nợ, thu nợ", []Capability{CorePOS}},
	InvQuantity:    {"Kho theo số lượng", "Nhập hàng, kiểm kê, tính giá vốn", []Capability{CoreCatalog}},
	InvSerial:      {"Kho theo từng chiếc", "Quản lý từng máy theo IMEI hoặc số khung", []Capability{CoreCatalog}},
	SerialWarranty: {"Bảo hành", "Ghi hạn bảo hành, tra theo IMEI", []Capability{InvSerial}},
	SerialDeposit:  {"Đặt cọc", "Nhận cọc giữ hàng, trừ cọc khi bán", []Capability{InvSerial, CoreCustomer}},
	FnbOptions:     {"Tùy chọn món", "Size, topping, mức đường, có cộng giá", []Capability{CorePOS}},
	FnbRecipe:      {"Công thức", "Bán món tự trừ nguyên liệu trong kho", []Capability{InvQuantity, FnbOptions}},
	FnbTable:       {"Gọi món theo bàn", "Mở đơn theo bàn, gộp và tách bàn", []Capability{CorePOS}},
}

// alwaysOn are capabilities every store type must include (store-types.md).
var alwaysOn = []Capability{CoreCatalog, CoreCashbook}

// Known reports whether c is a capability this code implements.
func (c Capability) Known() bool {
	_, ok := capabilities[c]
	return ok
}

// Name returns the display name.
func (c Capability) Name() string { return capabilities[c].name }

// Description returns the everyday description.
func (c Capability) Description() string { return capabilities[c].description }

// CapabilitySet is a validated, sorted set of capabilities.
type CapabilitySet struct{ list []Capability }

// NewCapabilitySet validates codes as written in a store type file: every
// code known, none repeated, every dependency present, the always-on ones
// included. These are configuration errors, reported to the developer.
func NewCapabilitySet(codes []string) (CapabilitySet, error) {
	var problems []string
	set := make(map[Capability]bool, len(codes))
	for _, code := range codes {
		c := Capability(code)
		switch {
		case !c.Known():
			problems = append(problems, fmt.Sprintf("unknown capability %q", code))
		case set[c]:
			problems = append(problems, fmt.Sprintf("capability %q listed twice", code))
		}
		set[c] = true
	}
	for c := range set {
		for _, dep := range capabilities[c].dependsOn {
			if !set[dep] {
				problems = append(problems, fmt.Sprintf("capability %q needs %q", c, dep))
			}
		}
	}
	for _, c := range alwaysOn {
		if !set[c] {
			problems = append(problems, fmt.Sprintf("capability %q is always on and must be listed", c))
		}
	}
	if problems != nil {
		slices.Sort(problems)
		return CapabilitySet{}, fmt.Errorf("capabilities: %s", strings.Join(problems, "; "))
	}
	list := make([]Capability, 0, len(set))
	for c := range set {
		list = append(list, c)
	}
	slices.Sort(list)
	return CapabilitySet{list}, nil
}

// Has reports whether the set contains c.
func (s CapabilitySet) Has(c Capability) bool {
	_, found := slices.BinarySearch(s.list, c)
	return found
}

// All returns the capabilities in a stable order. The slice is a copy.
func (s CapabilitySet) All() []Capability { return slices.Clone(s.list) }
