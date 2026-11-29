# Reporting a security problem

Sites rely on this package to keep part of themselves private. Please report
privately, before telling anyone else, if you find:

- a request that gets past a wall into the part it protects;
- an answer from a wall that tells a real route from a made-up name;
- anything else here that puts such a site at risk.

**[Report a vulnerability](https://github.com/webodik/site-paths-go/security/advisories/new)**
(the *Report a vulnerability* button under this repository's *Security*
tab).

Please do not open an issue or a pull request for it. Both are public.

## What to include

- The package and its version, and the framework and server behind it
  with theirs.
- The request exactly as sent, including its first line character for
  character. More than one way past a wall has come down to how a path
  was written.
- What was answered, and what you expected.

## What happens next

A fix is released as a new version of every package affected. An
advisory is then published in the package's repository, listing the
affected versions, so everyone who depends on one is told. The newest
version of a package is always the fixed one.

The walls for the other languages live in
[`toller-web`](https://github.com/webodik/toller-web/security/advisories/new).
Report a problem in one of them there.
