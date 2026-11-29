// Package sitepaths keeps a part of a site from whoever the site does
// not let in.
//
// Most sites answer one way for a private route that exists and another
// for one that does not, so anybody can list what a site has by asking.
// A wall asks the site's own decision before a route is looked up, and
// answers every path of the part alike, there or not, for whoever is
// not let in.
//
//	mux := http.NewServeMux()
//	// ... the site's routes ...
//	wall := sitepaths.Wall(sitepaths.Options{
//		Under: "/admin",
//		Allow: func(request *http.Request) bool { return isStaff(request) },
//	})
//	log.Fatal(http.ListenAndServe(":8080", wall(mux)))
//
// The wall goes around the whole router, and inside whatever says who
// is signed in. A router answers some requests itself, before any
// handler of the site's: it sends a path on to the one with a slash, or
// says that a method is not allowed, where a route is there and not
// where none is. A wall inside the router comes after that.
//
// What a wall hides is which routes its part has. That a part is kept
// can be told, by what the answer says of caches if by nothing else.
//
// Whether a deployment keeps its part is asked from outside by the one
// check there is, site-paths-check of the package site-paths at npm,
// which asks a site written in anything.
package sitepaths

import (
	"fmt"
	"log"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Options say which part a wall keeps, who is let in, and what whoever
// is not is answered.
type Options struct {
	// Under is the start of the part, as a visitor asks for it: the
	// path itself and everything below it, however a request spells it.
	Under string
	// Match is a pattern for the paths that are kept, in place of
	// Under, tried on every place a path stands at, in its plain form
	// (see Plain) and in either case.
	Match *regexp.Regexp
	// Allow is the site's own decision: it answers true for a caller
	// who is let in. A panic means that the caller is not, and is
	// written where the server writes what goes wrong. It is not cut
	// short: give what it asks a time of its own to answer in.
	Allow func(*http.Request) bool
	// Missing answers a caller who is kept out, in place of the wall's
	// own bare 404: the site's page for a path it does not have. It is
	// given the request as it came, and is not the site's router: a
	// request that is kept out is never passed on to the site. Where it
	// fails or answers nothing, the bare 404 is answered.
	Missing http.Handler
}

// The answer for a caller who is kept out says that no cache between
// may keep it, whoever made the answer: it would be given to whoever
// asks next, the staff among them.
const keptByNoCache = "private, no-store"

// The wall's own answer for a caller who is kept out.
const nothingThere = "Not Found\n"

// Wall makes the middleware of one wall. It panics where the options
// name no part or two, or no decision: a wall that keeps nothing is not
// one to find out about later.
func Wall(options Options) func(http.Handler) http.Handler {
	if (options.Under == "") == (options.Match == nil) {
		panic("sitepaths: a wall keeps what is under a path, or what fits a pattern")
	}
	// A setting that was read from nowhere names nothing, and would
	// keep the whole of a site.
	if options.Under != "" && strings.TrimSpace(options.Under) == "" {
		panic("sitepaths: the start of a wall's part names nothing: the whole of a site is `/`")
	}
	if options.Match != nil && strings.TrimSpace(options.Match.String()) == "" {
		panic("sitepaths: the pattern of a wall names nothing: the whole of a site is under `/`")
	}
	if options.Allow == nil {
		panic("sitepaths: a wall needs the site's own decision of who is let in")
	}
	var kept part
	if options.Under != "" {
		kept = under(options.Under)
	} else {
		// A path is read in small letters, so a pattern is tried in
		// either case: one with a capital would fit nothing as it is
		// written, and its wall would keep nothing.
		kept = part{pattern: regexp.MustCompile("(?i:" + options.Match.String() + ")")}
	}
	return func(site http.Handler) http.Handler {
		return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			if kept.asked(request) && !allows(options.Allow, request) {
				refuse(options.Missing, response, request)
				return
			}
			site.ServeHTTP(response, request)
		})
	}
}

// A part is the part of a site that a wall keeps: what is under a
// path, or what fits a pattern.
type part struct {
	// The plain form of the start, without the slash it may end with,
	// and with it.
	base, below string
	pattern     *regexp.Regexp
}

// under is the part under a start, however the start is spelled.
func under(start string) part {
	base := strings.TrimSuffix(Plain(start), "/")
	return part{base: base, below: base + "/"}
}

func (kept part) holds(place string) bool {
	if kept.pattern != nil {
		return kept.pattern.MatchString(place)
	}
	return place == kept.base || strings.HasPrefix(place, kept.below)
}

// covers says whether a path that was read is in the part: it stands
// there at some point, or is deeper than a path is read.
func (kept part) covers(one reading) bool {
	if one.deep {
		return true
	}
	for _, place := range one.stood {
		if kept.holds(place) {
			return true
		}
	}
	return false
}

// asked says whether a request asks for the part, in any reading of
// its path: as this handler is passed it, and as it was sent. A handler
// that is mounted below another, as by http.StripPrefix, is passed the
// rest of the path, and its owner may name a part from the top of the
// site or from where it is mounted. So may the path be another than it
// was before something above the wall wrote it anew.
func (kept part) asked(request *http.Request) bool {
	passed := request.URL.EscapedPath()
	if kept.covers(read(passed, false)) {
		return true
	}
	// Mostly the two are one path, and it is read once.
	asSent, has := sent(request)
	return has && asSent != passed && kept.covers(read(asSent, false))
}

// sent is the path of a request as it was sent, where it has one.
func sent(request *http.Request) (string, bool) {
	path, _, _ := strings.Cut(request.RequestURI, "?")
	if strings.HasPrefix(path, "/") {
		return path, true
	}
	// A proxy is asked with the whole address. What is no address, as
	// the `*` of OPTIONS, has no path to read.
	_, after, whole := strings.Cut(path, "://")
	if !whole {
		return "", false
	}
	_, rest, _ := strings.Cut(after, "/")
	return "/" + rest, true
}

// allows asks the site's own decision. Whatever goes wrong in it, the
// caller is not let in, and what went wrong is reported.
func allows(allow func(*http.Request) bool, request *http.Request) (let bool) {
	defer func() {
		if failed := recover(); failed != nil {
			report(request, failed)
			let = false
		}
	}()
	return allow(request)
}

// report writes what went wrong in the owner's code where the server
// writes what goes wrong, as it does for a handler that fails, so that a
// mistake there does not keep the staff out unseen.
func report(request *http.Request, failed any) {
	said := fmt.Sprintf("sitepaths: a wall went on without its owner's code, which failed: %v", failed)
	if server, ok := request.Context().Value(http.ServerContextKey).(*http.Server); ok && server.ErrorLog != nil {
		server.ErrorLog.Print(said)
		return
	}
	log.Print(said)
}

// refuse answers a caller who is kept out: as the site's own handler
// does, where one is given and it answers, and with a bare 404
// otherwise. The request goes to that handler and nowhere else.
func refuse(missing http.Handler, response http.ResponseWriter, request *http.Request) {
	kept := &uncached{ResponseWriter: response}
	header := response.Header()
	if missing != nil {
		before := header.Clone()
		failed := try(missing, kept, request)
		if kept.answered {
			return
		}
		if !failed {
			report(request, "what answers a caller who is kept out answered nothing")
		}
		// What it said of an answer that it did not send is taken back.
		clear(header)
		maps.Copy(header, before)
	}
	header.Set("Content-Type", "text/plain; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(nothingThere)))
	kept.WriteHeader(http.StatusNotFound)
	if request.Method != http.MethodHead {
		_, _ = kept.Write([]byte(nothingThere))
	}
}

// try has the site's own handler answer, and says whether it failed.
// Whatever goes wrong in it is reported, and nothing else comes of it.
func try(missing http.Handler, response http.ResponseWriter, request *http.Request) (failed bool) {
	defer func() {
		if wrong := recover(); wrong != nil {
			report(request, wrong)
			failed = true
		}
	}()
	missing.ServeHTTP(response, request)
	return false
}

// uncached writes an answer that no cache between may keep, whatever
// the answer itself says of caches, and knows whether one was sent.
type uncached struct {
	http.ResponseWriter
	// Whether the answer itself has begun. Hints that are sent before
	// it, with a status below 200, are no answer.
	answered bool
}

func (kept *uncached) WriteHeader(status int) {
	// Said each time something is sent: what answers may have said
	// otherwise since the last.
	kept.Header().Set("Cache-Control", keptByNoCache)
	if status >= 200 || status == http.StatusSwitchingProtocols {
		kept.answered = true
	}
	kept.ResponseWriter.WriteHeader(status)
}

func (kept *uncached) Write(body []byte) (int, error) {
	if !kept.answered {
		kept.WriteHeader(http.StatusOK)
	}
	return kept.ResponseWriter.Write(body)
}

// Flush sends on what is written so far, where the writer behind can.
func (kept *uncached) Flush() {
	if !kept.answered {
		kept.WriteHeader(http.StatusOK)
	}
	if behind, can := kept.ResponseWriter.(http.Flusher); can {
		behind.Flush()
	}
}
