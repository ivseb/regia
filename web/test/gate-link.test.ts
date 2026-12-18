// I link del gate di rilascio chiedono solo schede che esistono (verifica di usabilità R3): la tabella del server
// (GateLinkTabs in internal/modules/devsecops/gate_links.go) è confrontata con le schede che tabsFor di
// ElementPage.tsx mette per quel tipo di elemento. Se una scheda sparisce dalla pagina, o il server ne chiede una
// nuova, la prova lo dice. (Che ogni link emesso passi dalla tabella lo prova l'itest TestGateDoveSiLavora.)
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const here = dirname(fileURLToPath(import.meta.url));
const go = readFileSync(join(here, "../../internal/modules/devsecops/gate_links.go"), "utf8");
const page = readFileSync(join(here, "../src/pages/ElementPage.tsx"), "utf8");

function serverTable(): Record<string, string[]> {
  const body = go.slice(go.indexOf("var GateLinkTabs"), go.indexOf("}\n\n", go.indexOf("var GateLinkTabs")));
  const out: Record<string, string[]> = {};
  for (const m of body.matchAll(/"([a-z_]+)":\s*\{([^}]*)\}/g)) {
    out[m[1]] = [...m[2].matchAll(/"([a-z_]+)"/g)].map((x) => x[1]);
  }
  return out;
}

/** Le righe di tabsFor che aggiungono una scheda: la scheda e i tipi che la condizione cita. */
function pageTabs(): { tab: string; types: string[] }[] {
  const start = page.indexOf("function tabsFor(");
  const end = page.indexOf("return tabs;", start);
  assert.ok(start > 0 && end > start, "tabsFor non trovata in ElementPage.tsx");
  const rows: { tab: string; types: string[] }[] = [];
  // Una istruzione per volta, a prescindere da come è impaginata: la condizione prima di tabs.push, le schede dentro.
  for (const stmt of page.slice(start, end).replace(/\s+/g, " ").split(";")) {
    const at = stmt.indexOf("tabs.push(");
    if (at < 0) continue;
    const types = [...stmt.slice(0, at).matchAll(/ty === "([a-z_]+)"/g)].map((m) => m[1]);
    for (const m of stmt.slice(at).matchAll(/key: "([a-z]+)"/g)) rows.push({ tab: m[1], types });
  }
  return rows;
}

test("ogni scheda chiesta dai link del gate esiste per quel tipo di elemento", () => {
  const table = serverTable();
  assert.ok(Object.keys(table).length >= 4, "tabella del server non letta");
  const rows = pageTabs();
  const bad: string[] = [];
  for (const [type, tabs] of Object.entries(table)) {
    for (const tab of tabs) {
      if (!rows.some((r) => r.tab === tab && r.types.includes(type))) bad.push(`${type}: ${tab}`);
    }
  }
  assert.deepEqual(bad, [], `schede chieste dal gate ma assenti da tabsFor: ${bad.join(", ")}`);
});

// Il progetto mostra i requisiti delle richieste da cui è nato (quando è lui a portarle avanti la richiesta non li
// mostra più); il gate di rilascio resta su applicazione e change.
test("il change ha la scheda del gate (R2) e il progetto ha i requisiti ma non il gate", () => {
  const rows = pageTabs();
  assert.ok(rows.some((r) => r.tab === "gate" && r.types.includes("change")));
  assert.ok(!rows.some((r) => r.tab === "gate" && r.types.includes("project")));
  assert.ok(rows.some((r) => r.tab === "requisiti" && r.types.includes("project")));
});
