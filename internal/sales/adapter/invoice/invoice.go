// Package invoice implements sales' InvoiceIssuer port. The MVP issues no
// electronic invoice (TAX-04); a provider's adapter replaces Noop later.
package invoice

import (
	"context"

	"familyshop-hub/internal/sales/domain"
)

// Noop issues nothing.
type Noop struct{}

// Issue implements app.InvoiceIssuer.
func (Noop) Issue(context.Context, domain.OrderState) error { return nil }
