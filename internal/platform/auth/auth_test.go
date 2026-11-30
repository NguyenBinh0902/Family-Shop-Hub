package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type rejectAll struct{}

func (rejectAll) Authenticate(context.Context, string) (Principal, error) {
	return Principal{}, ErrUnauthenticated
}

// TestMiddleware_PublicIsPerMethod: making GET public must not open POST on
// the same path.
func TestMiddleware_PublicIsPerMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("", Middleware(rejectAll{}, Cookies{}, []string{"GET /items/:id"}, slog.New(slog.DiscardHandler)))
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	g.GET("/items/:id", ok)
	g.POST("/items/:id", ok)
	for method, want := range map[string]int{"GET": http.StatusOK, "POST": http.StatusUnauthorized} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/items/1", nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", method, rec.Code, want)
		}
	}
}

func TestCookies_Development(t *testing.T) {
	c := Cookies{}.Session("t")
	if c.Name != "session" || c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie = %+v", c)
	}
}
