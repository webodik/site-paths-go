package sitepaths_test

import (
	"net/http"
	"testing"

	sitepaths "github.com/webodik/site-paths-go"
	"github.com/webodik/site-paths-go/internal/sitetest"
)

// A small site on the standard library's own router, with the wall
// around all of it. Whoever is kept out is answered as the router
// answers by itself for a path it does not have.
func onServeMux(walled bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", sitetest.Page)
	mux.HandleFunc("GET /account", sitetest.Account)
	mux.HandleFunc("GET /admin/users", sitetest.StaffOnly)
	mux.HandleFunc("GET /admin/export.csv", sitetest.StaffOnly)
	mux.HandleFunc("GET /admin/{tenant}/users", sitetest.StaffOnly)
	mux.HandleFunc("GET /admin/reports/{$}", sitetest.StaffOnly)
	mux.HandleFunc("GET /orders", sitetest.OrdersList)
	mux.HandleFunc("GET /orders/{number}", func(response http.ResponseWriter, request *http.Request) {
		sitetest.OrderNumbered(response, request, request.PathValue("number"))
	})
	if !walled {
		return mux
	}
	// Single orders, by the site's rule for whose an order is.
	orders := sitepaths.Wall(sitepaths.Options{Match: sitetest.SingleOrders, Allow: sitetest.MayRead, Missing: http.NotFoundHandler()})
	return orders(sitepaths.Wall(sitepaths.Options{Under: "/admin", Allow: sitetest.IsStaff, Missing: http.NotFoundHandler()})(mux))
}

func TestTheStandardLibrarysRouterBehindAWall(t *testing.T) {
	sitetest.Behaves(t, onServeMux)
	sitetest.AnswersAsItsOwn(t, onServeMux)
	// The router sends a path on to the one with a slash where that is
	// a route.
	sitetest.SendsOn(t, onServeMux, "/admin/reports", "/admin/reports/")
	sitetest.BehavesAtAnOrder(t, onServeMux)
}
