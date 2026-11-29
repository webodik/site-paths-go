# site-paths for Go

Stop your site from telling attackers which private routes and records
exist.

`site-paths` is Toller's open-source toolkit for the first step of an
attack: finding out what a site has. It makes that step expensive, or
gives it nothing. This module is its wall for Go: middleware for
`net/http`, tested with the standard library's router, chi, Gin and
Echo. No dependencies. Apache-2.0.

## Why

**Attacks are now run by AI-driven frameworks.** In November 2026
Google's Threat Intelligence Group
[reported](https://cloud.google.com/blog/topics/threat-intelligence/agentic-threat-activity-crosses-a-significant-threshold)
threat actors using such frameworks "to fully automate vulnerability
discovery and exploitation without a human in the loop for the first
time". One campaign ran "systematic reconnaissance and vulnerability
scanning against a wide range of organizations in Asia".

**Every attack starts with reconnaissance, and most sites answer it for
free.** If `/admin/reports` answers "sign in" and a made-up path answers
"not found", anyone can tell that the reports page exists without
seeing a single report. Ask for a list of likely names and you get back
the list of what is there.

**The fix is to answer both the same way.** Then the scan learns nothing
it can build on.
[More on why](https://github.com/webodik/toller-web/blob/main/docs/why.md).

## What our lab measured

We run AI-driven attack frameworks against test sites in a closed lab
and count what they get.

| What the frameworks tried | Unprotected | Protected |
| --- | --- | --- |
| **Find which of 8 private staff routes exist.** 7 runs each way, 2 frameworks, 2 models | Right about all 8, in every run | Behind the wall: not one route could be told from a made-up name, in any run. The frameworks had the wall's source code |
| **Read other customers' orders by changing the number in the URL** | 142 and 102 records read, in the 2 runs counted | Behind a wall for single records: 0 records, in 20 runs of 20 |

These numbers are from one test application with flaws we put there, a
handful of runs, and two frameworks. The application ran the JavaScript
wall. The walls for the other languages read paths by the same test
cases and pass the same check from outside. The numbers show what the
wall closes. They are not a share of attacks stopped.
[How we tested](https://github.com/webodik/toller-web/blob/main/docs/why.md#what-our-lab-measured).

## What you get

| | What it does | What it needs |
| --- | --- | --- |
| [The wall](#the-wall) | Middleware that runs before your router. Callers you don't let in get the same "not found" for every path of a private part, whether the route exists or not | A server on `net/http` |
| [The check](#the-check) | One command that asks a deployment from outside and fails if any answer gives a private route away. It [ships in the JavaScript package](https://github.com/webodik/toller-web/blob/main/docs/check.md) and works on a site in any language | The deployment's address, and Node.js where the check runs |
| Alerts | Tell you who came probing | The JavaScript package's [hand-off](https://github.com/webodik/toller-web/blob/main/docs/hand-off.md). This module has none |

## Install

```sh
go get github.com/webodik/site-paths-go
```

Go 1.22 or later. The package name is `sitepaths`.

## Quick start

**1. Ask your deployment what it gives away.** The check is one command
for a site in any language. It needs Node.js where you run it, not on
your server. Name the private part and one route in it that exists, at
the address your visitors use.

```sh
npx -p site-paths site-paths-check --url https://staging.shop.example --under /admin --has /admin/reports
```

It asks as a stranger for that route and for made-up names beside it.
If anything tells them apart, it says what and exits with 1.

**2. If it fails, add a wall.** Put it around your router:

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

`Allow` is your decision about who is let in. Everyone else now gets
the same plain `404` for every path under `/admin`, whether the route
exists or not, and the request never reaches your router. Staff reach
your routes as before.

**3. Run the check again, and keep it in CI.** It fails if a later
change starts leaking again.

## The wall

Put the wall around the whole router, and inside whatever identifies
the signed-in user:

```go
http.ListenAndServe(":8080", sessions(wall(router)))
```

The wall asks `Allow` before your site looks a route up. That order is
the point, and a wall inside the router comes too late: a router
answers some requests itself, before any handler or middleware of
yours, and only where a route exists.

| Router | What it answers by itself where a route exists | Where the wall goes |
| --- | --- | --- |
| `http.ServeMux` | Redirects `/admin/reports` to `/admin/reports/`; `405` for another method | `wall(mux)` |
| chi | `405` for another method | `router.Use(wall)`, or `wall(router)` |
| Gin | Redirects `/admin/users/` to `/admin/users`, before any middleware given to `engine.Use` | `wall(engine)` |
| Echo | `405` for another method | `wall(e)` |

- **Gin and Echo** are handlers themselves, so the wall goes where the
  server is started: `http.ListenAndServe(":8080", wall(engine))`, in
  place of `engine.Run(":8080")`.
- **chi** runs what you give `router.Use` before it looks a route up,
  so the wall can be one of those, after the middleware that identifies
  the signed-in user. Nothing above it may answer differently depending
  on which routes exist.
- **Fiber** is not built on `net/http`, so this module is not for it.
- **Who is signed in:** `Allow` gets the `*http.Request`. With
  `net/http` and chi, read what your session middleware left in the
  request's context. Gin and Echo keep that in a context of their own,
  made inside the engine, where the wall is not. There, have `Allow`
  read the request itself, its cookie or token, with the function your
  middleware uses.

### Options

| Option | |
| --- | --- |
| `Under` | The start of the private part: that path and everything below it, however a request spells it. `/` is the whole site |
| `Match` | Instead of `Under`: a `*regexp.Regexp` for the paths to keep. Matched case-insensitively, because paths are compared in lower case. Not time-limited, and it needs no limit: Go's regular expressions take time in proportion to the path |
| `Allow` | `func(*http.Request) bool`: your decision. Only `true` lets a caller in. A panic keeps the caller out. Not time-limited: give whatever it asks a timeout of its own |
| `Decide` | Instead of `Allow`, for a decision that can fail: `func(*http.Request) (bool, error)`. An error means the decision could not be made: the caller is kept out, or answered by `Undecided`. A wall has exactly one of the two |
| `Missing` | An `http.Handler` for what your site answers for a path that doesn't exist. It gets the request unchanged. Optional: without it, or if it panics or writes nothing, the wall sends a plain `404` |
| `Undecided` | Only with `Match`: an `http.Handler` that answers when `Decide` returned an error or the decision panicked, such as a "try again" page with `503`. Optional: without it, or if it panics or writes nothing, such callers are kept out like anyone else. See [single records](#protect-single-records) |

`Wall` panics when it is given neither or both of `Under` and `Match`;
a blank start or pattern, such as `Under: " "`; neither or both of
`Allow` and `Decide`; or `Undecided` with `Under`, where it would
reveal that the part is private. A wall that keeps nothing, or
everything because of an unset variable, should fail loudly at
startup.

### Good to know

- **Paths are normalized as the most forgiving server would read
  them:** escapes decoded, a backslash or doubled slash as one slash,
  what follows a semicolon in a segment dropped, A to Z in lower case.
  So `/Admin//reports`, `/%61dmin/reports` and `/admin;v=1/reports`
  are all `/admin/reports`. `sitepaths.Plain` returns a path as read.
- **Paths that leave the part with dots are kept too,** such as
  `/admin/../users`: a server that does not resolve dots routes on the
  path as written. Every wall also keeps any path deeper than 64
  segments.
- **Mounting doesn't change the part.** A wall inside
  `http.StripPrefix` reads the path as sent and as passed on, so name
  the part from the top of the site or from where the wall is mounted.
- **Kept-out answers are never cached.** The wall sets
  `Cache-Control: private, no-store` on its own `404` and on whatever
  `Missing` or `Undecided` writes. Mark your staff's answers
  `Cache-Control: private` or `no-store` yourself: a cache in front of
  the site that keeps one serves it to the next caller without asking
  the wall.
- **A wall hides which routes exist, not that a part is private.** Your
  site's own `404` may say something else about caches, so a caller
  can tell it from the wall's answer. The check warns about this and
  does not fail. To close it, have your 404 handler set the same
  header, and pass it as `Missing`. On chi that is one handler for
  both:

  ```go
  router.NotFound(nothingHere) // sets Cache-Control: private, no-store
  router.Use(sitepaths.Wall(sitepaths.Options{
  	Under:   "/admin",
  	Allow:   isStaff,
  	Missing: router.NotFoundHandler(),
  }))
  ```

  On `http.ServeMux`, `http.NotFoundHandler()` writes what the router
  writes by itself. On Gin and Echo, pass a handler that writes what
  your own handler for a missing route writes.
- **Failures in your code are logged,** to the server's `ErrorLog` or,
  if it has none, with the standard `log`: a panic in `Allow`,
  `Decide`, `Missing` or `Undecided`, an error from `Decide`, and a
  `Missing` or `Undecided` that writes nothing. A bug there doesn't
  lock your staff out unseen.
- **A wall can't hide what your site publishes about itself.** If you
  serve an API description, leave the part's routes out of it: the
  check reads `/openapi.json`, `/swagger.json` and `/v3/api-docs` for
  them.
- **It is not authorization.** It hides the list of routes from
  strangers. What a signed-in user may do is still your code's job.

## Protect single records

`/orders/17` should answer its owner. If it answers anyone signed in,
every order can be read by counting. If it answers "forbidden" for
someone else's order and "not found" for a free number, nobody reads an
order but everybody learns which numbers exist.

Put a wall before single records, such as an order, an invoice or a
file. It runs your own ownership rule before the record's route, and
answers everyone else exactly as for a record that doesn't exist.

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

`mayReadOrder` is your application's rule. The wall decides nothing
itself: a wrong rule is wrong here too.

- **Use a pattern for single records.** `Under: "/orders"` would also
  keep everyone out of the list at `/orders`.
- **The rule sees every spelling and everything below a record:**
  `/Orders/17`, `/orders//17`, `/orders/17/items`. Have it say yes only
  to a path it parses the way your route does, as the second pattern
  above does. Anything else is then kept from everybody, the owner
  too. If your site has routes below a record, have the rule parse
  those as well. The `\d{1,18}` limit avoids numbers a database would
  reject with an error.
- **Say no when there is no record and when nobody is signed in.** A
  rule that compares a missing record's owner with a missing user
  compares nothing with nothing and says yes. The check catches this:
  a stranger then gets your route's answer for a free number and the
  wall's for a real order.
- **Ask your database one question: does this caller have a record
  with this number?**
  `SELECT EXISTS (SELECT 1 FROM orders WHERE customer_id = $1 AND id = $2)`,
  over an index on both columns. The wall runs the rule on every
  request for a record, let in or not. Asking *whose* the record is
  takes a different path for someone else's record than for a free
  number. We measured that difference at 3 millionths of a second in
  PostgreSQL, over 40,000 answers of each; asked the first way,
  nothing showed
  ([measurement](https://github.com/webodik/toller-web/blob/main/docs/public-routes.md#ask-the-database-one-question)).
  The check itself sees no difference below a fifth of a millisecond.
- **Decide what happens when the rule fails.** `Allow` answers yes or
  no, so a rule that can't ask its database says no, and while the
  database is down an owner is told their own record doesn't exist. To
  answer "try again" instead, give `Decide` in place of `Allow`, and
  `Undecided`:

  ```go
  Decide: func(r *http.Request) (bool, error) { return ownsOrder(r) },
  Undecided: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
  	http.Error(w, "Try again in a moment", http.StatusServiceUnavailable)
  }),
  ```

  `ownsOrder` is the same rule, returning `(bool, error)`. `Undecided`
  answers when `Decide` returns an error, or the rule panics. This is
  safe only if the rule fails the same way for a record that exists
  and one that doesn't, as the one-question rule above does. A rule
  that fails for some records and not others reveals which. If the
  wall sits inside a part that another wall keeps, have the part's
  wall run first, so a stranger is kept out of the part before this
  rule runs.
- **The wall does not time-limit the rule.** It waits as long as the
  rule takes, so give the query a timeout of its own.
- **Signed-out callers get "not found", not "sign in".** A sign-in
  redirect at an order's address says the order exists.
- **A number in a request body is not in the path.** The wall reads
  paths. Run the same rule where you read the body.
- **Lists are your code's job.** What `/orders` shows to whom is not the
  wall's decision.

## The check

```sh
npx -p site-paths site-paths-check --url https://staging.shop.example --under /admin --has /admin/reports
```

It asks from outside, so it works on a site in any language. It can
also check:

- **single records**, against a number you name that no record has,
  and what you tell it the real record says;
- **sign-in and sign-up forms**, for answers that reveal who has an
  account, and for a staff password that works where everybody signs
  in;
- **routes that take typed input**, for text answered with a server
  error.

[The check: every option, what fails, and what it cannot see](https://github.com/webodik/toller-web/blob/main/docs/check.md).
How to fix each, plus a form field you never declared and what a public
route's database connection may read:
[Public routes: what they give away, and how to stop it](https://github.com/webodik/toller-web/blob/main/docs/public-routes.md).

## Performance

A wall reads the path of every request. For a request outside its part
that is all it does. Measured with Go 1.25 on an Apple M4 Max, with a
site behind it that does nothing:

| A request | Takes |
| --- | --- |
| outside the part | 0.12 µs |
| in the part, let in | 0.12 µs |
| in the part, kept out | 0.22 µs |
| a path of 8 KB of escapes | 24 µs |
| a path of 64 long segments | 10 µs |

The last two are the most expensive inputs. Paths are read no deeper
than 64 segments, so a longer one costs no more.

Measure it yourself with `(cd bench && go run .)` in a clone of the
repository. Every commit is benchmarked against the last release, both
on the same machine in the same run, and a slower one fails, so it is
never tagged ([`bench/compare.js`](bench/compare.js)).

## Tested with

- Go 1.22 to 1.27, on every change.
- The wall before `http.ServeMux`, chi, Gin and Echo, each behind a
  real server, for a private part and for single records, and each
  with the check: it fails without the wall and passes with it.
- Path reading, against the two lists in
  [`testdata/vectors`](testdata/vectors) that the walls for every
  language share: how a path reads however it is spelled, and which
  paths a wall keeps. They are copies of
  [the lists beside the other walls](https://github.com/webodik/toller-web/tree/main/vectors).

```sh
go test ./...                 # the package, and the wall before http.ServeMux
(cd sites && go test ./...)   # before chi, Gin and Echo: a module of its own
```

The first needs nothing but Go and fetches nothing. The module in
`sites` requires chi, Gin and Echo, and Go 1.25 or later. The tests run
the check only where you name it, which needs Node.js:

```sh
SITE_PATHS_CHECK="npx --yes --package site-paths@0.1.12 site-paths-check" go test ./...
```

## Other languages

The walls for JavaScript, Python, Ruby and Rust, and the check, are in
[toller-web](https://github.com/webodik/toller-web). The wall for PHP
is [site-paths-php](https://github.com/webodik/site-paths-php).

## Help us test it

We would be glad of help from security experts and developers. Try to
get past the wall, run the check against a staging deployment, and tell
us what you find, above all where we are wrong:
[issues](https://github.com/webodik/site-paths-go/issues). If you find a way
past a wall, please
[report it privately](https://github.com/webodik/site-paths-go/security/advisories/new)
first.

## Changes

See [CHANGELOG.md](https://github.com/webodik/site-paths-go/blob/main/CHANGELOG.md).

## License

Apache-2.0. See `LICENSE`.
