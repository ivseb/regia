// Nessun SQL nuovo in internal/api (AGENTS.md, «Dove va il codice»): lo strato HTTP instrada,
// decodifica, controlla i permessi e risponde; le query stanno nel modulo dell'area, nel nucleo o
// nella piattaforma. Conta le chiamate al database nei file non di test di internal/api e le
// confronta con scripts/api-sql-allowlist.json, l'elenco dei file lasciati di proposito con il
// numero massimo di chiamate. Un file fuori elenco con SQL, o un file che ne ha più del suo
// massimo, fa uscire con codice 1. I massimi possono solo scendere: --update riscrive l'elenco con
// i conteggi attuali, togliendo i file arrivati a zero, ma non aggiunge file né alza i numeri.
// Uso: node scripts/check-api-sql.mjs [--update] [--quiet]
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const apiDir = resolve(here, "../internal/api");
const listFile = join(here, "api-sql-allowlist.json");
const args = process.argv.slice(2);
const update = args.includes("--update");
const quiet = args.includes("--quiet");

// Query, QueryRow, Exec, SendBatch e CopyFrom con almeno un argomento (r.URL.Query() non conta)
// e le funzioni di pgx che leggono le righe.
const SQL =
  /\.(Query|QueryRow|Exec|SendBatch|CopyFrom)\(([^)]|$)|pgx\.(CollectRows|CollectOneRow|CollectExactlyOneRow|ForEachRow)\(/;

function countSQL(src) {
  return src.split("\n").filter((line) => !line.trimStart().startsWith("//") && SQL.test(line)).length;
}

// Il percorso relativo distingue file omonimi di aree diverse. I nomi già
// presenti alla radice restano validi anche sui sistemi con separatore diverso.
function apiSources(dir, prefix = "") {
  const sources = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const name = prefix + entry.name;
    if (entry.isDirectory()) {
      sources.push(...apiSources(join(dir, entry.name), `${name}/`));
    } else if (name.endsWith(".go") && !name.endsWith("_test.go")) {
      if (!entry.isFile()) throw new Error(`Sorgente Go non regolare: ${name}`);
      sources.push(name);
    }
  }
  return sources;
}

const counts = {};
for (const name of apiSources(apiDir).sort()) {
  const n = countSQL(readFileSync(join(apiDir, name), "utf8"));
  if (n > 0) counts[name] = n;
}

const allowed = JSON.parse(readFileSync(listFile, "utf8")).files;
const errors = [];
const lower = [];
for (const [name, n] of Object.entries(counts)) {
  const max = allowed[name]?.max;
  if (max === undefined) errors.push(`${name}: ${n} chiamate SQL, il file non è nell'elenco`);
  else if (n > max) errors.push(`${name}: ${n} chiamate SQL, al più ${max}`);
  else if (n < max) lower.push(name);
}
const gone = Object.keys(allowed).filter((name) => !counts[name]);

if (update) {
  const files = {};
  for (const [name, entry] of Object.entries(allowed)) {
    if (counts[name]) files[name] = { ...entry, max: Math.min(entry.max, counts[name]) };
  }
  writeFileSync(listFile, JSON.stringify({ files }, null, 2) + "\n");
}

if (errors.length) {
  console.error("SQL in internal/api: va spostato nel modulo dell'area (AGENTS.md, «Dove va il codice»).");
  for (const e of errors) console.error("  " + e);
  process.exit(1);
}
if (!quiet && !update && (lower.length || gone.length)) {
  console.log(
    `SQL in internal/api sotto i massimi in ${lower.length + gone.length} file: node scripts/check-api-sql.mjs --update abbassa l'elenco.`,
  );
}
if (!quiet) {
  const total = Object.values(counts).reduce((a, b) => a + b, 0);
  console.log(`SQL in internal/api: ${total} chiamate in ${Object.keys(counts).length} file dell'elenco.`);
}
