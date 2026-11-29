# site-paths for Go

Stop your site from telling strangers which private routes exist.

If `/admin/reports` answers "sign in" and a made-up address answers
"not found", anybody can tell that your site has a reports page without
seeing a single report. Asking for a list of names gives the list of
what you have. Scanners do that in the first minutes of an attack, and
what they try next is built on it.
[Why hide whether a route exists?](https://github.com/webodik/toller-web/blob/main/docs/why.md)

This is the wall for Go: in your server, it answers every path of a
private part alike, there or not, for whoever your own code does not
let in. It is a middleware for `net/http`, tested before the standard
library's router, chi, Gin and Echo.

No dependencies. Apache-2.0.

## Install

```sh
go get github.com/webodik/site-paths-go
```

Go 1.22 or later.

## Quick start

**1. Ask your deployment what it gives away.** The check is one command
for a site written in anything, and needs Node.js where it runs, which
is not on your server. Name the private part and one route in it that
exists, at the address your visitors use:

```sh
npx -p site-paths site-paths-check --url https://staging.shop.example --under /admin --has /admin/reports
```

It asks as a stranger for that route and for made-up names beside it.
If anything tells them apart, it says what and ends with 1.
[What the check asks and what it takes](https://github.com/webodik/toller-web/tree/main/js#the-check).

**2. If it fails, put a wall around your router:**

```go
import sitepaths "github.com/webodik/site-paths-go"

mux := http.NewServeMux()
// ... your routes ...

wall := sitepaths.Wall(sitepaths.Options{
	Under: "/admin",
	Allow: func(r *http.Request) bool { return roleOf(r) == "staff" },
})
log.Fatal(http.ListenAndServe(":8080", wall(mux)))
```

`Allow` is your own decision about who is let in. Whoever is not gets
the same plain `404` for every path under `/admin`, so a route that is
there and one that is not look the same, and the request never reaches
your router. Staff go on to your routes as before.

**3. Run the check again, and keep it where your tests run.** It fails
when a later change lets an answer tell again.

## Where the wall goes

Around the whole router, and inside whatever says who is signed in:

```go
http.ListenAndServe(":8080", sessions(wall(router)))
```

A wall asks your function before your site looks a route up. That order
is the point, and a router breaks it from inside: it answers some
requests itself, before any handler or middleware of yours, and only
where a route is there.

| Router | What it answers by itself where a route is there | The wall |
| --- | --- | --- |
| `http.ServeMux` | Sends `/admin/reports` on to `/admin/reports/`; `405` for another method | `wall(mux)` |
| chi | `405` for another method | `router.Use(wall)`, or `wall(router)` |
| Gin | Sends `/admin/users/` on to `/admin/users`, before any middleware given to `engine.Use` | `wall(engine)` |
| Echo | `405` for another method | `wall(e)` |

Gin and Echo are handlers themselves, so the wall goes where the server
is started: `http.ListenAndServe(":8080", wall(engine))`, in place of
`engine.Run(":8080")`.

chi runs what is given to `router.Use` before it looks a route up, so
the wall may be one of those, after the middleware that says who is
signed in. Nothing above it may answer by which routes there are.

**Who is signed in.** `Allow` is given the `*http.Request`. With
`net/http` and chi, read what your session middleware left in the
request's context. Gin and Echo keep that in a context of their own,
which is made inside the engine, where the wall is not: there `Allow`
reads the request itself, its cookie or token, with the function your
middleware reads it with.

Fiber is not built on `net/http`, and this is not for it.

## What it hides, and what it does not

A wall hides which routes its part has. It does not hide that a part is
kept: what a caller who is kept out gets says `Cache-Control: private,
no-store`, so that a cache between does not give it to whoever asks
next, the staff among them, and your site's own `404` may say
otherwise. The check notes that with a warning and does not fail for
it.

If that matters to you, give the wall the handler that makes your
site's page for a missing path, as `Missing`, and have that page say
the same of caches. On chi that is one handler for both:

```go
router.NotFound(nothingHere) // sets Cache-Control: private, no-store
router.Use(sitepaths.Wall(sitepaths.Options{
	Under:   "/admin",
	Allow:   isStaff,
	Missing: router.NotFoundHandler(),
}))
```

On `http.ServeMux`, `http.NotFoundHandler()` writes what the router
writes by itself. On Gin and Echo, give a handler that writes what your
own handler for a missing route writes.

Your answers to the staff are yours to keep from caches, with
`Cache-Control: private` or `no-store`. A cache in front of the site
that keeps one gives it to whoever asks next, and never asks the wall.

## A record that belongs to somebody

A wall can stand before single records as it stands before a part: an
order, an invoice, a file. It runs your application's own rule for who
may read the record, before the record's route. A caller the rule
turns away gets what your site answers for a record it does not have,
so an order that is another's and a number no order has look the same.

```go
// Single orders, and not the list at /orders.
single := regexp.MustCompile(`^/orders/[^/]+$`)
order := regexp.MustCompile(`^/orders/(\d{1,18})$`)

orders := sitepaths.Wall(sitepaths.Options{
	Match: single,
	Allow: func(r *http.Request) bool {
		number := order.FindStringSubmatch(r.URL.Path)
		return number != nil && mayReadOrder(r, number[1])
	},
})
log.Fatal(http.ListenAndServe(":8080", orders(mux)))
```

`mayReadOrder` is the rule your application has for an order, asked
here in one place before every route of one. The wall decides nothing
of its own: a rule that is wrong is wrong here too.

- **The pattern is for single records.** `Under: "/orders"` with this
  rule would keep everybody from the list at `/orders` as well.
- **The rule is asked of every spelling, and of what lies below a
  record.** `/Orders/17`, `/orders//17` and `/orders/17/items` all
  come to it. Have it say yes only to a path it reads as your route
  will, as the second pattern does above: whatever else comes to it
  is then kept from everybody, the order's owner too. A site with routes below a record, such as
  `/orders/17/items`, has the rule read those as well.
  The pattern takes a number of at most eighteen digits:
  a longer one is one that a store refuses with an
  error, at every request.
- **Have the rule say no where there is no record, and where nobody
  is signed in.** A rule that compares the owner of an order that is
  not there with a caller who is not signed in compares nothing with
  nothing, and says yes. The check finds it where the two answers
  differ: a stranger is then answered by your route at a number no
  order has, and by the wall at an order.
- **It asks your store at every request for a record,** let in or not.
  Ask whether this caller has a record of that number, in one question
  over an index of both, and not whose the record is: then an order
  that is another's and a number no order has go the same way through
  the store. Asked whose it is, PostgreSQL answered another's order
  three millionths of a second later, which showed in forty thousand
  answers of each; asked the first way, nothing showed
  ([measured](https://github.com/webodik/toller-web/blob/main/docs/public-routes.md#a-record-that-belongs-to-somebody)).
  The check sees a fifth of a millisecond.
- **A rule that fails is a no, unless you say otherwise.** `Allow`
  answers yes or no, so a rule that cannot ask its store says no, and
  an owner is answered as for a record that is not there while the
  store is down. `Decide`, in its place, may give an error, which says
  that it could not be made, and `Undecided` is your answer for that,
  a page that says to try again:

  ```go
  Decide:    func(request *http.Request) (bool, error) { return mayReadOrder(request) },
  Undecided: http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
  	http.Error(response, "Try again in a moment", http.StatusServiceUnavailable)
  }),
  ```

  It tells nothing of which records there are only where the rule
  fails alike for a record that is there and one that is not, as a
  rule does that asks the store one thing by the caller and the
  number. A rule that fails for some records and not for others says
  by that answer which they are. And where such a wall stands inside
  a part that another wall keeps, have the part's wall asked first, so
  that a stranger is kept out of the part before this rule is asked.
- **Whoever is signed out is answered as for a record that is not
  there,** and is not sent to sign in: an answer that says "sign in"
  at an order's address says that the order is there.
- **A number in a request's body is not in its path.** The wall reads
  paths. Run the same rule where the body is read.
- **A list is your code's.** What `/orders` shows to whom is not the
  wall's to decide.

The check holds a record against a number that no record has, which
you name, and is told what the record says:
[the check, for a record](https://github.com/webodik/toller-web/tree/main/js#the-check).

**What else a route for everybody gives away** is asked by the same
check, of a site in any language: a form that says who has an account,
the staff's password being taken where everybody signs in, and text
that is answered with a fault. What mends each, a field the form does
not declare, and what a public route's connection may read, are in
[What a route for everybody gives away](https://github.com/webodik/toller-web/blob/main/docs/public-routes.md).

## Options

| Option | |
| --- | --- |
| `Under` | The start of the part, as a visitor asks for it: the path itself and everything below it, however a request spells it. `/` is the whole site |
| `Match` | A `*regexp.Regexp` for the paths that are kept, in place of `Under`. It is tried in either case, as a path is read. Go's patterns take time in proportion to the path, so none is cut short |
| `Allow` | `func(*http.Request) bool`: only `true` lets a caller in. A panic in it keeps the caller out, and is written to the server's `ErrorLog`, or with `log` where the server has none, so that a mistake there does not keep your staff out unseen. It is not cut short, so give what it asks a time limit of its own |
| `Missing` | An `http.Handler` that answers a caller who is kept out, in place of the plain `404`. It is given the request as it came. Where it panics or sends nothing, the plain `404` is answered, and what went wrong is written as for `Allow` |
| `Decide` | `func(*http.Request) (bool, error)`, in place of `Allow`, for a decision that may fail: an error says that it could not be made, and is written as a panic in `Allow` is. A wall has one of the two |
| `Undecided` | For a wall with `Match`: an `http.Handler` that answers where the decision could not be had, since `Decide` gave an error or the decision panicked, as a page that says to try again (`503`). Left out, such a caller is kept out as any other. Under a part `Wall` panics: there it would say that the part is kept. Where it panics or sends nothing, the caller is kept out. Whatever answers, no cache may keep it |

`Wall` panics when it is made with no part or two, with a start or a
pattern that names nothing, or with no `Allow`: a wall that keeps
nothing, or everything by a setting that was not made, is not one to
find out about later.

## How a path is read

A wall keeps a path that stands in its part at any point as it is read,
segment by segment, and not only where it ends: `/admin/../users` is
kept by a wall under `/admin`, since a server that does not resolve
dots finds a route by it. Escapes are decoded, a backslash or a doubled
slash is one slash, what follows a semicolon in a segment is left out,
and the letters A to Z are made small. A path of more than 64 segments
is kept by every wall. `sitepaths.Plain` gives a path as it is read.

A wall inside `http.StripPrefix` reads the path as it was sent and as
it is passed on, so its part may be named from the top of the site or
from where it is mounted.

The reading is held to two lists that the walls for every language
share, in [`testdata/vectors`](testdata/vectors): how a path reads
however it is spelled, and which paths a wall keeps. They are copies of
[the lists beside the other walls](https://github.com/webodik/toller-web/tree/main/vectors).

A wall keeps what is asked for, and not what the site publishes of
itself. If yours serves a description of its API, leave the part's
routes out of it: the check reads `/openapi.json`, `/swagger.json` and
`/v3/api-docs` for them.

## What it costs

The wall reads the path of every request, and for a request outside
its part that is all it does. Measured with Go 1.25 on an Apple M4
Max, in millionths of a second, with a site behind that does nothing,
so that the time is the wall's own:

| A request | Takes |
| --- | --- |
| outside the part | 0.12 µs |
| in the part, from a caller who is let in | 0.12 µs |
| in the part, from a caller who is kept out | 0.22 µs |
| with a path of 8 KB of escapes | 24 µs |
| with a path of 64 long segments | 10 µs |

The last two are the addresses that cost a wall the most. It reads no
path further than 64 segments, so a longer one costs no more.

To measure it on your machine, in a copy of this repository:

```sh
(cd bench && go run .)
```

Every commit is measured against the last release, both on the same
machine in the same run, and one that is slower fails, so that none
such is tagged (`bench/compare.js`).

## The other walls, and being told

The walls for JavaScript, Python, Ruby and Rust, and the check, are in
[toller-web](https://github.com/webodik/toller-web); the wall for PHP is
[site-paths-php](https://github.com/webodik/site-paths-php). Being told
who came asking is the JavaScript package's hand-off, and is not here.

## Tests

```sh
go test ./...                 # the package, and the wall before http.ServeMux
(cd sites && go test ./...)   # before chi, Gin and Echo: a module of its own
```

Each router runs behind a real server. That much needs nothing but Go
and fetches nothing. With the check named, each is asked by it as
well, which needs Node.js:

```sh
SITE_PATHS_CHECK="npx --yes --package site-paths@0.1.10 site-paths-check" go test ./...
```

## Changes

**v0.1.4.** A wall with a pattern may be given an answer for a
decision that could not be had (`Undecided`), and a decision may say
that it could not be made (`Decide`, which gives an error): the answer
is given in place of the one that nothing is there, so that the owner
of a record is not told that it is gone while the store is down. It is
kept by no cache. With `Allow` and no `Undecided`, a wall does as it
did. The README says how a rule for a record asks its store, and where
to read what else a route for everybody gives away.

**v0.1.3.** A wall's pattern is tried in either case. A path is read in
small letters, so a pattern with a capital letter in it fitted nothing,
and its wall kept nothing: if a pattern of yours has one, update. A
wall that names its part with `Under` was never so. The README says
how a wall stands before single records, such as an order by its
number, with your application's own rule for who may read one.

**v0.1.2.** The wall takes a little less of a request: a path that is
written as it reads is read where it is, with no copy made of it.
Nothing that the wall keeps or answers has changed.

**v0.1.1.** `Wall` panics when its start or its pattern names nothing,
as `Under: " "` and an empty pattern do. A panic in `Allow` or
`Missing`, and a `Missing` that sends nothing, is written to the
server's `ErrorLog`. A wall reads the segments of a path no further
than the 65th, since it keeps a path deeper than 64 wherever it leads:
a request for a path of 4000 segments took 1.4 ms and 17 MB of memory
to turn away, and takes 28 µs and 23 KB.

## License

Apache-2.0: see `LICENSE`.
