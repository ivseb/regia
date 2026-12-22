// Azioni pronte: compaiono in «Cosa vuoi fare?» e nell'indice solo a chi può farle (permesso o
// incarico d'area). `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { setLang } from "../src/i18n/core.ts";
import type { Me } from "../src/api/index.ts";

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
const { whatToDo } = await import("../src/configHub/questions.ts");
const { configEntries } = await import("../src/configHub/configIndex.ts");
const { AZIONI, isAction } = await import("../src/pages/guided/readyActionsModel.ts");

type Config = NonNullable<NonNullable<Me["active_tenant"]>["config"]>;
const me = (permissions: string[], config?: Config): Me => ({
  account_id: "a",
  email: "x@demo.test",
  display_name: "X",
  tenants: [],
  active_tenant: { tenant_id: "t", member_id: "m", member_type: "member", permissions, config },
});
const ids = (xs: { id: string }[]) => xs.map((x) => x.id);
const az = (xs: { id: string }[]) => ids(xs).filter((i) => i.startsWith("az"));

test("chi amministra vede tutte le azioni pronte", () => {
  assert.deepEqual(az(whatToDo(me(["*"]))).sort(), ["azCampo", "azDomanda", "azIndietro", "azNorma", "azSla"]);
  assert.deepEqual(az(configEntries(me(["*"]))).sort(), ["azCampo", "azDomanda", "azIndietro", "azNorma", "azSla"]);
});

test("un responsabile d'area vede solo le azioni della sua area", () => {
  const revisioni = me(
    ["element.read"],
    [{ area: "reviews", all: false, objects: [{ area: "reviews", kind: "review_template", key: "q", name: "Q" }] }],
  );
  assert.deepEqual(az(whatToDo(revisioni)), ["azDomanda"]);
  const processi = me(
    ["element.read"],
    [{ area: "processes", all: false, objects: [{ area: "processes", kind: "process", key: "p", name: "P" }] }],
  );
  assert.deepEqual(az(whatToDo(processi)).sort(), ["azCampo", "azIndietro"]);
  assert.deepEqual(az(whatToDo(me(["element.read", "devsecops.admin"]))), ["azSla"]);
  assert.deepEqual(az(whatToDo(me(["element.read", "grc.admin"]))), ["azNorma"]);
  assert.deepEqual(az(whatToDo(me(["element.read"]))), []);
});

test("un modulo spento toglie le sue azioni", () => {
  const senza = {
    ...me(["*"]),
    active_tenant: { ...me(["*"]).active_tenant!, modules: { devsecops: false, grc: false, demand: false } },
  } as Me;
  assert.deepEqual(az(whatToDo(senza)).sort(), ["azCampo", "azIndietro"]);
});

test("i nomi nell'indirizzo sono quelli delle azioni", () => {
  assert.ok(AZIONI.every((n) => isAction(n)));
  assert.equal(isAction("involve"), false);
});
