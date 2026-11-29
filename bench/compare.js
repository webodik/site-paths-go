#!/usr/bin/env node
// Says whether a package takes more of a request than its last release
// did, and fails where it does.
//
//   cd js && node ../bench/compare.js --tags 'js-v*' -- node bench/run.js
//
// It is run in a package's folder, with the command that measures the
// package there: one that writes `{"cases": {"<name>": <nanoseconds>}}`.
//
// The last release is the nearest tag of the package's before this
// commit (`--tags`, a pattern), or the commit that is named (`--last`).
// It is checked out beside this one, this folder's `bench` is copied
// into it, so that both are asked the same, and the command is run in
// each, turn about, on this machine and in this hour: a number that was
// written down on another machine says nothing of this one. Of each
// case the quickest run counts, since whatever else the machine does
// makes a run slower and none quicker.
//
// A case is slower where it takes more than `--slower` times what it
// took (1.25 unless said) and more than `--by` nanoseconds beyond it
// (50 unless said): a difference smaller than that is how a build fell
// and nothing a site would find. `--prepare` is a command that is run
// once in the last release's folder before anything is measured, for a
// package whose command needs something installed there.
//
// Both have to be asked the same cases and to give a time for each: a
// case that one of them was not asked, or that took no time, fails. A
// caller who is kept out with less work done would otherwise look like
// one who is answered sooner.
//
// Where no release is before this commit there is nothing to compare:
// the package is measured, and its times are written. With
// `--require-release` that fails instead, for a package that has been
// released: there a tag that was not fetched, or a pattern that fits
// none, would let a version out unmeasured.

import { execFileSync, spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { parseArgs } from "node:util";

const split = process.argv.indexOf("--");
if (split < 0 || split === process.argv.length - 1) {
  console.error("usage: compare.js [--tags <pattern> | --last <commit>] [--require-release] [--rounds 5] [--slower 1.25] [--by 50] [--prepare <command>] -- <the command that measures>");
  process.exit(2);
}
const command = process.argv.slice(split + 1);
const { values: said } = parseArgs({
  args: process.argv.slice(2, split),
  options: {
    tags: { type: "string" },
    last: { type: "string" },
    "require-release": { type: "boolean", default: false },
    rounds: { type: "string", default: "5" },
    slower: { type: "string", default: "1.25" },
    by: { type: "string", default: "50" },
    prepare: { type: "string" },
  },
});
const rounds = Number(said.rounds);
const slower = Number(said.slower);
const by = Number(said.by);

const git = (...asked) => execFileSync("git", asked, { encoding: "utf8" }).trim();

// The commit of the last release, where there is one.
function last_release() {
  if (said.last) return said.last;
  if (!said.tags) return null;
  try {
    return execFileSync("git", ["describe", "--tags", "--abbrev=0", "--match", said.tags, "HEAD^"], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  } catch {
    return null;
  }
}

// Runs the command in a folder, and gives the times it wrote.
function measured(folder) {
  const ran = spawnSync(command[0], command.slice(1), { cwd: folder, encoding: "utf8", stdio: ["ignore", "pipe", "inherit"], maxBuffer: 64 * 1024 * 1024 });
  if (ran.status !== 0) throw new Error(`\`${command.join(" ")}\` failed in ${folder}`);
  // The times are the last line: a tool that builds the command first
  // may have written before it.
  const { cases } = JSON.parse(ran.stdout.trim().split("\n").at(-1));
  const times = Object.entries(cases ?? {});
  if (times.length === 0) throw new Error(`\`${command.join(" ")}\` measured nothing in ${folder}`);
  for (const [name, took] of times) {
    if (!Number.isFinite(took) || took <= 0) throw new Error(`"${name}" took ${JSON.stringify(took)} in ${folder}, which is no time`);
  }
  return cases;
}

// Of each case, the quickest of the runs so far.
function quickest(so_far, ran) {
  for (const [name, took] of Object.entries(ran)) so_far[name] = Math.min(so_far[name] ?? Infinity, took);
}

const microseconds = (nanoseconds) => (nanoseconds / 1000).toFixed(3).padStart(10) + " µs";

const here = process.cwd();
const released = last_release();
const within = git("rev-parse", "--show-prefix");
if (released === null || (within !== "" && git("ls-tree", "--name-only", released, "--", ".") === "")) {
  if (said["require-release"]) {
    console.error(`No release of this package was found before this commit${said.tags ? `, by the tags \`${said.tags}\`` : ""}: nothing was compared. Are the tags fetched?`);
    process.exit(1);
  }
  const now = measured(here);
  console.log("No release of this package is before this commit: there is nothing to compare.\n");
  for (const [name, took] of Object.entries(now)) console.log(`${name.padEnd(44)}${microseconds(took)}`);
  process.exit(0);
}

const checkout = mkdtempSync(join(tmpdir(), "last-release-"));
let failed = false;
try {
  git("worktree", "add", "--detach", checkout, released);
  const there = join(checkout, within);
  // The release is asked what this commit is asked: this folder's
  // benchmark as it would be committed, and nothing that was built.
  rmSync(join(there, "bench"), { recursive: true, force: true });
  for (const file of git("ls-files", "--cached", "--others", "--exclude-standard", "--", "bench").split("\n")) {
    cpSync(join(here, file), join(there, file), { recursive: true });
  }
  if (said.prepare) {
    const prepared = spawnSync(said.prepare, { cwd: there, shell: true, stdio: ["ignore", "inherit", "inherit"] });
    if (prepared.status !== 0) throw new Error(`\`${said.prepare}\` failed in the last release's folder`);
  }

  const before = {};
  const now = {};
  for (let round = 0; round < rounds; round++) {
    // Turn about, and the other first every second time, so that
    // neither is always the one that runs on a machine just woken.
    for (const first of round % 2 === 0 ? [true, false] : [false, true]) {
      if (first) quickest(before, measured(there));
      else quickest(now, measured(here));
    }
  }

  console.log(`Against ${released}, the quickest of ${rounds} runs of each:\n`);
  console.log(`${"".padEnd(44)}${released.slice(0, 13).padStart(13)}${"this commit".padStart(13)}`);
  let unasked = false;
  for (const name of new Set([...Object.keys(before), ...Object.keys(now)])) {
    const took_before = before[name];
    const took = now[name];
    if (took_before === undefined || took === undefined) {
      unasked = true;
      const [the_release, this_commit] = [took_before, took].map((one) => (one === undefined ? "not asked".padStart(13) : microseconds(one)));
      console.log(`${name.padEnd(44)}${the_release}${this_commit}   NOT COMPARED`);
      continue;
    }
    const is_slower = took > took_before * slower && took - took_before > by;
    failed ||= is_slower;
    console.log(`${name.padEnd(44)}${microseconds(took_before)}${microseconds(took)}   ${(took / took_before).toFixed(2)} times${is_slower ? "   SLOWER" : ""}`);
  }
  console.log(failed ? `\nThis commit is slower than ${released}: by more than ${slower} times and ${by} nanoseconds.` : `\nNothing that was compared is slower than in ${released}.`);
  if (unasked) console.log(`A case was asked of one and not of the other, and so was not compared.`);
  failed ||= unasked;
} finally {
  try {
    git("worktree", "remove", "--force", checkout);
  } catch {
    rmSync(checkout, { recursive: true, force: true });
    git("worktree", "prune");
  }
}
process.exit(failed ? 1 : 0);
