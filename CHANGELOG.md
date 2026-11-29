# Changes

**v0.1.5.** The README is rewritten: why the package exists, what our
lab measured, and a shorter way from install to a working wall. It now
says exactly when `Wall` panics, and its `Decide` example is
corrected. No code changed.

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
