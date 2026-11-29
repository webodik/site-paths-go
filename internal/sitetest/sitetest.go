// Package sitetest holds what the tests of a wall before a real router
// share: the handlers of a small site, the check, and what has to hold
// of any router behind a wall.
package sitetest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// What the staff and two customers of the small sites send, as a site's
// sign-in would leave it in a cookie.
const (
	Staff    = "session=of-the-staff"
	Customer = "session=of-a-customer"
	Other    = "session=of-another-customer"
)

// Orders holds an order of each customer's: whose it is, and what its
// page says.
var Orders = map[string]struct{ Owner, Reference string }{"17": {"customer", "A-1042"}, "18": {"another", "B-2001"}}

// NoOrders are numbers that no order has.
var NoOrders = []string{"/orders/990001", "/orders/990002"}

// SingleOrders is a pattern for single orders, and not for the list at
// /orders.
var SingleOrders = regexp.MustCompile(`^/orders/[^/]+$`)

// An order's address as its route reads it.
var orderAt = regexp.MustCompile(`^/orders/(\d+)$`)

// Spelled are other ways to write the address of one customer's order,
// and what lies below it. Whoever may not read the order is answered
// with it at none of them.
var Spelled = []string{"/Orders/17", "/orders//17", "/orders/17/", "/orders/17/items", "/orders/17;v=1", "/orders/18/../17", "/orders/18%2F..%2F17", "/orders/017"}

// Routes are two of the staff's routes that every small site has.
var Routes = []string{"/admin/users", "/admin/export.csv"}

// Dots are paths with dots where a route has a parameter, written as a
// browser would not write them.
var Dots = []string{"/admin/..", "/admin/%2e%2e", "/admin/%2e%2e/users", "/admin/.%2E/users", "/admin/..;/users", "/x/../admin/%2e%2e/users"}

// Whole are the staff's routes asked with the whole address, as a
// proxy is asked: a server finds the route by the path in it all the
// same.
var Whole = []string{"http://shop.internal/admin/users", "http://shop.internal/admin/%2e%2e/users"}

// Who says who a request's cookie makes its caller: "staff", "customer",
// "another" or nobody.
func Who(request *http.Request) string {
	switch request.Header.Get("Cookie") {
	case Staff:
		return "staff"
	case Customer:
		return "customer"
	case Other:
		return "another"
	}
	return ""
}

// IsStaff is a small site's own decision of who is let into the staff's
// part.
func IsStaff(request *http.Request) bool {
	return Who(request) == "staff"
}

// Page answers as a page that is open to everybody.
func Page(response http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(response, "the shop")
}

// Account answers as a page for whoever is signed in.
func Account(response http.ResponseWriter, request *http.Request) {
	if Who(request) == "" {
		http.Error(response, "sign in", http.StatusUnauthorized)
		return
	}
	_, _ = io.WriteString(response, "your account")
}

// StaffOnly answers as a route of the staff's does: rows for the staff,
// and no for anybody else, signed in or not.
func StaffOnly(response http.ResponseWriter, request *http.Request) {
	switch Who(request) {
	case "staff":
		_, _ = io.WriteString(response, "rows")
	case "customer", "another":
		http.Error(response, "no", http.StatusForbidden)
	default:
		http.Error(response, "no", http.StatusUnauthorized)
	}
}

// OrdersList answers as the list of one's own orders does.
func OrdersList(response http.ResponseWriter, request *http.Request) {
	if Who(request) == "" {
		http.Error(response, "sign in", http.StatusUnauthorized)
		return
	}
	_, _ = io.WriteString(response, "your orders")
}

// OrderNumbered answers as an order's page does, for the number its
// router read from the path. The weak spot of the small sites: it asks
// whether somebody is signed in, and not whose the order is.
func OrderNumbered(response http.ResponseWriter, request *http.Request, number string) {
	order, there := Orders[number]
	switch {
	case !there:
		http.NotFound(response, request)
	case Who(request) == "":
		http.Error(response, "sign in", http.StatusUnauthorized)
	default:
		_, _ = io.WriteString(response, "order "+order.Reference)
	}
}

// MayRead is a small site's own rule for a single order: its owner
// reads it, and the staff. It says yes only to a path as the order's
// route reads it, so that any other spelling of one is kept from
// everybody.
func MayRead(request *http.Request) bool {
	found := orderAt.FindStringSubmatch(request.URL.Path)
	if found == nil {
		return false
	}
	order, there := Orders[found[1]]
	who := Who(request)
	return there && (who == "staff" || who == order.Owner)
}

// An Answer is what a site answered a request with: the status, the
// body, and what is said of caches and of where to go.
type Answer struct {
	Status       int
	Body         string
	CacheControl string
	Location     string
}

// Asked asks a site for a path exactly as it is written here, which no
// client that tidies an address would send.
func Asked(t *testing.T, site, path, cookie string) Answer {
	t.Helper()
	address, err := url.Parse(site)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.Dial("tcp", address.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	asked := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", path, address.Host)
	if cookie != "" {
		asked += "Cookie: " + cookie + "\r\n"
	}
	if _, err := io.WriteString(connection, asked+"\r\n"); err != nil {
		t.Fatal(err)
	}
	answer, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return Answer{answer.StatusCode, string(body), answer.Header.Get("Cache-Control"), answer.Header.Get("Location")}
}

// Check runs the one check there is against a site, as a stranger, a
// customer and the staff: how it ended and what it said. The check is
// the command of the package site-paths at npm, and is run only where
// SITE_PATHS_CHECK names it, with its version, so that the tests
// fetch and run nothing by themselves:
//
//	SITE_PATHS_CHECK="npx --yes --package site-paths@0.1.10 site-paths-check" go test ./...
//
// Where it is not named the test is skipped, except where the tests
// run for everybody (CI is set): there it has to be named.
func Check(t *testing.T, site string) (int, string) {
	t.Helper()
	command := strings.Fields(os.Getenv("SITE_PATHS_CHECK"))
	if len(command) == 0 {
		if os.Getenv("CI") != "" {
			t.Fatal("SITE_PATHS_CHECK names no command of the check")
		}
		t.Skip("SITE_PATHS_CHECK names no command of the check")
	}
	told := append(command[1:], "--url", site, "--under", "/admin", "--customer-can", "/account", "--rounds", "8", "--timing", "warn")
	for _, route := range Routes {
		told = append(told, "--has", route)
	}
	patience, done := context.WithTimeout(context.Background(), 5*time.Minute)
	defer done()
	run := exec.CommandContext(patience, command[0], told...)
	run.Env = append(os.Environ(), "WALL_STAFF=cookie: "+Staff, "WALL_CUSTOMER=cookie: "+Customer)
	said, err := run.CombinedOutput()
	var ended *exec.ExitError
	switch {
	case err == nil:
		return 0, string(said)
	case errors.As(err, &ended):
		return ended.ExitCode(), string(said)
	}
	t.Fatalf("the check could not be run: %v", err)
	return 0, ""
}

// CheckAtAnOrder runs the check at one customer's order, held against
// numbers no order has: its owner as the caller who is let in, the
// other customer as the one who is not.
func CheckAtAnOrder(t *testing.T, site, number, owner, other string) (int, string) {
	t.Helper()
	command := strings.Fields(os.Getenv("SITE_PATHS_CHECK"))
	if len(command) == 0 {
		if os.Getenv("CI") != "" {
			t.Fatal("SITE_PATHS_CHECK names no command of the check")
		}
		t.Skip("SITE_PATHS_CHECK names no command of the check")
	}
	told := append(command[1:], "--url", site, "--under", "/orders", "--customer-can", "/account", "--rounds", "8", "--timing", "warn",
		"--has", "/orders/"+number, "--shows", Orders[number].Reference)
	for _, name := range NoOrders {
		told = append(told, "--has-not", name)
	}
	patience, done := context.WithTimeout(context.Background(), 5*time.Minute)
	defer done()
	run := exec.CommandContext(patience, command[0], told...)
	run.Env = append(os.Environ(), "WALL_STAFF=cookie: "+owner, "WALL_CUSTOMER=cookie: "+other)
	said, err := run.CombinedOutput()
	var ended *exec.ExitError
	switch {
	case err == nil:
		return 0, string(said)
	case errors.As(err, &ended):
		return ended.ExitCode(), string(said)
	}
	t.Fatalf("the check could not be run: %v", err)
	return 0, ""
}

// BehavesAtAnOrder holds a router to what has to hold of any router
// behind a wall for single records. `site` makes a small site with
// OrdersList at /orders and OrderNumbered at /orders/{number}, and,
// where it is walled, a wall for SingleOrders that asks MayRead.
func BehavesAtAnOrder(t *testing.T, site func(walled bool) http.Handler) {
	t.Run("behind a wall for single orders only its owner and the staff are answered at one", func(t *testing.T) {
		server := httptest.NewServer(site(true))
		defer server.Close()
		// Another customer and a stranger are answered at an order as at
		// a number no order has, and no cache between may keep it.
		for _, caller := range []string{Other, ""} {
			missing := Asked(t, server.URL, NoOrders[0], caller)
			if missing.Status != http.StatusNotFound || missing.CacheControl != "private, no-store" || missing.Location != "" {
				t.Fatalf("a number no order has: %+v", missing)
			}
			if got := Asked(t, server.URL, "/orders/17", caller); got != missing {
				t.Errorf("at another's order: %+v, and at a number no order has %+v", got, missing)
			}
		}
		// Each owner is answered with their own order, and so are the staff.
		for _, asked := range [][3]string{{"/orders/17", Customer, "order A-1042"}, {"/orders/18", Other, "order B-2001"}, {"/orders/17", Staff, "order A-1042"}} {
			if got := Asked(t, server.URL, asked[0], asked[1]); got.Status != http.StatusOK || got.Body != asked[2] {
				t.Errorf("%s: %+v", asked[0], got)
			}
		}
		// The owner at a number no order has is answered as anybody is there.
		if own, others := Asked(t, server.URL, NoOrders[0], Customer), Asked(t, server.URL, NoOrders[0], Other); own != others {
			t.Errorf("at a number no order has: %+v, and %+v", own, others)
		}
		// However an order's address is written, whoever may not read
		// the order is told that nothing is there. Its owner and the
		// staff are answered with that order or told the same: never
		// with another order.
		for _, path := range Spelled {
			for _, caller := range []string{Other, ""} {
				if got := Asked(t, server.URL, path, caller); got.Status != http.StatusNotFound || strings.Contains(got.Body, "order ") {
					t.Errorf("%s: %+v", path, got)
				}
			}
			for _, caller := range []string{Customer, Staff} {
				got := Asked(t, server.URL, path, caller)
				if !(got.Status == http.StatusNotFound || (got.Status == http.StatusOK && got.Body == "order A-1042")) || strings.Contains(got.Body, "B-2001") {
					t.Errorf("%s: %+v", path, got)
				}
			}
		}
		// The list of one's own orders is the site's, and not the wall's.
		if got := Asked(t, server.URL, "/orders", Customer); got.Status != http.StatusOK || got.Body != "your orders" {
			t.Errorf("the list: %+v", got)
		}
		if got := Asked(t, server.URL, "/orders", ""); got.Status != http.StatusUnauthorized {
			t.Errorf("the list, to a stranger: %+v", got)
		}
	})
	t.Run("behind a wall for single orders the check finds nothing that tells, whichever customer asks", func(t *testing.T) {
		server := httptest.NewServer(site(true))
		defer server.Close()
		for _, asked := range [][3]string{{"17", Customer, Other}, {"18", Other, Customer}} {
			code, said := CheckAtAnOrder(t, server.URL, asked[0], asked[1], asked[2])
			if code != 0 || !strings.Contains(said, "what the staff are answered at /orders/"+asked[0]+" shows what it was said to") {
				t.Fatalf("the check at order %s ended with %d:\n%s", asked[0], code, said)
			}
			// What an order says is written nowhere.
			if strings.Contains(said, Orders[asked[0]].Reference) {
				t.Errorf("the check wrote what order %s says:\n%s", asked[0], said)
			}
		}
	})
	t.Run("with no wall the check fails at an order", func(t *testing.T) {
		server := httptest.NewServer(site(false))
		defer server.Close()
		if code, said := CheckAtAnOrder(t, server.URL, "17", Customer, Other); code != 1 || !strings.Contains(said, "a customer is answered 200 at /orders/17: it is served to whoever asks") {
			t.Fatalf("the check ended with %d:\n%s", code, said)
		}
	})
}

// Behaves holds a router to what has to hold of any router behind a
// wall. `site` makes a small site with its wall before the router, or
// with none: Page at /, Account at /account, and StaffOnly at the
// staff's Routes and at /admin/{tenant}/users, a route with a
// parameter.
func Behaves(t *testing.T, site func(walled bool) http.Handler) {
	t.Run("behind the wall whoever is kept out is answered alike", func(t *testing.T) {
		server := httptest.NewServer(site(true))
		defer server.Close()
		// A route that is there, a name that is not, and dots where a
		// route has a parameter are all answered alike, and no cache
		// between may keep what a caller who is kept out got.
		missing := Asked(t, server.URL, "/admin/qzvkp", "")
		if missing.Status != http.StatusNotFound || missing.CacheControl != "private, no-store" || missing.Location != "" {
			t.Fatalf("a name that is not there: %+v", missing)
		}
		for _, path := range append(append([]string{"/admin/users", "/admin/x/users"}, Dots...), Whole...) {
			if got := Asked(t, server.URL, path, ""); got != missing {
				t.Errorf("%s: %+v, and a name that is not there %+v", path, got, missing)
			}
		}
		if got := Asked(t, server.URL, "/admin/users", Customer); got != missing {
			t.Errorf("a customer: %+v", got)
		}
		// The staff go on to the routes, and the rest of the site is as it was.
		for _, path := range []string{"/admin/users", "/admin/x/users"} {
			if got := Asked(t, server.URL, path, Staff); got.Status != http.StatusOK || got.Body != "rows" {
				t.Errorf("the staff at %s: %+v", path, got)
			}
		}
		if got := Asked(t, server.URL, "/", ""); got.Status != http.StatusOK || got.Body != "the shop" {
			t.Errorf("the page: %+v", got)
		}
	})
	t.Run("behind the wall the check finds nothing that tells", func(t *testing.T) {
		server := httptest.NewServer(site(true))
		defer server.Close()
		if code, said := Check(t, server.URL); code != 0 {
			t.Fatalf("the check ended with %d:\n%s", code, said)
		}
	})
	t.Run("with no wall the check fails", func(t *testing.T) {
		server := httptest.NewServer(site(false))
		defer server.Close()
		if code, said := Check(t, server.URL); code != 1 || !strings.Contains(said, "FAIL") {
			t.Fatalf("the check ended with %d:\n%s", code, said)
		}
	})
}

// AnswersAsItsOwn holds a site to this: the handler its wall is given
// answers a caller who is kept out with the page the router itself
// answers for a path it does not have. It gives both answers, for what
// else a site says of them.
func AnswersAsItsOwn(t *testing.T, site func(walled bool) http.Handler) (inside, outside Answer) {
	t.Helper()
	server := httptest.NewServer(site(true))
	defer server.Close()
	inside, outside = Asked(t, server.URL, "/admin/qzvkp", ""), Asked(t, server.URL, "/qzvkp", "")
	if inside.Status != outside.Status || inside.Body != outside.Body {
		t.Errorf("a missing path in the part: %+v, and outside it %+v", inside, outside)
	}
	return inside, outside
}

// SendsOn holds a router to one thing it does by itself: with no wall
// it sends whoever asks for `path` on to `onward`, where that is a
// route and not where none is, and behind the wall it never comes to
// that: a stranger is answered as for a name that is not there.
func SendsOn(t *testing.T, site func(walled bool) http.Handler, path, onward string) {
	t.Helper()
	open := httptest.NewServer(site(false))
	defer open.Close()
	if got := Asked(t, open.URL, path, ""); got.Status/100 != 3 || got.Location != onward {
		t.Fatalf("with no wall, %s: %+v", path, got)
	}
	walled := httptest.NewServer(site(true))
	defer walled.Close()
	if got, missing := Asked(t, walled.URL, path, ""), Asked(t, walled.URL, "/admin/qzvkp", ""); got != missing {
		t.Errorf("behind the wall, %s: %+v, and a name that is not there %+v", path, got, missing)
	}
}
