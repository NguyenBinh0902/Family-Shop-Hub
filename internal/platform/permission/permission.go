// Package permission decides what a role may do. The matrix is the one in
// docs/roles-permissions.md; a test compares the two cell by cell.
//
// It answers only the role question. Whether the store has the capability or
// is ACTIVE is checked separately, through setup.
package permission

import (
	"github.com/google/uuid"

	"familyshop-hub/internal/platform/tenant"
)

// Permission is a permission code such as "member.manage".
type Permission string

// Permissions, in the order of docs/roles-permissions.md.
const (
	StoreManage              Permission = "store.manage"
	EntityManage             Permission = "entity.manage"
	MemberManage             Permission = "member.manage"
	ReportHousehold          Permission = "report.household"
	ReportStore              Permission = "report.store"
	CostView                 Permission = "cost.view"
	CatalogManage            Permission = "catalog.manage"
	SaleCreate               Permission = "sale.create"
	SaleDiscount             Permission = "sale.discount" // staff: up to the store's cap, checked by sales
	SaleCancel               Permission = "sale.cancel"
	DepositCreate            Permission = "deposit.create"
	DepositCancel            Permission = "deposit.cancel"
	StockReceive             Permission = "stock.receive"
	StockAdjust              Permission = "stock.adjust"
	StockView                Permission = "stock.view"
	CashEntry                Permission = "cash.entry"
	DebtCollect              Permission = "debt.collect"
	CustomerView             Permission = "customer.view"
	CustomerHistoryStore     Permission = "customer.history.store"
	CustomerHistoryHousehold Permission = "customer.history.household"
)

// minRole is the lowest role that holds each permission. The matrix is
// strictly nested (owner ⊇ manager ⊇ staff), so one role per row describes it.
var minRole = map[Permission]tenant.Role{
	StoreManage:              tenant.RoleOwner,
	EntityManage:             tenant.RoleOwner,
	MemberManage:             tenant.RoleOwner,
	ReportHousehold:          tenant.RoleOwner,
	ReportStore:              tenant.RoleManager,
	CostView:                 tenant.RoleManager,
	CatalogManage:            tenant.RoleManager,
	SaleCreate:               tenant.RoleStaff,
	SaleDiscount:             tenant.RoleStaff,
	SaleCancel:               tenant.RoleManager,
	DepositCreate:            tenant.RoleStaff,
	DepositCancel:            tenant.RoleManager,
	StockReceive:             tenant.RoleStaff,
	StockAdjust:              tenant.RoleManager,
	StockView:                tenant.RoleStaff,
	CashEntry:                tenant.RoleManager,
	DebtCollect:              tenant.RoleStaff,
	CustomerView:             tenant.RoleStaff,
	CustomerHistoryStore:     tenant.RoleStaff,
	CustomerHistoryHousehold: tenant.RoleOwner,
}

// Can reports whether scope holds perm. Anything unexpected is denied: an
// unknown permission or role, a scope without household or user, and a store
// role without a store (it would otherwise apply to every store).
func Can(scope tenant.Scope, perm Permission) bool {
	lowest, known := minRole[perm]
	if !known || scope.HouseholdID == uuid.Nil || scope.UserID == uuid.Nil {
		return false
	}
	switch scope.Role {
	case tenant.RoleOwner:
		return true
	case tenant.RoleManager:
		return scope.StoreID != uuid.Nil && lowest != tenant.RoleOwner
	case tenant.RoleStaff:
		return scope.StoreID != uuid.Nil && lowest == tenant.RoleStaff
	default:
		return false
	}
}
