#!/usr/bin/env -S deno run --allow-read --allow-run --allow-env
// tf-resource-coverage — does every mutating client method have an actual
// Terraform resource/data-source calling it, not just client-layer plumbing?
//
// pkg/client having a method only proves the CLI can reach an endpoint — the
// client can carry a method for years with zero Terraform surface on top of it
// (registry retention, org secrets). This reads every func on *Client that
// wraps a newRequest() call out of the github.com/fogpipe/cloud-cli module, and
// cross-references it against every `.client.Method(` call in this repo's
// internal/provider/*.go.
//
// The client is read at the version go.mod pins, so the verdict is a fact
// about this commit: a gap is red on the bump that brings the method in, and
// the same tree reads the same everywhere (scripts/client-module.ts says why
// "latest release" was not that). Whether the pin itself lags the released
// client is asked at release time, not here.
//
// New gaps are failures; existing ones are accepted via a checked-in
// baseline (scripts/tf-resource-coverage-baseline.txt) so this doesn't try to
// retroactively judge every pre-existing intentional CLI-only endpoint
// (auth, imperative actions like rollback/deploy, data-plane object ops).
// Shrink the baseline as real coverage gets built; grow it only for a
// deliberate, reviewed new exclusion, by editing the file and writing the
// reason beside the entry. This script reads that file and never writes it: it
// used to, behind --update-baseline, which regenerated it from the gap list and
// deleted every reason and grouping in it (fogpipe/cloud-workspace#888).
//
// Usage:
//   deno run --allow-read --allow-run --allow-env scripts/tf-resource-coverage.ts

import {
  clientModule,
  clientPackageSource,
  pinnedClientDir,
} from "./client-module.ts";

// The baseline is not written from here (fogpipe/cloud-workspace#888). Refuse
// the flag that used to do it rather than ignoring it: an unknown argument runs
// the ordinary gate and reports green, which reads exactly like a refresh that
// worked and leaves the reasons in the file the caller meant to update.
if (Deno.args.includes("--update-baseline")) {
  console.error(
    "--update-baseline is gone: it regenerated\n" +
      "scripts/tf-resource-coverage-baseline.txt from the gap list and deleted\n" +
      "every reason and grouping recorded in it " +
      "(fogpipe/cloud-workspace#888).\n" +
      "Run without it and edit that file by hand — the entries to add and the\n" +
      "ones that have gone stale are both printed.",
  );
  Deno.exit(2);
}

const root = new URL("../", import.meta.url).pathname;
const baselinePath = root + "scripts/tf-resource-coverage-baseline.txt";

// --- pkg/client: every exported *Client method that reaches an API call ---
// A method reaches one when its own body calls newRequest(), or calls another
// *Client method that does: a shared helper is where the request moved to, not
// a surface of its own, and an unexported one is nothing the provider could
// call. Read per body alone, a method that delegates to such a helper drops
// out of the set and the helper takes its place — a gap nobody can close and a
// baseline entry reported as covered.
function clientMethods(source: string): Set<string> {
  const lines = source.split("\n");
  const direct = new Set<string>();
  const calls = new Map<string, Set<string>>();
  let current: string | null = null;
  for (const line of lines) {
    const fn = line.match(/^func \(c \*Client\) ([A-Za-z0-9_]+)\(/);
    if (fn) {
      current = fn[1];
      calls.set(current, new Set());
      continue;
    }
    // Any other top-level func ends the method before it, so its calls are
    // never counted as that method's.
    if (/^func /.test(line)) {
      current = null;
      continue;
    }
    if (!current) continue;
    if (/\bnewRequest\(/.test(line)) direct.add(current);
    for (const m of line.matchAll(/\bc\.([A-Za-z0-9_]+)\(/g)) {
      calls.get(current)!.add(m[1]);
    }
    if (/^}$/.test(line)) current = null;
  }
  const reaches = new Set(direct);
  for (let grew = true; grew;) {
    grew = false;
    for (const [name, callees] of calls) {
      if (reaches.has(name)) continue;
      if ([...callees].some((callee) => reaches.has(callee))) {
        reaches.add(name);
        grew = true;
      }
    }
  }
  return new Set([...reaches].filter((m) => /^[A-Z]/.test(m)));
}

// --- internal/provider/*.go: every `.client.Method(` call site ---
// A resource calls through its `client` field; the provider data that field
// holds embeds the client, and its own resolvers call it as `.Client.Method(`.
function calledMethods(providerDir: string): Set<string> {
  const called = new Set<string>();
  for (const entry of Deno.readDirSync(providerDir)) {
    if (!entry.isFile || !entry.name.endsWith(".go")) continue;
    if (entry.name.endsWith("_test.go")) continue;
    const src = Deno.readTextFileSync(`${providerDir}/${entry.name}`);
    for (const m of src.matchAll(/\.[cC]lient\.([A-Za-z0-9_]+)\(/g)) {
      called.add(m[1]);
    }
  }
  return called;
}

const client = pinnedClientDir();
const available = clientMethods(clientPackageSource(client.dir));
const called = calledMethods(`${root}internal/provider`);

const uncovered = [...available].filter((m) => !called.has(m)).sort();

const baseline = new Set(
  (() => {
    try {
      return Deno.readTextFileSync(baselinePath).split("\n").map((l) =>
        l.trim()
      ).filter((l) => l && !l.startsWith("#"));
    } catch {
      return [];
    }
  })(),
);

const newGaps = uncovered.filter((m) => !baseline.has(m));
const stale = [...baseline].filter((m) => !uncovered.includes(m)).sort();

console.log(
  `${clientModule} ${client.version}: ${available.size} client methods, ${uncovered.length} uncovered by any TF resource, ${baseline.size} in baseline.\n`,
);

if (newGaps.length) {
  console.log("NEW gaps — a client method with no Terraform resource surface:");
  for (const m of newGaps) console.log(`  ✗ ${m}`);
  console.log(
    "\nEither wire it into a resource/data-source, or if it's intentionally " +
      "CLI/API-only, paste the line(s) above into " +
      "scripts/tf-resource-coverage-baseline.txt,\nin the group it belongs to, " +
      "with the reason beside it.",
  );
} else {
  console.log("no new gaps ✓");
}

if (stale.length) {
  console.log(
    `\n${stale.length} baseline entries are now covered — remove from the baseline:`,
  );
  for (const m of stale) console.log(`  · ${m}`);
}

Deno.exit(newGaps.length || stale.length ? 1 : 0);
