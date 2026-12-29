import test from "node:test";
import assert from "node:assert/strict";
import { laws, packet, plainText, readPacket, review, type Catalog } from "../src/pages/brief/brief.ts";

const catalog = {
  apps: [
    { id: "1", key: "A-1", code: "APP", name: "Conti interni" },
    { id: "2", key: "A-2", code: "DOC", name: "Gestione documenti" },
    { id: "3", key: "A-3", code: "WEB", name: "Sportello" },
    { id: "4", key: "A-4", code: "OLD", name: "Archivi", joined_into: "A-2" },
    { id: "5", key: "A-5", code: "FIN", name: "Contabilità generale" },
  ],
  capabilities: [],
  edges: [{ source: "1", target: "5", type: "calls_api" }],
} as Catalog;
const sample = packet(
  plainText(
    [
      "APP deve aggiornare il dettaglio del saldo per la contabilità.",
      "DOC non richiede modifiche sul tracciato.",
      "Sistemi elencati WEB, OLD.",
      "Legge 998/2025 e legge 999/2025, data 02/04/2026.",
    ].join("\n"),
  ),
  "tenant",
  catalog,
);

test("codici distinti da sottostringhe, regole discordanti e relazioni di secondo piano", () => {
  assert.equal(packet(plainText("APPROVATO"), "tenant", catalog).apps.length, 0);
  assert.deepEqual(laws(sample.sources), ["998/2025", "999/2025"]);
  assert.equal(
    sample.apps.some((a) => a.code === "OLD"),
    false,
  );
  assert.equal(sample.apps.find((a) => a.code === "FIN")?.match, "link");
  assert.deepEqual(
    review(sample)
      .impacts.map((x) => x.key)
      .sort(),
    ["A-1", "A-2", "A-3"],
  );
  const other = packet(plainText("Gestione documenti da conservare"), "tenant", catalog);
  assert.deepEqual(review(other).impacts, []);
});

test("l'assistente non trasforma elenchi, esclusioni o riferimenti inventati in lavoro", () => {
  const draft = review(sample, {
    title: "Proposta",
    driver: "unknown",
    requirements: [
      { ref: 1, text: "Valido" },
      { ref: 33, text: "Non esiste" },
    ],
    questions: [{ ref: 0, text: "Fonte?" }],
    impacts: [
      { key: "A-1", ref: 1, kind: "change", why: "Dettaglio" },
      { key: "A-2", ref: 2, kind: "change", why: "Contraddizione" },
      { key: "A-3", ref: 3, kind: "change", why: "Solo menzione" },
      { key: "A-5", ref: 1, kind: "change", why: "Una dipendenza" },
      { key: "MISSING", ref: 1, kind: "change", why: "Inventato" },
      { key: "A-1", ref: 1, kind: "change", why: "Duplicato" },
    ],
  });
  assert.equal(draft.requirements.length, 1);
  assert.equal(draft.questions.length, 0);
  assert.equal(draft.driver, "");
  assert.equal(
    review(
      sample,
      { title: "Proposta", summary: "", driver: "continuita", requirements: [], questions: [], impacts: [] },
      ["continuita"],
    ).driver,
    "continuita",
  );
  assert.deepEqual(
    draft.impacts.filter((h) => h.kind === "change").map((h) => h.key),
    ["A-1"],
  );
  assert.equal(draft.impacts.find((h) => h.key === "A-2")?.kind, "verify");
  assert.equal(draft.impacts.find((h) => h.key === "A-3")?.kind, "pending");
  assert.equal(draft.skipped, 7);
});

test("l'import controlla organizzazione, catalogo attuale, vista e fonti", () => {
  assert.deepEqual(JSON.parse(JSON.stringify(readPacket(sample, "tenant", catalog))), sample);
  assert.throws(() => readPacket(sample, "other", catalog));
  assert.throws(() => readPacket(sample, "tenant", { ...catalog, apps: [] }));
  assert.throws(() => readPacket(sample, "tenant"));
  assert.throws(() => readPacket({ ...sample, sources: [] }, "tenant", catalog));
  assert.throws(() => readPacket({ ...sample, apps: [{ ...sample.apps[0], refs: [4] }] }, "tenant", catalog));
  assert.throws(() => review(sample, { title: {} }));
});

test("il contesto è limitato anche per una trascrizione molto lunga", () => {
  const p = packet(plainText("Frase di prova. ".repeat(31000)), "tenant");
  assert.ok(p.sources.length <= 68);
  assert.ok(p.sources.reduce((n, s) => n + s.text.length, 0) <= 16800);
  assert.deepEqual(p.apps, []);
  assert.throws(() => packet(plainText("   "), "tenant"));
  assert.throws(() => plainText("x".repeat(610000)));
});
