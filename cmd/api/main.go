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
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"familyshop-hub/internal/identity/adapter/argon2"
	identityhttp "familyshop-hub/internal/identity/adapter/http"
	"familyshop-hub/internal/identity/adapter/otplog"
	identitypg "familyshop-hub/internal/identity/adapter/postgres"
	"familyshop-hub/internal/identity/app"
	"familyshop-hub/internal/identity/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/auth"
	"familyshop-hub/internal/platform/config"
	"familyshop-hub/internal/platform/db"
	"familyshop-hub/internal/platform/health"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/httpserver"
	"familyshop-hub/internal/platform/tenant"
	"familyshop-hub/internal/setup/adapter/households"
	setuphttp "familyshop-hub/internal/setup/adapter/http"
	setuppg "familyshop-hub/internal/setup/adapter/postgres"
	setupapp "familyshop-hub/internal/setup/app"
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
	})
	if err != nil {
		return err
	}
	defer api.identity.Wait()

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

// noStores is the store directory until stores exist (M2): every store id is
// unknown, so store roles cannot be granted yet.
type noStores struct{}

func (noStores) Store(context.Context, uuid.UUID, uuid.UUID) (app.Store, error) {
	return app.Store{}, app.ErrNotFound
}

// deps are the parts of the API that tests replace.
type deps struct {
	clock   kernel.Clock
	hasher  app.PasswordHasher
	cookies auth.Cookies
	sender  app.OTPSender // nil disables password reset
	stores  app.StoreDirectory
}

// api is the assembled application.
type api struct {
	handlers server
	identity *app.Service
	authn    gin.HandlerFunc
	tenant   gin.HandlerFunc
	logger   *slog.Logger
}

func newAPI(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, d deps) (*api, error) {
	stores := d.stores
	if stores == nil {
		stores = noStores{}
	}
	identity, err := app.NewService(ctx, app.Deps{
		Tx: db.NewTxRunner(pool, func(tx pgx.Tx) app.Repos {
			return identitypg.NewRepos(tx, d.clock)
		}),
		Hasher: d.hasher,
		Clock:  d.clock,
		Random: rand.Reader,
		Sender: d.sender,
		Logger: logger,
		Stores: stores,
	})
	if err != nil {
		return nil, err
	}
	setup := setupapp.NewService(setupapp.Deps{
		Tx: db.NewTxRunner(pool, func(tx pgx.Tx) setupapp.Repos {
			return setupapp.Repos{
				Entities:   setuppg.NewEntities(tx),
				Households: households.New(app.NewHouseholdGate(identitypg.NewRepos(tx, d.clock))),
				Audit:      audit.NewWriter(tx, d.clock),
			}
		}),
		Clock: d.clock,
	})
	return &api{
		handlers: server{
			healthHandler:   health.NewPostgresHandler(pool, logger),
			identityHandler: identityhttp.NewHandler(identity, d.cookies),
			setupHandler:    setuphttp.NewHandler(setup),
		},
		identity: identity,
		authn:    auth.Middleware(identity, d.cookies, publicRoutes, logger),
		tenant:   tenant.Middleware(identity, logger),
		logger:   logger,
	}, nil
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
}

// An embedded field is named after its type, and every context calls its
// handler Handler, so two of them would collide. Aliases give distinct names.
type (
	healthHandler   = health.Handler
	identityHandler = identityhttp.Handler
	setupHandler    = setuphttp.Handler
)

// Compile-time check: the build fails here if an operation in openapi.yaml
// has no handler yet.
var _ httpapi.StrictServerInterface = server{}
