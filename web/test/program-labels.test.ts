// useLabels() e <Choice label="…"> di src/pages/programs/Fields.tsx compongono la chiave
// «programs.<etichetta>» a runtime, quindi il controllo dei cataloghi non le vede: qui si
// verifica che ogni etichetta scritta nel codice abbia la sua chiave in entrambe le lingue.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, resolve } from "node:path";

const root = resolve(import.meta.dirname, "..", "src");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : /\.tsx$/.test(n) ? [p] : [];
  });
}

function catalog(lang: string): Set<string> {
  const text = readFileSync(join(root, "i18n", lang, "programs.ts"), "utf8");
  return new Set([...text.matchAll(/"(programs\.[^"]+)":/g)].map((m) => m[1]));
}

test("le etichette dei programmi composte a runtime hanno la chiave in italiano e in inglese", () => {
  const it = catalog("it");
  const en = catalog("en");
  const missing: string[] = [];
  for (const f of files(root)) {
    const s = readFileSync(f, "utf8");
    if (!s.includes("useLabels") && !s.includes("<Choice")) continue;
    const labels = [...s.matchAll(/<(?:Choice|Field)\b[^>]*?\slabel="([A-Za-z_.]+)"/g)].map((m) => m[1]);
    for (const [, v] of s.matchAll(/const (\w+) = useLabels\(\)/g)) {
      labels.push(...[...s.matchAll(new RegExp(`\\b${v}\\("([A-Za-z_.]+)"\\)`, "g"))].map((m) => m[1]));
    }
    for (const l of labels) {
      if (!it.has(`programs.${l}`) || !en.has(`programs.${l}`)) missing.push(`${relative(root, f)}: ${l}`);
    }
  }
  assert.deepEqual([...new Set(missing)].sort(), []);
});
