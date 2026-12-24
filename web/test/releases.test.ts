// Le regole di lettura di «Rilasci e certificazioni» (src/lib/releases.ts): a chi tocca, ricerca e ordine dei componenti.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Componente, Rilascio } from "../src/api/panelsApi.ts";
import { byReleaseTurn, componentsFirst, releasesMatching, turnOf } from "../src/lib/releases.ts";

const component = (service: string, x: Partial<Componente> = {}): Componente =>
  ({
    service,
    application: null,
    application_ref: null,
    to: "2.0",
    before: null,
    after: null,
    ...x,
    proofs: x.proofs ?? [],
    installed: x.installed ?? [],
  }) as Componente;

const release = (title: string, done: [number, number | null, number], x: Partial<Rilascio> = {}): Rilascio =>
  ({
    title,
    change: "",
    request: null,
    assets: [],
    expected: [],
    components: [component(title)],
    done: done[2] >= 1,
    phases: [
      { key: "prepared", done: done[0], at: null },
      ...(done[1] === null ? [] : [{ key: "approved", done: done[1], at: null }]),
      { key: "installed", done: done[2], at: null },
    ],
    ...x,
  }) as unknown as Rilascio;

test("ogni rilascio sta nel gruppo di chi deve muoversi", () => {
  assert.equal(turnOf(release("a", [0.5, 0, 0])), "prepare");
  assert.equal(turnOf(release("a", [1, 0.5, 0])), "approve");
  assert.equal(turnOf(release("a", [1, 1, 0])), "install");
  assert.equal(turnOf(release("a", [1, 1, 0.5])), "partial");
  assert.equal(turnOf(release("a", [1, 1, 1])), "done");
});

test("senza la fase dell'approvazione resta da installare", () => {
  assert.equal(turnOf(release("a", [1, null, 0])), "install");
});

test("una versione sostituita in produzione non conta come rilascio concluso", () => {
  const replaced = [{ environment: "prod", version: "3", since: "2026-12-01T10:00:00Z" }];
  assert.equal(turnOf(release("a", [1, 1, 1], { components: [component("api", { replaced })] })), "partial");
});

test("i gruppi vuoti non ci sono e chi è a metà viene per primo", () => {
  const groups = [release("fatto", [1, 1, 1]), release("pronto", [1, 1, 0]), release("meta", [1, 1, 0.5])];
  assert.deepEqual(
    byReleaseTurn(groups).map((g) => g.turn),
    ["partial", "install", "done"],
  );
});

test("si cerca per componente, versione, change e richiesta", () => {
  const groups = [
    release("Uno", [1, 1, 0], { change: "CHG-7" }),
    release("Due", [1, 1, 0], { components: [component("polizze", { to: "4.12" })] }),
    release("Tre", [1, 1, 0], { request: { key: "DEM-3", title: "Preventivo rapido" } }),
  ];
  const found = (q: string) => releasesMatching(groups, q).map((g) => g.title);
  assert.deepEqual(found("chg-7"), ["Uno"]);
  assert.deepEqual(found("4.12 polizze"), ["Due"]);
  assert.deepEqual(found("preventivo"), ["Tre"]);
  assert.equal(found("  ").length, 3);
});

test("in testa i componenti che chiedono attenzione, poi quelli da installare", () => {
  const list = [
    component("fatto", { installed: ["prod"] }),
    component("senza-prove", { installed: ["prod"], proofs: [{ key: "tests", ok: false, state: "missing" }] }),
    component("da-installare"),
    component("peggiora", { installed: ["prod"], before: 1, after: 4 }),
  ];
  assert.deepEqual(
    componentsFirst(list).map((c) => c.service),
    ["peggiora", "da-installare", "senza-prove", "fatto"],
  );
});
