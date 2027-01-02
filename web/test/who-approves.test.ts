// «Chi approva»: etichette delle soglie, aggiunta di una soglia e frasi dell'anteprima
// (web/src/pages/whoApproves/model.ts). `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  addPhaseRule,
  changeOrder,
  addConditionRule,
  addThreshold,
  cleanRules,
  hasEmptyIf,
  hasMissing,
  mergeSameSteps,
  noStepsText,
  missingText,
  changeText,
  parseEuro,
  setBound,
  stepsLine,
  thresholdLabel,
  uniqueRoleNames,
  withoutSignature,
  withSignature,
  type Fmt,
} from "../src/pages/whoApproves/model.ts";
import type { Rule } from "../src/api/whoApprovesApi.ts";

// Al posto del catalogo: la chiave con i parametri, così il test vede cosa si chiede.
const say = (k: string, p?: Record<string, string | number>) =>
  p
    ? `${k}(${Object.entries(p)
        .map(([a, b]) => `${a}=${b}`)
        .join(",")})`
    : k;
const money = (c: number) => `${c / 100}€`;
const amount: Fmt = { say, money, kind: "amount" };
const step = (role: string) => ({ approvers: [{ role }] });

const stageGate: Rule[] = [
  { when: { amount_lte: 5_000_000 }, steps: [step("sponsor")] },
  { when: { amount_lte: 25_000_000 }, steps: [step("sponsor"), step("pmo")] },
  { when: {}, steps: [step("sponsor"), step("pmo"), { approvers: [{ body: "investment_committee" }] }] },
];

test("soglie: «Fino a», «Oltre» il limite più alto prima, «Sempre» da sola", () => {
  assert.equal(thresholdLabel(stageGate, 0, amount), "whoApproves.approva.threshold.fino(v=50000€)");
  assert.equal(thresholdLabel(stageGate, 2, amount), "whoApproves.approva.threshold.beyond(v=250000€)");
  assert.equal(thresholdLabel([{ when: {}, steps: [] }], 0, amount), "whoApproves.approva.threshold.sempre");
  const risk: Fmt = { say, money, kind: "risk", levels: [{ score: 3, name: "alta" }] };
  assert.equal(
    thresholdLabel(
      [
        { when: { risk_gt: 3 }, steps: [] },
        { when: { risk_lte: 3 }, steps: [] },
      ],
      0,
      risk,
    ),
    "whoApproves.approva.threshold.beyond(v=alta)",
  );
});

test("aggiungi una soglia: prima di «Oltre», al doppio dell'importo più alto, con i passi dell'ultima", () => {
  const r = addThreshold(stageGate, amount);
  assert.equal(r.length, 4);
  assert.deepEqual(r[2].when, { amount_lte: 50_000_000 });
  assert.deepEqual(r[2].steps, stageGate[2].steps);
  assert.notEqual(r[2].steps, stageGate[2].steps, "copia, non lo stesso oggetto");
  assert.deepEqual(addThreshold([{ when: {}, steps: [] }], amount)[0].when, { amount_lte: 5_000_000 });
  // Rischio con i livelli: il livello dopo il più alto già usato.
  const levels = [
    { score: 1, name: "bassa" },
    { score: 2, name: "media" },
    { score: 4, name: "critica" },
  ];
  const rr = addThreshold(
    [
      { when: { risk_lte: 2 }, steps: [] },
      { when: {}, steps: [] },
    ],
    { kind: "risk", levels },
  );
  assert.deepEqual(rr[1].when, { risk_lte: 4 });
  // L'ultima ha un limite: si aggiunge «tutto il resto».
  assert.deepEqual(addThreshold([{ when: { risk_lte: 2 }, steps: [] }], { kind: "risk" }).at(-1)!.when, {});
});

test("confini e importi scritti a mano", () => {
  assert.deepEqual(setBound({ amount_lte: 1 }, "lte", "amount", 500), { amount_lte: 500 });
  assert.deepEqual(setBound({ risk_lte: 2 }, "lte", "risk", undefined), {});
  assert.equal(parseEuro("50.000"), 5_000_000);
  assert.equal(parseEuro("1.250,50"), 125_050);
  assert.equal(parseEuro(""), undefined);
});

test("frasi dell'anteprima: passi, esiti e approvazioni già aperte", () => {
  assert.equal(stepsLine([["Sponsor"], ["PMO", "Finanza"]], say), "Sponsor → PMOwhoApproves.approva.eFinanza");
  assert.equal(stepsLine([], say), "whoApproves.approva.noApproval");
  assert.equal(
    changeText(
      {
        code: "steps_changed",
        params: { when: { amount_lte: 5_000_000 }, steps_before: [["Sponsor"]], steps_after: [["Sponsor"], ["PMO"]] },
      },
      amount,
    ),
    "whoApproves.approva.cambia.passi(soglia=whoApproves.approva.threshold.fino(v=50000€),prima=Sponsor,dopo=Sponsor → PMO)",
  );
  assert.equal(
    changeText({ code: "outcome_changed", params: { outcome: "reject", before: "Respinta", after: "" } }, amount),
    "whoApproves.approva.cambia.esito.reject(prima=Respinta,dopo=whoApproves.approva.esito.nessuna)",
  );
  assert.equal(
    changeText({ code: "open_requests", params: { count: 2 } }, amount),
    "whoApproves.approva.cambia.aperte(count=2,cosa=whoApproves.approva.cosa.other(count=2),aperti=whoApproves.approva.cosa.other.aperti(count=2))",
  );
  assert.equal(changeText({ code: "none" }, amount), "whoApproves.approva.cambia.nessuno");
});

test("K10: «Sempre» da sola, «Nuovo caso» senza condizione, la cosa col suo nome", () => {
  const one: Fmt = { ...amount, context: [{ when: {}, steps: [] }] };
  assert.equal(thresholdLabel([{ when: {}, steps: [] }], 0, one), "whoApproves.approva.threshold.sempre");
  assert.equal(
    thresholdLabel(
      [
        { when: { if: "" }, steps: [] },
        { when: {}, steps: [] },
      ],
      0,
      amount,
    ),
    "whoApproves.approva.newCase",
  );
  const doc: Fmt = { ...amount, area: "kb_document" };
  assert.equal(
    changeText({ code: "open_requests", params: { count: 2 } }, doc),
    "whoApproves.approva.cambia.aperte(count=2,cosa=whoApproves.approva.cosa.kb_document(count=2),aperti=whoApproves.approva.cosa.kb_document.aperti(count=2))",
  );
});

test("ruoli con lo stesso nome: uno solo nel selettore, quello già scelto se c'è", () => {
  const roles = [
    { key: "compliance", name: "Compliance" },
    { key: "sponsor", name: "Sponsor" },
    { key: "grc_reviewer", name: "Compliance" },
  ];
  assert.deepEqual(
    uniqueRoleNames(roles).map((r) => r.key),
    ["compliance", "sponsor"],
  );
  assert.deepEqual(
    uniqueRoleNames(roles, "grc_reviewer").map((r) => r.key),
    ["sponsor", "grc_reviewer"],
  );
});

test("regole con condizione libera: a parole, prima dell'ultima, vuota = bozza incompleta", () => {
  const rules: Rule[] = [{ when: {}, steps: [{ approvers: [{ role: "sponsor" }] }] }];
  const out = addConditionRule(rules);
  assert.equal(out.length, 2);
  assert.equal(out[0].when.if, "");
  assert.deepEqual(out[0].steps, rules[0].steps);
  assert.equal(hasEmptyIf(out), true);
  // Una condizione vuota non parte verso il server.
  assert.equal(cleanRules(out)[0].when.if, undefined);
  const f: Fmt = {
    say: (k, p) => (p ? `${k} ${JSON.stringify(p)}` : k),
    money: (c) => String(c),
    kind: "none",
    ifText: (s) => `Se ${s}`,
  };
  const filled: Rule[] = [{ when: { if: "dimensione: grande" }, steps: [] }, out[1]];
  assert.equal(thresholdLabel(filled, 0, f), "Se dimensione: grande");
  assert.equal(thresholdLabel(filled, 1, f), "whoApproves.approva.threshold.otherwise");
});

test("Fasi del piano, eccezioni prima del caso generale e ultima riga sempre valida", () => {
  const base = [{ when: {}, steps: [step("sponsor")] }];
  const first = addPhaseRule(base, "Analisi tecnica");
  const second = addPhaseRule(first, "Deployment");
  assert.equal(first[0].when.if, 'plan_phase: "Analisi tecnica"');
  second[0].steps[0].approvers[0].role = "operations_manager";
  assert.deepEqual(base[0].steps, [step("sponsor")]);
  assert.equal(changeOrder(second, 1, -1)[0].when.if, first[0].when.if);
  assert.equal(changeOrder(second, 1, 1), second);
  assert.equal(changeOrder(second, 0, -1), second);
  assert.deepEqual(cleanRules(second).at(-1)?.when, {});
});

test("la verifica indipendente resta sul suo passo anche dopo copia e riordino", () => {
  const rules: Rule[] = [
    {
      when: { if: "plan_phase: Sviluppo" },
      steps: [step("realizzazione"), { approvers: [{ group: "controllo" }], mode: "any", independent: true }],
    },
    { when: {}, steps: [step("sponsor")] },
  ];
  const copy = addPhaseRule(rules, "Deployment");
  assert.deepEqual(cleanRules(copy).slice(1), rules);
  assert.equal(cleanRules(copy)[0].steps[0].independent, undefined);
  assert.match(
    changeText({ code: "step_independence_changed", params: { when: rules[0].when, step: 2, after: true } }, amount),
    /reviewAdded.*n=2/,
  );
});

test("due soglie vicine con le stesse firme si leggono come un caso solo", () => {
  const owner = [step("owner")];
  const both: Rule[] = [
    { when: { risk_lte: 9 }, steps: owner },
    { when: { risk_gt: 9 }, steps: owner },
  ];
  assert.deepEqual(mergeSameSteps(both, "risk"), [{ when: {}, steps: owner }]);
  // Firme diverse, o lo stesso approvatore con un'altra regola di firma: restano separate.
  assert.equal(mergeSameSteps(stageGate, "amount").length, 3);
  const any: Rule[] = [both[0], { when: {}, steps: [{ approvers: [{ role: "owner" }], mode: "any" }] }];
  assert.equal(mergeSameSteps(any, "risk").length, 2);
  // Una condizione libera non si confonde con le soglie, e due casi non attigui non si uniscono.
  assert.equal(mergeSameSteps([{ when: { if: "x: 1" }, steps: owner }, both[1]], "risk").length, 2);
  assert.equal(mergeSameSteps([{ when: { risk_lte: 3 }, steps: owner }, both[1]], "risk").length, 2);
  // Le prime due unite, la terza no: resta il limite più alto.
  const three: Rule[] = [
    { when: { amount_lte: 100 }, steps: owner },
    { when: { amount_lte: 500 }, steps: owner },
    { when: {}, steps: [step("pmo")] },
  ];
  assert.deepEqual(
    mergeSameSteps(three, "amount").map((r) => r.when),
    [{ amount_lte: 500 }, {}],
  );
});

test("chi manca si dice per nome: comitato, ruolo, gruppo o persona", () => {
  const k = "whoApproves.approva.missing";
  assert.equal(missingText({ body: "steering" }, say), `${k}.body.steering`);
  assert.equal(missingText({ body: "0b9d" }, say), `${k}.body.any`);
  assert.equal(missingText({ role: "pm" }, say), `${k}.role`);
  assert.equal(missingText({ group: "g" }, say), `${k}.group`);
  assert.equal(missingText({ member: "m" }, say), `${k}.member`);
  assert.equal(missingText({ role: "" }, say), `${k}.choose`);
  assert.equal(hasMissing(stageGate, { "role:sponsor": "Sponsor", "role:pmo": "PMO" }), true);
  assert.equal(
    hasMissing(stageGate, { "role:sponsor": "Sponsor", "role:pmo": "PMO", "body:investment_committee": "CI" }),
    false,
  );
});

test("nessuna firma è una scelta che si salva, e chi cambia idea ritrova le firme", () => {
  const rule: Rule = { when: { if: "project_size: Piccola" }, steps: [step("sponsor")] };
  const none = withoutSignature(rule);
  assert.deepEqual(none, { when: rule.when, steps: [], automatic: true });
  assert.deepEqual(cleanRules([none])[0], none);
  assert.deepEqual(withSignature(none, rule.steps), rule);
  assert.deepEqual(withSignature(none, []).steps, [{ approvers: [{ role: "" }], mode: "all" }]);
  // Una regola nuova riprende l'ultima, con la sua scelta.
  assert.equal(addConditionRule([{ when: {}, steps: [], automatic: true }])[0].automatic, true);
});

test("nessuna firma non si confonde con «nessuna approvazione»", () => {
  assert.equal(noStepsText({ automatic: true }, say), "whoApproves.approva.automatic.short");
  assert.equal(noStepsText({}, say), "whoApproves.approva.noApproval");
  const same: Rule[] = [
    { when: { amount_lte: 5_000_000 }, steps: [], automatic: true },
    { when: {}, steps: [] },
  ];
  assert.equal(mergeSameSteps(same, "amount").length, 2);
});

test("l'anteprima dice quando una firma non serve più e quando torna", () => {
  const when = { amount_lte: 5_000_000 };
  assert.equal(
    changeText({ code: "signature_dropped", params: { when, steps: [["Sponsor"]] } }, amount),
    "whoApproves.approva.cambia.signatureDropped(soglia=whoApproves.approva.threshold.fino(v=50000€),prima=Sponsor)",
  );
  assert.equal(
    changeText({ code: "signature_required", params: { when, steps: [["Sponsor"]] } }, amount),
    "whoApproves.approva.cambia.signatureRequired(soglia=whoApproves.approva.threshold.fino(v=50000€),dopo=Sponsor)",
  );
  assert.equal(
    changeText({ code: "rule_added", params: { when, steps: [], automatic: true } }, amount),
    "whoApproves.approva.cambia.added(soglia=whoApproves.approva.threshold.fino(v=50000€),passi=whoApproves.approva.automatic.short)",
  );
});
