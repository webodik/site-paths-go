# Contributing

We are glad of help, above all from people who try to get past the
wall. This page says how to report something and how a change gets in.

## Report a bug or ask a question

[Open an issue](https://github.com/webodik/site-paths-go/issues/new/choose).
Tell us the package's version, what you expected, what happened, and
the smallest example that shows it.

Issues are public. Before you paste a request, a log or the check's
output, take out cookies, tokens, `Authorization` headers, real host
names and personal data.

## Report a security problem

Not in an issue and not in a pull request: both are public. If a
request gets past the wall, or an answer tells a real route from a
made-up name, [report it privately](SECURITY.md).

## Send a change

Pull requests are welcome. A small one that does one thing is read
soonest.

- **Add a test that fails without your change.**
- **A change to how the wall reads a path starts in
  [`testdata/vectors`](testdata/vectors).** The walls for every
  language are tested against the same two lists, and we carry a new
  case over to
  [the others](https://github.com/webodik/toller-web/tree/main/vectors).
- **Say why,** if your change adds a dependency or touches the
  workflow. Those are read more closely.

### Run the tests

```sh
test -z "$(gofmt -l .)"
go vet ./...
go test ./...
```

The tests in [`sites`](sites) put the wall in front of chi, Gin and
Echo: run `go vet` and `go test` there too. Tests that ask a running
site from outside also run the check when `SITE_PATHS_CHECK` names it;
[the workflow](.github/workflows/go.yml) shows the command.

### How a pull request gets in

- **The tests run once we approve the run.** A workflow does not start
  by itself for a pull request from outside.
- **We do not merge with the button.** The code here is published from
  the repository we work in, one signed commit at a time. When we take
  your change, we apply it there with you as co-author
  (`Co-authored-by`), it arrives here in the next commit, and we close
  your pull request with a link to that commit. GitHub shows it as
  closed, not merged; your name is on the commit.
