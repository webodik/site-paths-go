// Command bench measures what the package takes of a request, so that
// a site is not made slower by it and a version is not slower than the
// one before.
//
//	cd bench && go run .
//
// It is a module of its own, which measures the package beside it by
// what the package gives a site and by nothing inside it, so that a
// copy of this folder beside an earlier version measures that one
// (compare.js).
//
// The site behind the wall does nothing here: the time is the
// package's own. Each case is run in batches of about ten
// milliseconds, and the quickest batch is the time: whatever else the
// machine does makes a batch slower and none quicker. It writes
// nanoseconds for one request.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"time"

	sitepaths "github.com/webodik/site-paths-go"
)

const (
	batch   = 10 * time.Millisecond
	batches = 20
)

// The requests a wall under /admin is asked. Two are written to cost a
// wall the most that an address can: escapes from end to end, and as
// many segments as a path is read to, each a long one.
var asked = []struct{ name, path string }{
	{"outside the part", "/products/42"},
	{"let in", "/admin/reports"},
	{"kept out", "/admin/reports"},
	{"outside, 8 KB of escapes", "/" + strings.Repeat("%41", 2700)},
	{"outside, 64 long segments", strings.Repeat("/abcdefghijklmnopqrstuvwxyz012345", 64)},
}

// letGo is an answer that is written nowhere.
type letGo struct{ header http.Header }

func (answer letGo) Header() http.Header     { return answer.header }
func (letGo) Write(body []byte) (int, error) { return len(body), nil }
func (letGo) WriteHeader(int)                {}

// lasted is how long a number of calls take.
func lasted(once func(), times int) time.Duration {
	start := time.Now()
	for range times {
		once()
	}
	return time.Since(start)
}

// measured is the nanoseconds of one call, by the quickest of the
// batches.
func measured(once func()) int64 {
	times := 1
	for lasted(once, times) < batch {
		times *= 2
	}
	quickest := time.Duration(math.MaxInt64)
	for range batches {
		quickest = min(quickest, lasted(once, times))
	}
	return int64(math.Round(float64(quickest.Nanoseconds()) / float64(times)))
}

func main() {
	// How often a request came to the site, which says that a case
	// asked what its name says: only whoever is kept out does not come
	// there.
	reached := 0
	theSite := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ })
	// In the order they are asked, which a map would not keep.
	var cases []string
	for _, one := range asked {
		letIn := one.name == "let in"
		walled := sitepaths.Wall(sitepaths.Options{
			Under: "/admin",
			Allow: func(*http.Request) bool { return letIn },
		})(theSite)
		request := httptest.NewRequest(http.MethodGet, one.path+"?page=2", nil)
		answer := letGo{header: http.Header{}}
		reached = 0
		took := measured(func() { walled.ServeHTTP(answer, request) })
		if (reached == 0) != (one.name == "kept out") {
			fmt.Fprintf(os.Stderr, "%s: the request came to the site %d times\n", one.name, reached)
			os.Exit(1)
		}
		name, _ := json.Marshal("net/http: " + one.name)
		cases = append(cases, fmt.Sprintf("%s: %d", name, took))
	}
	version, _ := json.Marshal("Go " + strings.TrimPrefix(runtime.Version(), "go"))
	fmt.Printf("{\"runtime\": %s, \"cases\": {%s}}\n", version, strings.Join(cases, ", "))
}
