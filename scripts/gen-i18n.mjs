// Genera web/src/i18n/{it,en}/areas.gen.ts e .../lavoro/areas.gen.ts: l'elenco dei file di area
// di ogni cartella, uniti in un solo oggetto. TypeScript non sa elencare i file di una cartella,
// quindi le chiavi tipizzate (t("chiave")) dipendono da questi file generati (in .gitignore).
// Si lancia da solo prima di typecheck, build, dev e test (web/package.json).
// Una nuova area: it/<area>.ts e en/<area>.ts, nient'altro.
import { readdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const i18n = resolve(dirname(fileURLToPath(import.meta.url)), "..", "web", "src", "i18n");
const GEN = "areas.gen.ts";

for (const dir of ["it", "en", "it/lavoro", "en/lavoro"]) {
  const abs = join(i18n, dir);
  if (!existsSync(abs)) continue;
  const names = readdirSync(abs)
    .filter((f) => f.endsWith(".ts") && f !== "index.ts" && f !== GEN)
    .map((f) => f.slice(0, -3))
    .sort();
  const body = [
    "// GENERATO da scripts/gen-i18n.mjs: non modificare, non è nel repository.",
    ...names.map((n, i) => `import a${i} from "./${n}.ts";`),
    "",
    `export default { ${names.map((_, i) => `...a${i}`).join(", ")} };`,
    "",
  ].join("\n");
  const file = join(abs, GEN);
  if (!existsSync(file) || readFileSync(file, "utf8") !== body) writeFileSync(file, body);
}

// Il catalogo per TypeScript rimane intero. I pacchetti runtime contengono solo dati,
// senza import comuni che riporterebbero l'intero catalogo nel grafo del login.
const { packFor } = await import("../web/src/i18n/packs.ts");
const loaders = [];
for (const lang of ["it", "en"]) {
  const { default: catalog } = await import(`../web/src/i18n/${lang}/index.ts`);
  const groups = Object.groupBy(Object.entries(catalog), ([key]) => packFor(key));
  const entries = [];
  for (const [pack, pairs] of Object.entries(groups)) {
    const name = `${lang}-${pack}.gen.ts`;
    const body = `import type { Source } from "./types";\nconst texts: Source = ${JSON.stringify(Object.fromEntries(pairs), null, 2)};\nexport default texts;\n`;
    const file = join(i18n, name);
    if (!existsSync(file) || readFileSync(file, "utf8") !== body) writeFileSync(file, body);
    entries.push(`    ${pack}: () => import("./${name}"),`);
  }
  loaders.push(`  ${lang}: {\n${entries.join("\n")}\n  },`);
}
const registry = join(i18n, "loaders.gen.ts");
const body = `// GENERATO da scripts/gen-i18n.mjs\nexport const loaders = {\n${loaders.join("\n")}\n};\n`;
if (!existsSync(registry) || readFileSync(registry, "utf8") !== body) writeFileSync(registry, body);
