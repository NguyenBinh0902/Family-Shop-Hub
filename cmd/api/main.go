// Command api runs the FamilyShop Hub HTTP API.
//
// This file is the composition root: the only place that knows how config,
// database, contexts and HTTP fit together. Everything is wired by hand with
// constructors; there is no DI framework and no global state.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cashhttp "familyshop-hub/internal/cashbook/adapter/http"
	cashpg "familyshop-hub/internal/cashbook/adapter/postgres"
	cashsetup "familyshop-hub/internal/cashbook/adapter/setup"
	cashapp "familyshop-hub/internal/cashbook/app"
	cataloghttp "familyshop-hub/internal/catalog/adapter/http"
	cataloginventory "familyshop-hub/internal/catalog/adapter/inventory"
	catalogpg "familyshop-hub/internal/catalog/adapter/postgres"
	catalogsetup "familyshop-hub/internal/catalog/adapter/setup"
	catalogapp "familyshop-hub/internal/catalog/app"
	customercash "familyshop-hub/internal/customer/adapter/cashbook"
	customerhttp "familyshop-hub/internal/customer/adapter/http"
	customerpg "familyshop-hub/internal/customer/adapter/postgres"
	customersales "familyshop-hub/internal/customer/adapter/sales"
	customersetup "familyshop-hub/internal/customer/adapter/setup"
	customerapp "familyshop-hub/internal/customer/app"
	"familyshop-hub/internal/identity/adapter/argon2"
	identityhttp "familyshop-hub/internal/identity/adapter/http"
	"familyshop-hub/internal/identity/adapter/otplog"
	identitypg "familyshop-hub/internal/identity/adapter/postgres"
	identitystores "familyshop-hub/internal/identity/adapter/stores"
	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	inventorycash "familyshop-hub/internal/inventory/adapter/cashbook"
	inventorycatalog "familyshop-hub/internal/inventory/adapter/catalog"
	inventoryhttp "familyshop-hub/internal/inventory/adapter/http"
	inventorypg "familyshop-hub/internal/inventory/adapter/postgres"
	inventorysales "familyshop-hub/internal/inventory/adapter/sales"
	inventorysetup "familyshop-hub/internal/inventory/adapter/setup"
	inventoryapp "familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/config"
	"familyshop-hub/internal/platform/db"
	"familyshop-hub/internal/platform/health"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/httpserver"
	"familyshop-hub/internal/platform/tenant"
	reportinghttp "familyshop-hub/internal/reporting/adapter/http"
	reportingpg "familyshop-hub/internal/reporting/adapter/postgres"
	reportingapp "familyshop-hub/internal/reporting/app"
	salescash "familyshop-hub/internal/sales/adapter/cashbook"
	salescatalog "familyshop-hub/internal/sales/adapter/catalog"
	salescustomer "familyshop-hub/internal/sales/adapter/customer"
	saleshttp "familyshop-hub/internal/sales/adapter/http"
	salesinventory "familyshop-hub/internal/sales/adapter/inventory"
	"familyshop-hub/internal/sales/adapter/invoice"
	salespg "familyshop-hub/internal/sales/adapter/postgres"
	salessetup "familyshop-hub/internal/sales/adapter/setup"
	salesapp "familyshop-hub/internal/sales/app"
	setupcatalog "familyshop-hub/internal/setup/adapter/catalog"
	"familyshop-hub/internal/setup/adapter/households"
	setuphttp "familyshop-hub/internal/setup/adapter/http"
	setuppg "familyshop-hub/internal/setup/adapter/postgres"
	setupsales "familyshop-hub/internal/setup/adapter/sales"
	setupapp "familyshop-hub/internal/setup/app"
	"familyshop-hub/internal/setup/storetypes"
)

func main() {
	// Cancelled on Ctrl+C or SIGTERM (docker stop), which starts the
	// graceful shutdown in httpserver.Run.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.LookupEnv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

// run holds the program so that deferred cleanups (closing the pool) run
// before main calls os.Exit, and so tests could drive it.
func run(ctx context.Context, lookup config.LookupFunc, logOut io.Writer) error {
	cfg, err := config.LoadAPI(lookup)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{Level: cfg.LogLevel}))
	if !cfg.IsDevelopment() {
		gin.SetMode(gin.ReleaseMode)
	}

	// A broken store type file is a developer error: refuse to start rather
	// than serve stores whose capabilities are unknown (store-types.md).
	types, err := storetypes.Load(storetypes.Files)
	if err != nil {
		return err
	}

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	api, err := newAPI(ctx, pool, logger, deps{
		clock:   kernel.SystemClock{},
		hasher:  argon2.New(argon2.DefaultParams, min(runtime.NumCPU(), maxHashes)),
		cookies: auth.Cookies{Secure: cfg.CookieSecure, TTL: domain.SessionTTL},
		sender:  newOTPSender(cfg, logger),
		types:   types,
	})
	if err != nil {
		return err
	}
	defer api.identity.Wait()

	// M7 plan Q13: stores created before option groups existed get their
	// samples once. A failure is logged and the API serves anyway; the
	// next start tries again.
	if n, err := api.setup.SeedOptionGroups(ctx); err != nil {
		logger.ErrorContext(ctx, "seed option groups", "seeded", n, "err", err)
	} else if n > 0 {
		logger.InfoContext(ctx, "seeded option groups", "stores", n)
	}

	srv := httpserver.New(httpserver.Options{
		Addr:     cfg.HTTPAddr,
		Logger:   logger,
		Register: api.routes,
	})
	return srv.Run(ctx, cfg.ShutdownTimeout)
}

// maxHashes bounds concurrent password hashes; each needs 64 MiB.
const maxHashes = 4

// publicRoutes need no session. Everything else does: see auth.Middleware.
var publicRoutes = []string{
	"GET " + httpapi.BaseURL + "/healthz",
	"POST " + httpapi.BaseURL + "/auth/register",
	"POST " + httpapi.BaseURL + "/auth/login",
	"GET " + httpapi.BaseURL + "/auth/config",
	"POST " + httpapi.BaseURL + "/auth/password-reset/request",
	"POST " + httpapi.BaseURL + "/auth/password-reset/confirm",
	"POST " + httpapi.BaseURL + "/invitations/lookup",
}

// newOTPSender returns nil outside development: no SMS provider has been
// chosen yet (open-questions.md), and writing codes to a production log would
// let anyone reading it take over accounts (UC-02).
func newOTPSender(cfg config.API, logger *slog.Logger) app.OTPSender {
	if !cfg.IsDevelopment() {
		return nil
	}
	return otplog.New(logger)
}

// deps are the parts of the API that tests replace.
type deps struct {
	clock   kernel.Clock
	hasher  app.PasswordHasher
	cookies auth.Cookies
	sender  app.OTPSender // nil disables password reset
	types   setupapp.StoreTypes
	seeder  func(pgx.Tx) setupapp.CatalogSeeder // nil means the real catalog
}

// api is the assembled application.
type api struct {
	handlers server
	identity *app.Service
	setup    *setupapp.Service
	authn    gin.HandlerFunc
	tenant   gin.HandlerFunc
	logger   *slog.Logger
}

func newAPI(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, d deps) (*api, error) {
	b := builders{clock: d.clock, types: d.types, seeder: d.seeder}
	identity, err := app.NewService(ctx, app.Deps{
		Tx:     db.NewTxRunner(pool, b.identity),
		Hasher: d.hasher,
		Clock:  d.clock,
		Random: rand.Reader,
		Sender: d.sender,
		Logger: logger,
	})
	if err != nil {
		return nil, err
	}
	setup := setupapp.NewService(setupapp.Deps{
		Tx:    db.NewTxRunner(pool, b.setup),
		Clock: d.clock,
		Types: d.types,
	})
	catalog := catalogapp.NewService(catalogapp.Deps{
		Tx:    db.NewTxRunner(pool, b.catalog),
		Clock: d.clock,
	})
	inventory := inventoryapp.NewService(inventoryapp.Deps{
		Tx:    db.NewTxRunner(pool, b.inventory),
		Clock: d.clock,
	})
	sales := salesapp.NewService(salesapp.Deps{
		Tx:       db.NewTxRunner(pool, b.sales),
		Clock:    d.clock,
		Invoices: invoice.Noop{},
		Logger:   logger,
	})
	return &api{
		handlers: server{
			healthHandler:    health.NewPostgresHandler(pool, logger),
			identityHandler:  identityhttp.NewHandler(identity, d.cookies),
			setupHandler:     setuphttp.NewHandler(setup),
			catalogHandler:   cataloghttp.NewHandler(catalog),
			inventoryHandler: inventoryhttp.NewHandler(inventory),
			salesHandler:     saleshttp.NewHandler(sales),
			customerHandler: customerhttp.NewHandler(customerapp.NewService(customerapp.Deps{
				Tx: db.NewTxRunner(pool, b.customer), Clock: d.clock,
			})),
			cashbookHandler: cashhttp.NewHandler(cashapp.NewService(cashapp.Deps{
				Tx: db.NewTxRunner(pool, b.cashbook), Clock: d.clock,
			})),
			reportingHandler: reportinghttp.NewHandler(reportingapp.NewService(db.NewTxRunner(pool, b.reporting), d.clock)),
		},
		identity: identity,
		setup:    setup,
		authn:    auth.Middleware(identity, d.cookies, publicRoutes, logger),
		tenant:   tenant.Middleware(identity, logger),
		logger:   logger,
	}, nil
}

// builders build each context's repositories from one transaction. When a
// use case of one context needs another, the port is an adapter over the
// other context's app layer, built from the same tx, so everything commits
// or rolls back together (ADR-0004).
type builders struct {
	clock  kernel.Clock
	types  setupapp.StoreTypes
	seeder func(pgx.Tx) setupapp.CatalogSeeder // tests replace it; nil means the real catalog
}

func (b builders) identity(tx pgx.Tx) app.Repos {
	r := identitypg.NewRepos(tx, b.clock)
	r.Stores = identitystores.New(setupapp.NewStoreReader(b.setup(tx)))
	return r
}

func (b builders) setup(tx pgx.Tx) setupapp.Repos {
	var seeder setupapp.CatalogSeeder = setupcatalog.New(catalogapp.NewSeeder(catalogpg.NewCategories(tx), catalogpg.NewOptionGroups(tx), b.clock))
	if b.seeder != nil {
		seeder = b.seeder(tx)
	}
	return setupapp.Repos{
		Entities: setuppg.NewEntities(tx),
		Stores:   setuppg.NewStores(tx),
		Catalog:  seeder,
		// identity's own repositories, without stores: households need none.
		Households: households.New(app.NewHouseholdGate(identitypg.NewRepos(tx, b.clock))),
		OpenOrders: setupsales.New(salesapp.NewOpenOrderCounter(salespg.NewOpenOrders(tx))),
		Audit:      audit.NewWriter(tx, b.clock),
	}
}

func (b builders) catalog(tx pgx.Tx) catalogapp.Repos {
	return catalogapp.Repos{
		Products:   catalogpg.NewProducts(tx),
		Categories: catalogpg.NewCategories(tx),
		Options:    catalogpg.NewOptionGroups(tx),
		Recipes:    catalogpg.NewRecipes(tx),
		Costs:      cataloginventory.New(inventoryapp.NewStockService(b.inventory(tx), b.clock)),
		Stores:     catalogsetup.New(setupapp.NewStoreInfo(b.setup(tx), b.types)),
		Audit:      audit.NewWriter(tx, b.clock),
	}
}

func (b builders) inventory(tx pgx.Tx) inventoryapp.Repos {
	return inventoryapp.Repos{
		Suppliers: inventorypg.NewSuppliers(tx),
		Receipts:  inventorypg.NewReceipts(tx),
		Counts:    inventorypg.NewStockCounts(tx),
		Stock:     inventorypg.NewStock(tx),
		Serials:   inventorypg.NewSerials(tx),
		Products:  inventorycatalog.New(catalogapp.NewProductInfo(catalogpg.NewProducts(tx), catalogpg.NewCategories(tx), catalogpg.NewOptionGroups(tx), catalogpg.NewRecipes(tx))),
		Stores:    inventorysetup.New(setupapp.NewStoreInfo(b.setup(tx), b.types)),
		Cash:      inventorycash.New(cashapp.NewRecorder(cashpg.NewEntries(tx), b.clock)),
		Sales:     inventorysales.New(salesapp.NewSaleInfo(salespg.NewLabels(tx))),
		Audit:     audit.NewWriter(tx, b.clock),
	}
}

// sales runs inventory's StockService on the order's transaction, so
// taking stock and recording the sale commit together (ADR-0004).
func (b builders) reporting(tx pgx.Tx) reportingapp.Repos {
	return reportingapp.Repos{Sales: reportingpg.NewSales(tx)}
}

// customer reads what a customer bought from sales' orders on the same
// transaction. It builds only sales' order repository, not b.sales: sales
// in turn opens debts through customer (ADR-0004).
func (b builders) customer(tx pgx.Tx) customerapp.Repos {
	setup := b.setup(tx)
	return customerapp.Repos{
		Customers:   customerpg.NewCustomers(tx),
		Receivables: customerpg.NewReceivables(tx),
		Collections: customerpg.NewCollections(tx),
		Cash:        customercash.New(cashapp.NewRecorder(cashpg.NewEntries(tx), b.clock)),
		Stores:      customersetup.New(setupapp.NewStoreInfo(setup, b.types), setupapp.NewStoreReader(setup)),
		Purchases:   customersales.New(salesapp.NewCustomerHistory(salespg.NewOrders(tx))),
		Audit:       audit.NewWriter(tx, b.clock),
	}
}

func (b builders) cashbook(tx pgx.Tx) cashapp.Repos {
	return cashapp.Repos{
		Entries: cashpg.NewEntries(tx),
		Stores:  cashsetup.New(setupapp.NewStoreInfo(b.setup(tx), b.types)),
		Audit:   audit.NewWriter(tx, b.clock),
	}
}

func (b builders) sales(tx pgx.Tx) salesapp.Repos {
	return salesapp.Repos{
		Orders:   salespg.NewOrders(tx),
		Stores:   salessetup.New(setupapp.NewStoreInfo(b.setup(tx), b.types)),
		Products: salescatalog.New(catalogapp.NewProductInfo(catalogpg.NewProducts(tx), catalogpg.NewCategories(tx), catalogpg.NewOptionGroups(tx), catalogpg.NewRecipes(tx))),
		Stock:    salesinventory.New(inventoryapp.NewStockService(b.inventory(tx), b.clock)),
		// Customer's repositories, not b.customer, which reads sales back.
		Customers: salescustomer.New(customerapp.NewLedger(customerpg.NewCustomers(tx), customerpg.NewReceivables(tx), b.clock)),
		Deposits:  salespg.NewDeposits(tx),
		Tables:    salespg.NewTables(tx),
		Open:      salespg.NewOpenOrders(tx),
		Cash:      salescash.New(cashapp.NewRecorder(cashpg.NewEntries(tx), b.clock)),
		Audit:     audit.NewWriter(tx, b.clock),
	}
}

func (a *api) routes(r *gin.Engine) {
	httpapi.Register(r.Group("", a.authn, a.tenant), a.handlers, a.logger)
}

// server implements httpapi.StrictServerInterface by embedding one handler
// per context. Embedding promotes each handler's methods, so together they
// satisfy the single generated interface while each lives in its own package.
// When a milestone adds endpoints, its handler is added here.
type server struct {
	*healthHandler
	*identityHandler
	*setupHandler
	*catalogHandler
	*inventoryHandler
	*salesHandler
	*customerHandler
	*cashbookHandler
	*reportingHandler
}

// An embedded field is named after its type, and every context calls its
// handler Handler, so two of them would collide. Aliases give distinct names.
type (
	healthHandler    = health.Handler
	identityHandler  = identityhttp.Handler
	setupHandler     = setuphttp.Handler
	catalogHandler   = cataloghttp.Handler
	inventoryHandler = inventoryhttp.Handler
	salesHandler     = saleshttp.Handler
	customerHandler  = customerhttp.Handler
	cashbookHandler  = cashhttp.Handler
	reportingHandler = reportinghttp.Handler
)

// Compile-time check: the build fails here if an operation in openapi.yaml
// has no handler yet.
var _ httpapi.StrictServerInterface = server{}
