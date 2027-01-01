// Lo script che cerca la storia interna nei commenti (scripts/check-comments.mjs): `pnpm test`.
import { test } from "node:test";
import assert from "node:assert/strict";
// @ts-expect-error modulo JavaScript senza tipi
import { extractComments, findHistory } from "../../scripts/check-comments.mjs";

type Hit = { line: number; kinds: string[]; text: string };
const kinds = (code: string, lang = "go", docExists: (p: string) => boolean = () => true): string[][] =>
  (findHistory(code, lang, docExists) as Hit[]).map((h) => h.kinds);

test("legge i commenti e salta stringhe, caratteri e letterali regex", () => {
  const go = "a := \"http://x\" // vero\nb := `raw // no\nstill` /* due */\nc := '/' // tre\n";
  assert.deepEqual(
    extractComments(go, "go").map((c: { line: number; text: string }) => [c.line, c.text.trim()]),
    [
      [1, "vero"],
      [3, "due"],
      [4, "tre"],
    ],
  );
  const ts = 'const r = /\\/\\/x/; const s = `a ${b + "//no"} // no`; // sì\n/* uno\n due */\n';
  assert.deepEqual(
    extractComments(ts, "ts").map((c: { line: number; text: string }) => [c.line, c.text.trim()]),
    [
      [1, "sì"],
      [2, "uno"],
      [3, "due"],
    ],
  );
});

test("segnala le sigle dei rilievi ma non quelle che hanno un altro senso", () => {
  assert.deepEqual(kinds("// vedi G12 e anche (K1)\n"), [["tag"]]);
  assert.deepEqual(kinds("// il modello C4, un foglio A4, la priorità P1, il trimestre 2027-Q1, F01, K8s, E2E\n"), []);
  assert.deepEqual(kinds("x := 1 // B2: un rischio\n"), [["tag"]]);
  assert.deepEqual(kinds('s := "G12" // niente\n'), []);
});

test("segnala ondate, proposte numerate e verifiche di usabilità", () => {
  assert.deepEqual(kinds("// Ondata 3, catalogo\n// seconda ondata\n// Ondata «semplicità»: x\n"), [
    ["wave"],
    ["wave"],
    ["wave"],
  ]);
  assert.deepEqual(kinds("// proposta 9 del piano\n"), [["proposal"]]);
  assert.deepEqual(kinds("// (verifica di usabilità)\n// la valutazione di usabilità\n"), [
    ["usability"],
    ["usability"],
  ]);
  assert.deepEqual(kinds("// una proposta di scrittura, un'ondata di richieste\n"), []);
});

test("un rimando con § vale solo verso un documento del repository o uno standard", () => {
  const exists = (p: string) => p === "architecture.md";
  assert.deepEqual(kinds("// (architecture.md §7)\n", "go", exists), []);
  assert.deepEqual(kinds("// (sdlc.md §10)\n", "go", exists), [["document"]]);
  assert.deepEqual(kinds("// vedi la parte §4\n", "go", exists), [["section"]]);
  assert.deepEqual(kinds("// metadati OAuth (RFC 9728 §5.1)\n", "go", exists), []);
  assert.deepEqual(kinds("// RFC 6749\n// errore del protocollo (§5.2)\n", "go", exists), []);
  assert.deepEqual(kinds("// come in replica/design.md\n", "go", exists), [["document"]]);
});

test("history-ok: motivo esclude la riga e quella dopo", () => {
  assert.deepEqual(kinds("x := 1 // G12 history-ok: sigla dello standard\n"), []);
  assert.deepEqual(kinds("// history-ok: sigla dello standard\n// G12\n"), []);
  assert.deepEqual(kinds("// G12\n"), [["tag"]]);
});

test("una riga con più motivi è un solo risultato, con il numero di riga", () => {
  const hits = findHistory("package x\n\n// Ondata 2 (verifica di usabilità, G9): y\n", "go") as Hit[];
  assert.equal(hits.length, 1);
  assert.equal(hits[0].line, 3);
  assert.deepEqual(hits[0].kinds.sort(), ["tag", "usability", "wave"]);
});

test("handler paths must match a file in the repository", () => {
  const exists = (p: string) => p === "internal/api/shared/portal.go";
  assert.deepEqual(kinds("// internal/api/shared/portal.go", "ts", exists), []);
  assert.deepEqual(kinds("// internal/api/shared/portal.go e internal/api/missing.go", "ts", exists), [["handler"]]);
  assert.deepEqual(kinds('const p = "internal/api/missing.go"', "ts", exists), []);
});
