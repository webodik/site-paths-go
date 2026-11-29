package sitepaths

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// site is a small site: it says which path it was asked for.
var site = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
	_, _ = io.WriteString(response, "site "+request.URL.Path)
})

func nobody(*http.Request) bool { return false }

// asked asks a handler as a server would for a path as it is written:
// the status, the headers and the body.
func asked(t *testing.T, handler http.Handler, method, written string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/", nil)
	// A server gives the path decoded, and as it was written beside.
	// What it could not read as an address never reaches a handler from
	// a real server, and is given here as it is.
	if parsed, err := url.ParseRequestURI(written); err == nil {
		request.URL = parsed
	} else {
		request.URL = &url.URL{Path: written}
	}
	request.RequestURI = written
	for at := 0; at+1 < len(headers); at += 2 {
		request.Header.Set(headers[at], headers[at+1])
	}
	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, request)
	return answer
}

func TestWhoeverIsNotLetInIsAnsweredAlikeForEveryPathOfThePart(t *testing.T) {
	var listed wallList
	vectors(t, "wall.json", &listed)
	for _, one := range listed.Parts {
		kept := Wall(Options{Under: one.Under, Allow: nobody})(site)
		for _, path := range one.Kept {
			answer := asked(t, kept, "GET", path)
			if answer.Code != http.StatusNotFound || answer.Body.String() != "Not Found\n" || answer.Header().Get("Cache-Control") != "private, no-store" {
				t.Errorf("%s does not keep %s: %d %q", one.Under, path, answer.Code, answer.Body)
			}
		}
		for _, path := range one.Left {
			if answer := asked(t, kept, "GET", path); answer.Code != http.StatusOK {
				t.Errorf("%s keeps %s", one.Under, path)
			}
		}
	}
}

// quietly keeps what a wall writes of a failure out of what the tests
// write, for as long as a test that makes one fail runs.
func quietly(t *testing.T) {
	before := log.Writer()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(before) })
}

func TestOnlyTrueLetsACallerIn(t *testing.T) {
	quietly(t)
	failing := func(*http.Request) bool { panic("the session store is down") }
	for name, allow := range map[string]func(*http.Request) bool{"true": func(*http.Request) bool { return true }, "false": nobody, "a panic": failing} {
		answer := asked(t, Wall(Options{Under: "/admin", Allow: allow})(site), "GET", "/admin/users")
		if let := answer.Code == http.StatusOK; let != (name == "true") {
			t.Errorf("%s: let in %v", name, let)
		}
	}
	// The decision is given the request, with what the site's sign-in left on it.
	staff := Wall(Options{Under: "/admin", Allow: func(request *http.Request) bool { return request.Header.Get("X-Signed-In-As") == "staff" }})(site)
	if answer := asked(t, staff, "GET", "/admin/users", "X-Signed-In-As", "staff"); answer.Body.String() != "site /admin/users" {
		t.Errorf("the staff: %d %q", answer.Code, answer.Body)
	}
	if answer := asked(t, staff, "GET", "/admin/users", "X-Signed-In-As", "customer"); answer.Code != http.StatusNotFound {
		t.Errorf("a customer: %d", answer.Code)
	}
}

func TestACallerWhoIsKeptOutIsAnsweredByTheSitesOwnHandlerAndTheSiteIsNotAsked(t *testing.T) {
	reached := 0
	counting := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		reached++
		site.ServeHTTP(response, request)
	})
	own := http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "text/html")
		response.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(response, "<h1>no such page</h1>")
	})
	kept := Wall(Options{Under: "/admin", Allow: nobody, Missing: own})(counting)
	there, notThere := asked(t, kept, "GET", "/admin/users?page=2"), asked(t, kept, "GET", "/admin/qzvkp")
	if there.Code != http.StatusNotFound || there.Body.String() != "<h1>no such page</h1>" || there.Header().Get("Content-Type") != "text/html" {
		t.Errorf("a route that is there: %d %q %v", there.Code, there.Body, there.Header())
	}
	if there.Code != notThere.Code || there.Body.String() != notThere.Body.String() {
		t.Errorf("a route that is there and one that is not are answered apart")
	}
	if reached != 0 {
		t.Errorf("the site was asked %d times for a caller who is kept out", reached)
	}
	// A question without a body is answered without one.
	if answer := asked(t, Wall(Options{Under: "/admin", Allow: nobody})(site), "HEAD", "/admin/users"); answer.Code != http.StatusNotFound || answer.Body.Len() != 0 || answer.Header().Get("Content-Length") != "10" {
		t.Errorf("HEAD: %d %q %v", answer.Code, answer.Body, answer.Header())
	}
}

func TestAHandlerMountedBelowAnotherKeepsItsPartHoweverItIsNamed(t *testing.T) {
	// As http.StripPrefix mounts one: it is passed the rest of the path.
	for _, under := range []string{"/staff", "/office/staff"} {
		mounted := http.StripPrefix("/office", Wall(Options{Under: under, Allow: nobody})(site))
		for path, kept := range map[string]bool{"/office/staff/users": true, "/office/staff/%2e%2e/x": true, "/office/about": false} {
			if answer := asked(t, mounted, "GET", path); (answer.Code == http.StatusNotFound) != kept {
				t.Errorf("under %s, %s: %d", under, path, answer.Code)
			}
		}
	}
}

func TestAPathIsReadAsItWasSentAndNoFurther(t *testing.T) {
	kept := Wall(Options{Under: "/admin", Allow: nobody})(site)
	for written, is := range map[string]bool{
		// A proxy is asked with the whole address.
		"http://shop.internal/admin/users": true,
		"http://shop.internal/about":       false,
		// An address inside a path is a part of that path.
		"/go/http://elsewhere.internal/admin/users": false,
		// A percent sign the server has decoded already is no escape:
		// the site finds no route of the part by it.
		"/%2561dmin/users": false,
		// What follows the question mark is no path.
		"/about?next=/admin/users": false,
	} {
		if answer := asked(t, kept, "GET", written); (answer.Code == http.StatusNotFound) != is {
			t.Errorf("%s: %d", written, answer.Code)
		}
	}
	// A request with no path, as OPTIONS * is, goes on to the site.
	if answer := asked(t, kept, "OPTIONS", "*"); answer.Code != http.StatusOK {
		t.Errorf("OPTIONS *: %d", answer.Code)
	}
}

func TestAWallKeepsOnePartAndNeedsADecision(t *testing.T) {
	for name, wrong := range map[string]Options{
		"no part":     {Allow: nobody},
		"two parts":   {Under: "/admin", Match: regexp.MustCompile("x"), Allow: nobody},
		"no decision": {Under: "/admin"},
		// A setting that was read from nowhere names nothing, and would
		// keep the whole of a site.
		"a start that names nothing":   {Under: " ", Allow: nobody},
		"a pattern that names nothing": {Match: regexp.MustCompile(""), Allow: nobody},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("a wall with %s was made", name)
				}
			}()
			Wall(wrong)
		}()
	}
	if answer := asked(t, Wall(Options{Match: regexp.MustCompile(`^/internal/`), Allow: nobody})(site), "GET", "/Internal/ops"); answer.Code != http.StatusNotFound {
		t.Errorf("a pattern: %d", answer.Code)
	}
}

func TestAPatternWithACapitalLetterKeepsWhatItNames(t *testing.T) {
	// A path is read in small letters, so a pattern is tried in either
	// case: one with a capital would fit nothing as it is written, and
	// its wall would keep nothing.
	for _, tried := range [][2]string{
		{`^/Orders/[^/]+$`, "/Orders/17"},
		{`^/Orders/[^/]+$`, "/orders/17"},
		{`^/invoices/INV-[A-Z]{2}\d+$`, "/invoices/INV-AB12"},
	} {
		wall := Wall(Options{Match: regexp.MustCompile(tried[0]), Allow: nobody})(site)
		if answer := asked(t, wall, "GET", tried[1]); answer.Code != http.StatusNotFound || answer.Body.String() != nothingThere {
			t.Errorf("%s at %s: %d", tried[0], tried[1], answer.Code)
		}
		if answer := asked(t, wall, "GET", "/about"); answer.Body.String() == nothingThere {
			t.Errorf("%s keeps a path it does not name", tried[0])
		}
	}
}

func TestWhatACallerWhoIsKeptOutGetsIsA404ThatNoCacheMayKeepHoweverItIsMade(t *testing.T) {
	quietly(t)
	public := func(response http.ResponseWriter) { response.Header().Set("Cache-Control", "public, max-age=60") }
	for name, missing := range map[string]http.Handler{
		"the wall's own": nil,
		"a page that says otherwise of caches": http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			public(response)
			http.Error(response, "nothing here", http.StatusNotFound)
		}),
		"hints sent before the page": http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.Header().Set("Link", "</style.css>; rel=preload; as=style")
			response.WriteHeader(http.StatusEarlyHints)
			public(response)
			http.Error(response, "nothing here", http.StatusNotFound)
		}),
		"a page sent on before it is done": http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			public(response)
			response.WriteHeader(http.StatusNotFound)
			response.(http.Flusher).Flush()
			_, _ = io.WriteString(response, "nothing here")
		}),
		"nothing at all": http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			public(response)
			response.Header().Set("Content-Encoding", "gzip")
		}),
		"a failure before anything is sent": http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			public(response)
			panic("the page could not be made")
		}),
	} {
		server := httptest.NewServer(Wall(Options{Under: "/admin", Allow: nobody, Missing: missing})(site))
		answer, err := http.Get(server.URL + "/admin/users")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		body, _ := io.ReadAll(answer.Body)
		answer.Body.Close()
		server.Close()
		if answer.StatusCode != http.StatusNotFound || answer.Header.Get("Cache-Control") != "private, no-store" || len(body) == 0 || answer.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: %d %q %v", name, answer.StatusCode, body, answer.Header)
		}
	}
}

func TestWhatGoesWrongInTheOwnersCodeKeepsTheCallerOutAndIsWrittenWhereTheServerWrites(t *testing.T) {
	failing := Wall(Options{
		Under:   "/admin",
		Allow:   func(*http.Request) bool { panic("the list of the staff could not be read") },
		Missing: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("the page could not be made") }),
	})(site)
	// Behind a server, where the server writes what goes wrong.
	var written strings.Builder
	server := httptest.NewUnstartedServer(failing)
	server.Config.ErrorLog = log.New(&written, "", 0)
	server.Start()
	answer, err := http.Get(server.URL + "/admin/users")
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	server.Close()
	if answer.StatusCode != http.StatusNotFound {
		t.Errorf("a decision that failed: %d", answer.StatusCode)
	}
	for _, said := range []string{"the list of the staff could not be read", "the page could not be made"} {
		if !strings.Contains(written.String(), said) {
			t.Errorf("not written: %q in %q", said, written.String())
		}
	}
	// An answer that is none is said to be none.
	written.Reset()
	silent := Wall(Options{Under: "/admin", Allow: nobody, Missing: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})})(site)
	server = httptest.NewUnstartedServer(silent)
	server.Config.ErrorLog = log.New(&written, "", 0)
	server.Start()
	if answer, err := http.Get(server.URL + "/admin/users"); err == nil {
		answer.Body.Close()
	}
	server.Close()
	if !strings.Contains(written.String(), "answered nothing") {
		t.Errorf("not written: %q", written.String())
	}
	// With no server to ask, where Go writes what goes wrong.
	written.Reset()
	before := log.Writer()
	log.SetOutput(&written)
	defer log.SetOutput(before)
	if asked(t, failing, "GET", "/admin/users").Code != http.StatusNotFound || !strings.Contains(written.String(), "the list of the staff could not be read") {
		t.Errorf("not written: %q", written.String())
	}
}

func TestWhereTheDecisionCouldNotBeHadAWallWithAPatternGivesItsOwnersOwnAnswerForThat(t *testing.T) {
	var written strings.Builder
	before := log.Writer()
	log.SetOutput(&written)
	defer log.SetOutput(before)
	single := regexp.MustCompile(`^/orders/[^/]+$`)
	tryAgain := http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Cache-Control", "public, max-age=60")
		response.Header().Set("Retry-After", "5")
		response.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(response, "try again in a moment")
	})
	down := func(*http.Request) (bool, error) { return false, io.ErrUnexpectedEOF }
	// A decision that says it could not be made, and one that fails.
	for name, options := range map[string]Options{
		"an error": {Match: single, Decide: down, Undecided: tryAgain},
		"a panic":  {Match: single, Allow: func(*http.Request) bool { panic("the store is down") }, Undecided: tryAgain},
	} {
		answer := asked(t, Wall(options)(site), "GET", "/orders/17")
		got := []string{answer.Result().Status, answer.Body.String(), answer.Header().Get("Cache-Control"), answer.Header().Get("Retry-After")}
		if strings.Join(got, "|") != "503 Service Unavailable|try again in a moment|private, no-store|5" {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, said := range []string{"unexpected EOF", "the store is down"} {
		if !strings.Contains(written.String(), said) {
			t.Errorf("not written: %q in %q", said, written.String())
		}
	}
	// One that was made: yes, and no, which is as for an order that is
	// not there.
	owner := func(request *http.Request) (bool, error) {
		return request.Header.Get("X-Signed-In-As") == "its owner", nil
	}
	decided := Wall(Options{Match: single, Decide: owner, Undecided: tryAgain})(site)
	if got := asked(t, decided, "GET", "/orders/17", "X-Signed-In-As", "its owner").Body.String(); got != "site /orders/17" {
		t.Errorf("let in: %q", got)
	}
	if got := asked(t, decided, "GET", "/orders/17").Code; got != http.StatusNotFound {
		t.Errorf("not let in: %d", got)
	}
	// With no answer for it, a decision that could not be made keeps
	// the caller out, as ever.
	if got := asked(t, Wall(Options{Match: single, Decide: down})(site), "GET", "/orders/17").Code; got != http.StatusNotFound {
		t.Errorf("with no answer for it: %d", got)
	}
	// Where that answer fails or is none, the caller is kept out.
	for name, broken := range map[string]http.Handler{
		"fails":   http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("no page for it") }),
		"nothing": http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	} {
		answer := asked(t, Wall(Options{Match: single, Decide: down, Undecided: broken})(site), "GET", "/orders/17")
		if answer.Code != http.StatusNotFound || answer.Header().Get("Cache-Control") != "private, no-store" || answer.Body.String() != "Not Found\n" {
			t.Errorf("an answer that %s: %d %q %q", name, answer.Code, answer.Header().Get("Cache-Control"), answer.Body.String())
		}
	}
	// It is for a wall with a pattern: under a part it would say that
	// the part is kept. And a wall has one decision.
	for name, options := range map[string]Options{
		"under a part":  {Under: "/admin", Allow: nobody, Undecided: tryAgain},
		"two decisions": {Match: single, Allow: nobody, Decide: down},
		"no decision":   {Match: single},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: a wall was made", name)
				}
			}()
			Wall(options)
		}()
	}
}
