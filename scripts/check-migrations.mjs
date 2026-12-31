#!/usr/bin/env node
// Le migrazioni già distribuite non cambiano: il motore confronta il checksum di ogni
// file applicato e bloccherebbe l'avvio delle installazioni esistenti.
//
// Uso: node scripts/check-migrations.mjs [base]
//
// Rispetto a base (di solito il commit prima del push, o origin/main) ogni file
// migrations/*.sql che c'era deve restare identico; può sparire solo se è elencato in
// migrations/squashed.txt con lo stesso SHA-256 (accorpato nella base unica da
// scripts/squash-migrations.sh). Le righe di squashed.txt non si tolgono e non cambiano;
// la base cambia solo con un nuovo accorpamento, che aggiunge righe a squashed.txt.
// Una migrazione nuova deve avere un numero più alto di tutte quelle di base.
// Una migrazione fermata dalla CI prima di ogni rilascio si corregge dichiarando NEVER_DISTRIBUTED in testa al file.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";

// La base accorpata supera il limite predefinito di 1 MB dell'uscita di git show.
const MAX_BUFFER = 64 << 20;
const OUT_OF_ORDER = "-- regia:out-of-order";
// Seguito dallo SHA-256 del testo di prima: quel testo è arrivato su main ma in nessuna installazione.
const NEVER_DISTRIBUTED = "-- regia:never-distributed";

const root = new URL("..", import.meta.url).pathname;
const dir = join(root, "migrations");
const git = (...args) => execFileSync("git", args, { cwd: root, encoding: "utf8", maxBuffer: MAX_BUFFER });

let base = process.argv[2];
if (!base) {
  try {
    base = git("merge-base", "HEAD", "origin/main").trim();
  } catch {
    console.log("migrazioni: nessuna base di confronto (origin/main assente), controllo saltato");
    process.exit(0);
  }
}

const show = (path) =>
  execFileSync("git", ["show", `${base}:${path}`], {
    cwd: root,
    stdio: ["ignore", "pipe", "ignore"],
    maxBuffer: MAX_BUFFER,
  });
const sha = (buf) => createHash("sha256").update(buf).digest("hex");
const parseSquashed = (text) =>
  new Map(
    text
      .split("\n")
      .map((l) => l.trim())
      .filter((l) => l && !l.startsWith("#"))
      .map((l) => l.split(/\s+/)),
  );

const before = git("ls-tree", "--name-only", base, "migrations/")
  .split("\n")
  .filter((p) => p.endsWith(".sql"))
  .map((p) => p.slice("migrations/".length));
const now = new Set(readdirSync(dir).filter((f) => f.endsWith(".sql")));
const squashedPath = join(dir, "squashed.txt");
const squashed = parseSquashed(existsSync(squashedPath) ? readFileSync(squashedPath, "utf8") : "");
let squashedBefore = new Map();
try {
  squashedBefore = parseSquashed(show("migrations/squashed.txt").toString("utf8"));
} catch {
  // Prima della base unica il file non c'era.
}

const errors = [];
for (const name of before) {
  const old = show(`migrations/${name}`);
  if (now.has(name)) {
    // La base si riscrive solo accorpando di nuovo: squashed.txt allora cresce.
    const resquashed = name === "0000_baseline.sql" && squashed.size > squashedBefore.size;
    const text = readFileSync(join(dir, name));
    const declared = text
      .toString("utf8")
      .split("\n")
      .includes(`${NEVER_DISTRIBUTED} ${sha(old)}`);
    if (!resquashed && !declared && !text.equals(old)) {
      errors.push(`${name}: modificata dopo la distribuzione; scrivi una nuova migrazione`);
    }
    continue;
  }
  const version = name.replace(/\.sql$/, "");
  if (squashed.get(version) !== sha(old)) {
    errors.push(`${name}: tolta senza essere accorpata in squashed.txt con il suo SHA-256`);
  }
}
for (const [version, sum] of squashedBefore) {
  if (squashed.get(version) !== sum) {
    errors.push(`squashed.txt: la riga di ${version} è stata tolta o cambiata`);
  }
}
const highest =
  before
    .filter((n) => n !== "0000_baseline.sql")
    .sort()
    .at(-1) ?? "";
const lastSquashed = [...squashed.keys()].sort().at(-1) ?? "";
for (const name of now) {
  if (before.includes(name) || name === "0000_baseline.sql") continue;
  const version = name.replace(/\.sql$/, "");
  // Una correzione che deve girare prima di una migrazione già distribuita si dichiara con
  // OUT_OF_ORDER in testa al file: il motore applica le mancanti nel loro ordine.
  const outOfOrder = readFileSync(join(dir, name), "utf8").split("\n").includes(OUT_OF_ORDER);
  if ((name <= highest && !outOfOrder) || version <= lastSquashed) {
    errors.push(`${name}: una migrazione nuova va numerata dopo ${highest || lastSquashed}`);
  }
}

if (errors.length) {
  console.error(`Migrazioni (confronto con ${base.slice(0, 8)}):\n  ${errors.join("\n  ")}`);
  process.exit(1);
}
console.log(`Migrazioni distribuite intatte (confronto con ${base.slice(0, 8)}).`);
