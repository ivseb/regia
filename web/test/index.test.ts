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
const { configEntries, searchEntries } = await import("../src/configHub/configIndex.ts");
const { whatToDo } = await import("../src/configHub/questions.ts");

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
  assert.equal(ro("budget"), true);
  assert.equal(ro("risks"), true);
  // Gli spazi dei documenti li crea chi scrive.
  assert.equal(ro("spaces"), false);
  // Le voci senza permessi di modifica separati non sono mai in sola lettura.
  assert.equal(ro("look"), false);

  const pmo = configEntries(me(["element.read", "element.write", "portfolio.admin"]));
  assert.equal(pmo.find((e) => e.id === "scorecard")!.readOnly, false);
  assert.equal(pmo.find((e) => e.id === "budget")!.readOnly, true);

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
