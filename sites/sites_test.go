// Package sites_test puts the wall before the routers that sites are
// written on, each behind a real server and asked by the check. It is a
// module of its own, so that the package itself depends on nothing.
package sites_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/labstack/echo/v5"

	sitepaths "github.com/webodik/site-paths-go"
	"github.com/webodik/site-paths-go/internal/sitetest"
)

var wall = sitepaths.Wall(sitepaths.Options{Under: "/admin", Allow: sitetest.IsStaff})

// Single orders, by the site's rule for whose an order is.
var orders = sitepaths.Wall(sitepaths.Options{Match: sitetest.SingleOrders, Allow: sitetest.MayRead})

// The page of the small site on chi for a path it does not have. It
// says of caches what a wall says.
func nothingHere(response http.ResponseWriter, _ *http.Request) {
	response.Header().Set("Cache-Control", "private, no-store")
	http.Error(response, "nothing here", http.StatusNotFound)
}

// On chi the wall is middleware of the router's, which chi runs before
// it looks a route up. Two of chi's own stand above it here, which
// leave the path they tidied where chi's router reads it first.
// Whoever is kept out is answered with the site's page for a path it
// does not have.
func onChi(walled bool) http.Handler {
	router := chi.NewRouter()
	router.NotFound(nothingHere)
	router.Use(middleware.CleanPath, middleware.StripSlashes)
	if walled {
		router.Use(sitepaths.Wall(sitepaths.Options{Under: "/admin", Allow: sitetest.IsStaff, Missing: router.NotFoundHandler()}))
		router.Use(sitepaths.Wall(sitepaths.Options{Match: sitetest.SingleOrders, Allow: sitetest.MayRead, Missing: router.NotFoundHandler()}))
	}
	router.Get("/", sitetest.Page)
	router.Get("/account", sitetest.Account)
	router.Get("/admin/users", sitetest.StaffOnly)
	router.Get("/admin/export.csv", sitetest.StaffOnly)
	router.Get("/admin/{tenant}/users", sitetest.StaffOnly)
	router.Get("/orders", sitetest.OrdersList)
	router.Get("/orders/{number}", func(response http.ResponseWriter, request *http.Request) {
		sitetest.OrderNumbered(response, request, chi.URLParam(request, "number"))
	})
	return router
}

// Gin answers some requests before any of its own middleware runs, so
// the wall is around the engine.
func onGin(walled bool) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.GET("/", gin.WrapF(sitetest.Page))
	engine.GET("/account", gin.WrapF(sitetest.Account))
	engine.GET("/admin/users", gin.WrapF(sitetest.StaffOnly))
	engine.GET("/admin/export.csv", gin.WrapF(sitetest.StaffOnly))
	engine.GET("/admin/:tenant/users", gin.WrapF(sitetest.StaffOnly))
	engine.GET("/orders", gin.WrapF(sitetest.OrdersList))
	engine.GET("/orders/:number", func(asked *gin.Context) {
		sitetest.OrderNumbered(asked.Writer, asked.Request, asked.Param("number"))
	})
	if !walled {
		return engine
	}
	return orders(wall(engine))
}

// On Echo the wall is around the whole of it as well.
func onEcho(walled bool) http.Handler {
	site := echo.New()
	site.GET("/", echo.WrapHandler(http.HandlerFunc(sitetest.Page)))
	site.GET("/account", echo.WrapHandler(http.HandlerFunc(sitetest.Account)))
	site.GET("/admin/users", echo.WrapHandler(http.HandlerFunc(sitetest.StaffOnly)))
	site.GET("/admin/export.csv", echo.WrapHandler(http.HandlerFunc(sitetest.StaffOnly)))
	site.GET("/admin/:tenant/users", echo.WrapHandler(http.HandlerFunc(sitetest.StaffOnly)))
	site.GET("/orders", echo.WrapHandler(http.HandlerFunc(sitetest.OrdersList)))
	site.GET("/orders/:number", func(asked *echo.Context) error {
		sitetest.OrderNumbered(asked.Response(), asked.Request(), asked.Param("number"))
		return nil
	})
	if !walled {
		return site
	}
	return orders(wall(site))
}

func TestChiBehindAWall(t *testing.T) {
	sitetest.Behaves(t, onChi)
	// The site's page says of caches what the wall says, so nothing in
	// the answer tells that a part is kept.
	if inside, outside := sitetest.AnswersAsItsOwn(t, onChi); inside != outside {
		t.Errorf("a missing path in the part: %+v, and outside it %+v", inside, outside)
	}
	sitetest.BehavesAtAnOrder(t, onChi)
}

func TestGinBehindAWall(t *testing.T) {
	sitetest.Behaves(t, onGin)
	// Gin sends a path with a slash too many on to the route without
	// it, before any middleware of the engine's is run.
	sitetest.SendsOn(t, onGin, "/admin/users/", "/admin/users")
	sitetest.BehavesAtAnOrder(t, onGin)
}

func TestEchoBehindAWall(t *testing.T) {
	sitetest.Behaves(t, onEcho)
	sitetest.BehavesAtAnOrder(t, onEcho)
}
