// Da dove si comincia senza applicazioni (src/lib/firstApplication.ts): un pulsante c'è solo per chi può usarlo.
import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import type { Me } from "../src/api/index.ts";

registerHooks({
  resolve(specifier, context, next) {
    if (specifier === "./api" && context.parentURL?.endsWith("/src/modules.ts"))
      return { url: "data:text/javascript,export const call = () => { throw new Error('api'); };", shortCircuit: true };
    return next(specifier, context);
  },
});
const { firstStep, namesContacts } = await import("../src/lib/firstApplication.ts");

const me = (permissions: string[], modules: Record<string, boolean> = {}, menu_profile = ""): Me =>
  ({ active_tenant: { permissions, modules, menu_profile } }) as unknown as Me;

test("registra chi gestisce il catalogo, accende il modulo chi amministra, gli altri sanno a chi tocca", () => {
  assert.equal(firstStep(me(["*"])), "register");
  assert.equal(firstStep(me(["architecture.write"])), "register");
  assert.equal(firstStep(me(["element.read"])), "ask");
  const off = { architecture: false };
  assert.equal(firstStep(me(["*"], off)), "enable");
  assert.equal(firstStep(me(["tenant.admin"], off)), "enable");
  assert.equal(firstStep(me(["architecture.write"], off)), "ask");
});

test("il referente di un team lo indica chi gestisce i team, se la pagina dei team è aperta", () => {
  assert.equal(namesContacts(me(["architecture.write"])), true);
  assert.equal(namesContacts(me(["element.read"])), false);
  assert.equal(namesContacts(me(["*"], { work: false })), false);
  assert.equal(namesContacts(me(["architecture.write"], {}, "auditor")), false);
});
