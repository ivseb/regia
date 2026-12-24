// Quali pagine restano aperte con i moduli spenti (src/modules.ts). `pnpm test` (node:test).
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
const { pathOn } = await import("../src/modules.ts");

const me = (modules: Record<string, boolean>): Me => ({
  account_id: "a",
  email: "x@demo.test",
  display_name: "X",
  tenants: [],
  active_tenant: { tenant_id: "t", member_id: "m", member_type: "member", permissions: ["*"], modules },
});

test("lo strumento dei test si collega finché serve ai test o a DevSecOps, gli altri solo con DevSecOps", () => {
  for (const devsecops of [true, false])
    for (const testing of [true, false]) {
      const m = me({ devsecops, testing });
      const on = `devsecops ${devsecops}, testing ${testing}`;
      assert.equal(pathOn(m, "/settings/integrations/alm"), devsecops || testing, on);
      for (const other of ["github", "gitlab", "gitea", "servicenow", "sonar"])
        assert.equal(pathOn(m, `/settings/integrations/${other}`), devsecops, `${other}: ${on}`);
    }
});
