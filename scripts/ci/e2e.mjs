import { readFileSync, writeFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const exclude = "@readability|volumes[.]spec[.]ts";

export function plan(tests, weights, count) {
  const groups = Array.from({ length: count }, () => ({ files: [], ids: [], ms: 0 }));
  const files = Map.groupBy(tests, (test) => test.file);
  const time = (file) => weights[file] ?? 10000;
  for (const file of [...files.keys()].sort((a, b) => time(b) - time(a) || a.localeCompare(b, "en"))) {
    const group = groups.reduce((a, b) => (a.ms <= b.ms ? a : b));
    group.files.push(file);
    group.ids.push(...files.get(file).map((test) => test.id));
    group.ms += time(file);
  }
  verify(
    tests.map((t) => t.id),
    groups.map((g) => g.ids),
  );
  return groups;
}

export function verify(expected, groups) {
  const seen = new Set(groups.flat());
  if (
    !expected.length ||
    groups.some((g) => !g.length) ||
    seen.size !== groups.flat().length ||
    expected.length !== seen.size ||
    expected.some((id) => !seen.has(id)) ||
    new Set(expected).size !== expected.length
  )
    throw Error("Prove mancanti, duplicate o gruppo vuoto");
}

function playwright(args) {
  const result = spawnSync("pnpm", ["exec", "playwright", "test", "--grep-invert", exclude, ...args], {
    stdio: "inherit",
  });
  if (result.status !== 0) process.exit(result.status ?? 1);
}

function prepare() {
  playwright(["--list", "--reporter=./e2e/metrics.ts"]);
  const tests = JSON.parse(readFileSync("test-results/catalog.json"));
  let weights;
  try {
    weights = JSON.parse(readFileSync(new URL("./e2e-times.json", import.meta.url)));
    if (!Object.values(weights).every((v) => Number.isFinite(v) && v >= 0)) throw Error();
  } catch {
    console.warn("Storico non disponibile, uso la suddivisione ordinaria");
  }
  const groups = weights && Object.keys(weights).length ? plan(tests, weights, 8) : null;
  writeFileSync("test-results/plan.json", JSON.stringify({ groups, ids: tests.map((t) => t.id) }));
}

export function filters(files) {
  return files.map((file) => "/" + file.replace(/[.*+?^\$\{\}()|[\]\\]/g, "\\$&") + "$");
}

function run(index) {
  const { groups } = JSON.parse(readFileSync("plan.json"));
  const group = groups?.[index - 1];
  playwright(group ? filters(group.files) : ["--shard=" + index + "/8"]);
}

function summary(dir) {
  const read = (name) => JSON.parse(readFileSync(resolve(dir, name + ".json")));
  const { ids, groups } = read("plan");
  const results = Array.from({ length: 8 }, (_, i) => read(i + 1));
  verify(
    ids,
    results.map((rows) => rows.map((t) => t.id)),
  );
  if (groups) groups.forEach((g, i) => verify(g.ids, [results[i].map((t) => t.id)]));
  const tests = results.flat();
  const totals = Map.groupBy(tests, (t) => t.file);
  const times = Object.fromEntries(
    [...totals.keys()].sort().map((file) => [file, totals.get(file).reduce((s, t) => s + t.ms, 0)]),
  );
  writeFileSync(resolve(dir, "times.json"), JSON.stringify(times, null, 2) + "\n");
  console.log("Copertura verificata per", tests.length, "casi del catalogo, inclusi quelli condizionali.");
  const all = [...tests, ...read("volumes"), ...read("readability")];
  const flaky = all.filter((test) => test.outcome === "flaky");
  console.log(
    "Instabili:",
    flaky.length,
    "· fallite:",
    all.filter((t) => t.outcome === "unexpected").length,
    "· saltate:",
    all.filter((t) => t.outcome === "skipped").length,
  );
  for (const test of flaky) console.log("-", test.file + ":" + test.line, "·", test.attempts, "tentativi");
}

if (resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [, , command, arg] = process.argv;
  ({ prepare, run, summary })[command](arg);
}
