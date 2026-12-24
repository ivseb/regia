// Indice «Configurazione»: sinonimi nella ricerca, voci in sola lettura e «Cosa vuoi fare?»
// filtrato per permessi e moduli. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { setLang } from "../src/i18n/core.ts";
import type { Me } from "../src/api/index.ts";

// L'indice guarda i moduli accesi (modules.ts), che importano il client dell'API: qui basta il
// filtro sui percorsi, quindi «./api» diventa un modulo vuoto e gli import senza estensione
// trovano il file .ts (Node non li risolve da solo).
registerHooks({
  resolve(specifier, context, next) {
    if (specifier === "./api" && context.parentURL?.endsWith("/src/modules.ts")) {
      return { url: "data:text/javascript,export const call = () => { throw new Error('api'); };", shortCircuit: true };
    }
    if (specifier.startsWith(".") && !/\.[a-z]+$/.test(specifier) && context.parentURL?.includes("/src/")) {
      return next(`${specifier}.ts`, context);
    }
    return next(specifier, context);
  },
});

await setLang("it", false);
const { configEntries, searchEntries, workEntries } = await import("../src/configHub/configIndex.ts");
const { whatToDo } = await import("../src/configHub/questions.ts");
const { approvalOn, pathOn } = await import("../src/modules.ts");

const me = (permissions: string[], modules?: Record<string, boolean>): Me => ({
  account_id: "a",
  email: "x@demo.test",
  display_name: "X",
  tenants: [],
  active_tenant: { tenant_id: "t", member_id: "m", member_type: "member", permissions, modules },
});

const ids = (xs: { id: string }[]) => xs.map((x) => x.id);

test("la ricerca trova le voci anche per sinonimo", () => {
  const all = configEntries(me(["*"]));
  assert.ok(ids(searchEntries(all, "chi approva")).includes("processes"));
  assert.ok(ids(searchEntries(all, "chi approva")).includes("bodies"));
  assert.ok(ids(searchEntries(all, "obbligatorio")).includes("fields"));
  assert.ok(ids(searchEntries(all, "questionario")).includes("reviews"));
  assert.ok(ids(searchEntries(all, "legale")).includes("rules"));
  // Accenti e maiuscole non contano, nemmeno nei sinonimi.
  assert.ok(ids(searchEntries(all, "PRIORITA")).includes("scorecard"));
  // Una voce senza sinonimi ha la stringa vuota e si trova ancora per titolo.
  const lang = all.find((e) => e.id === "lang")!;
  assert.equal(lang.keywords, "");
  assert.deepEqual(ids(searchEntries(all, "xyzxyz")), []);
});

test("chi vede la voce ma non può modificarla la trova in sola lettura", () => {
  const editor = configEntries(me(["element.read", "element.write"]));
  const ro = (id: string) => editor.find((e) => e.id === id)?.readOnly;
  assert.equal(ro("scorecard"), true);
  assert.equal(ro("bodies"), true);
  assert.equal(ro("risks"), true);
  // Gli spazi dei documenti li crea chi scrive.
  assert.equal(ro("spaces"), false);
  // Le voci senza permessi di modifica separati non sono mai in sola lettura.
  assert.equal(ro("look"), false);

  const pmo = configEntries(me(["element.read", "element.write", "portfolio.admin"]));
  assert.equal(pmo.find((e) => e.id === "scorecard")!.readOnly, false);

  const finanza = configEntries(me(["element.read", "finance.read"]));
  assert.equal(finanza.find((e) => e.id === "rates")!.readOnly, true);
  assert.equal(
    configEntries(me(["element.read", "finance.read", "finance.write"])).find((e) => e.id === "rates")!.readOnly,
    false,
  );

  const auditor = configEntries(me(["grc.read"]));
  assert.equal(auditor.find((e) => e.id === "rules")!.readOnly, true);
  assert.equal(configEntries(me(["grc.admin"])).find((e) => e.id === "rules")!.readOnly, false);

  // L'amministratore («*») modifica tutto.
  assert.ok(configEntries(me(["*"])).every((e) => !e.readOnly));
});

test("«Cosa vuoi fare?» mostra solo ciò che la persona può fare", () => {
  const tutte = whatToDo(me(["*"]));
  assert.ok(tutte.length >= 10);
  assert.ok(tutte.every((d) => d.text.length > 0));

  // Chi scrive le richieste può riprenderle, ma non configura i processi; capire come funziona un progetto
  // (pagina in sola lettura) è aperto a chi legge.
  assert.deepEqual(ids(whatToDo(me(["element.read", "element.write"]))), ["riprendi", "progetto"]);
  // Chi legge soltanto può solo capire come funziona un progetto.
  assert.deepEqual(ids(whatToDo(me(["element.read"]))), ["progetto"]);

  // Coinvolgere un team: amministratore dell'organizzazione o dei processi.
  const proc = ids(whatToDo(me(["element.read", "process.admin"])));
  assert.ok(proc.includes("coinvolgi"));
  assert.ok(proc.includes("approva"));
  assert.ok(proc.includes("azDomanda"));
  assert.ok(!proc.includes("persona"));
  assert.ok(!proc.includes("comitato"));

  // Un modulo spento toglie le sue domande; ciò che serve a più moduli resta finché uno di loro è acceso.
  const withoutQuestion = ids(whatToDo(me(["*"], { demand: false })));
  assert.ok(!withoutQuestion.includes("azDomanda"));
  assert.ok(withoutQuestion.includes("comitato"));
  const noCommittees = me(["*"], { demand: false, projects: false, devsecops: false, grc: false });
  assert.ok(!ids(whatToDo(noCommittees)).includes("comitato"));
  assert.ok(withoutQuestion.includes("persona"));

  // La domanda porta alla scheda giusta, con l'aiuto quando il link da solo non basta.
  const q = tutte.find((d) => d.id === "azDomanda")!;
  assert.equal(q.to, "/settings/actions/question");
  assert.match(q.hint ?? "", /Valutazioni/);
  // Una domanda per compito: niente doppioni dell'azione pronta, «Decidere chi approva» porta a «Chi approva».
  const allIds = ids(tutte);
  for (const doppione of ["obbligatorio", "questionario", "norma", "approvaBudget"])
    assert.ok(!allIds.includes(doppione), doppione);
  assert.equal(tutte.find((d) => d.id === "approva")!.to, "/settings/who-approves");
  assert.ok(ids(whatToDo(me(["element.read", "finance.write"]))).includes("approva"));
  assert.match(tutte.find((d) => d.id === "riprendi")!.hint ?? "", /Riprendi/);
});

test("accessi e collegamenti hanno una destinazione diretta per gli amministratori", () => {
  const all = configEntries(me(["*"]));
  for (const [q, id, tab] of [
    ["ruoli", "roles", "roles"],
    ["permessi", "roles", "roles"],
    ["gruppi", "groups", "groups"],
    ["VISIBILITA", "objectAccess", undefined],
    ["chi può approvare", "chiFaCosa", "duties"],
  ]) {
    const first = searchEntries(all, q)[0];
    assert.equal(first.id, id, q);
    assert.deepEqual(first.search, tab && { tab });
  }
  for (const q of ["GitHub Actions", "workflow", "CLI", "collegare pipeline"]) {
    assert.equal(searchEntries(all, q)[0].to, "/settings/links", q);
  }
  const viewer = configEntries(me(["element.read"]));
  assert.ok(!viewer.some((e) => ["roles", "groups", "objectAccess", "collegamenti"].includes(e.id)));
});

// Una persona sola che segue le proprie applicazioni: niente richieste, progetti né conformità.
const solo = { demand: false, projects: false, grc: false, continuity: false, testing: false, discovery: false };

test("con i moduli spenti restano solo voci e domande che servono", () => {
  const entries = ids(configEntries(me(["*"], solo)));
  const gone = ["pianoDocumentale", "modelliPiano", "portal", "coinvolgi", "bodies", "modelliStandard", "indicatori"];
  for (const id of gone) assert.ok(!entries.includes(id), id);
  for (const id of ["people", "processes", "gate", "vulns", "deroghe"]) assert.ok(entries.includes(id), id);
  const questions = ids(whatToDo(me(["*"], solo)));
  for (const id of ["coinvolgi", "fasiPiano", "comitato", "riprendi"]) assert.ok(!questions.includes(id), id);
  // Con tutto acceso ci sono; e basta un modulo fra quelli che usano la pagina.
  const all = ids(configEntries(me(["*"])));
  for (const id of gone) assert.ok(all.includes(id), id);
  assert.ok(ids(configEntries(me(["*"], { ...solo, grc: true }))).includes("bodies"));
});

test("la pagina di un modulo spento non si apre, quella condivisa resta finché un modulo la usa", () => {
  const projectsOff = me(["*"], { projects: false });
  assert.equal(pathOn(projectsOff, "/settings/document-plan"), false);
  assert.equal(pathOn(projectsOff, "/settings/plan-templates"), false);
  const demandOff = me(["*"], { demand: false });
  assert.equal(pathOn(demandOff, "/settings/portal"), false);
  assert.equal(pathOn(demandOff, "/settings/involve"), false);
  assert.equal(pathOn(demandOff, "/settings/waivers"), true);
  assert.equal(pathOn(me(["*"], { demand: false, projects: false, devsecops: false }), "/settings/waivers"), false);
});

test("scadenze e budget non sono impostazioni: fuori dall'indice, trovati cercando", () => {
  const all = configEntries(me(["*"]));
  assert.ok(!all.some((e) => e.to === "/deadlines" || e.to === "/budget"));
  const work = workEntries(me(["element.read"]));
  assert.deepEqual(ids(work), ["scadenze", "budget"]);
  assert.ok(ids(searchEntries([...all, ...work], "scadenze")).includes("scadenze"));
  assert.ok(ids(searchEntries([...all, ...work], "budget")).includes("budget"));
  assert.deepEqual(ids(workEntries(me(["*"], solo))), ["scadenze"]);
});

test("chi gestisce tutto il portale trova la pagina dei suoi testi, chi ne gestisce una voce no", () => {
  const manager = (all: boolean): Me => {
    const x = me(["element.read"]);
    x.active_tenant!.config = [{ area: "portal", all, objects: [] }];
    return x;
  };
  assert.ok(ids(configEntries(manager(true))).includes("progress"));
  assert.ok(!ids(configEntries(manager(false))).includes("progress"));
  assert.ok(ids(configEntries(manager(false))).includes("portal"));
});

test("un iter di approvazione si vede solo con il suo modulo acceso", () => {
  const off = me(["*"], solo);
  for (const area of ["budget", "budget_transfer", "exception", "risk_acceptance", "test_acceptance"])
    assert.equal(approvalOn(off, { area }), false, area);
  assert.equal(approvalOn(off, { area: "vuln_exception" }), true);
  assert.equal(approvalOn(off, { area: "process", type: "change" }), true);
  assert.equal(approvalOn(off, { area: "project_gate", type: "project" }), false);
  assert.equal(approvalOn(me(["*"], { demand: false }), { area: "budget" }), true);
});
