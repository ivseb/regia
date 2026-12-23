import assert from "node:assert/strict";
import { test } from "node:test";
import type { External, Use } from "../src/api/externalsApi.ts";
import {
  asking,
  canAccept,
  canWriteAway,
  externalsByState,
  externalsWithin,
  openGaps,
  retirement,
  validateExternals,
} from "../src/lib/externals.ts";

const use = (x: Partial<Use>): Use => ({ title: "Portale clienti", key: "APP-1", area_id: "a1", ...x }) as Use;
const ext = (x: Partial<External>): External =>
  ({
    name: "Accessi",
    addresses: [],
    loose: [],
    uses: [],
    gaps: [],
    state: "ok",
    way: "call",
    ask: null,
    ...x,
  }) as External;

test("i parametri sconosciuti si ignorano", () => {
  assert.deepEqual(validateExternals({ q: "", area: "a1", way: "boh", mine: "1" }), {
    q: undefined,
    area: "a1",
    way: undefined,
    mine: true,
  });
});

test("si cerca per applicazione, indirizzo e dato, e si restringe per area", () => {
  const items = [
    ext({ id: "1", uses: [use({})], addresses: ["login.vendor.com"] }),
    ext({ id: "2", name: "Mappe", data: "posizione", way: "page", yours: true }),
  ];
  const ids = (s: Parameters<typeof externalsWithin>[1]) => externalsWithin(items, s).map((x) => x.id);
  assert.deepEqual(ids({ q: "portale" }), ["1"]);
  assert.deepEqual(ids({ q: "vendor.com" }), ["1"]);
  assert.deepEqual(ids({ q: "posizione" }), ["2"]);
  assert.deepEqual(ids({ area: "a1" }), ["1"]);
  assert.deepEqual(ids({ way: "page" }), ["2"]);
  assert.deepEqual(ids({ mine: true }), ["2"]);
});

test("prima ciò che chiede qualcosa, e i gruppi vuoti non si mostrano", () => {
  const groups = externalsByState([ext({ state: "ours" }), ext({ state: "fix" }), ext({ state: "new" })]);
  assert.deepEqual(
    groups.map((g) => g.state),
    ["new", "fix", "ours"],
  );
});

test("che cosa si può fare dipende da che cosa manca", () => {
  const outside = ext({ state: "fix", gaps: [{ code: "outside", accepted: false }] });
  assert.equal(canWriteAway(outside), false);
  assert.equal(canAccept(outside), true);
  // Una scadenza letta dal registro dei fornitori si cambia là.
  const expiring = (from_registry: boolean) =>
    ext({ gaps: [{ code: "expiring", accepted: false }], agreement: { from_registry } as External["agreement"] });
  assert.equal(canWriteAway(expiring(false)), true);
  assert.equal(canWriteAway(expiring(true)), false);
  const back = ext({ state: "fix", gaps: [{ code: "back", accepted: false }] });
  assert.equal(canAccept(back), false);
  assert.deepEqual(
    openGaps(
      ext({
        gaps: [
          { code: "owner", accepted: true },
          { code: "data", accepted: false },
        ],
      }),
    ),
    ["data"],
  );
});

test("una richiesta aspetta finché manca qualcosa", () => {
  const ask = { to: "Ada", to_you: false, by: "Ugo", at: null, message: "", settled_at: null };
  assert.equal(asking(ext({ state: "new", ask })), true);
  assert.equal(asking(ext({ state: "retired", ask })), false);
  assert.equal(asking(ext({ state: "fix", ask: { ...ask, settled_at: "2026-12-01" } })), false);
});

test("tolto a parole, in attesa di un controllo, confermato", () => {
  assert.equal(retirement(ext({ found: false })), "said");
  assert.equal(retirement(ext({ found: true, still_found: true })), "waits");
  assert.equal(retirement(ext({ found: true, still_found: false })), "checked");
});
