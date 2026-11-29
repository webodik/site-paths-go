# Reporting a way past a wall

A site relies on this package to keep a part of it. If you find a request
that a wall lets through to its part, an answer of a wall's that tells
a route that is there from a name that is not, or anything else here
that puts such a site at risk, report it where nobody else reads it,
and before you tell anybody else:

**[Report a vulnerability](https://github.com/webodik/site-paths-go/security/advisories/new)**,
which is *Report a vulnerability* under this repository's *Security*
tab.

Please open no issue and no pull request for it: both are public.

It helps to say:

- the package and its version, and the framework and the server behind
  it with theirs;
- the request as it is sent, its first line to the letter: more than
  one way past a wall was a matter of how a path was written;
- what was answered, and what you expected.

What is found is mended in a new version of every package it is in,
and is then published as an advisory in the package's repository, with
the versions it is in, so that whoever depends on one of them is told.
The newest version of a package is the one that is mended.

This repository holds the wall for Go. The check, and the walls for
the other languages, are in
[`toller-web`](https://github.com/webodik/toller-web/security/advisories/new),
and what is found in one of them is reported there.
