import { test } from "node:test";
import assert from "node:assert/strict";
import {
  detailChecks,
  gateBatches,
  gateCoverage,
  gateIndex,
  releaseChecks,
} from "../src/pages/devsecops/releaseGateChecks.ts";
import type { ReleaseGate, ReleaseGateItem, ReleaseGateReply } from "../src/api/gateApi.ts";
import type { Componente } from "../src/api/panelsApi.ts";

const component = (o: Partial<Componente> = {}): Componente => ({
  service_id: "1",
  service: "gateway",
  application_ref: "ACME",
  application: "Acme",
  release_id: "",
  from: "",
  to: "1.0",
  state: "candidate",
  before: null,
  after: null,
  proofs: [],
  planned: "",
  installed: [],
  waiting: ["prod-a"],
  elsewhere: [],
  ...o,
});
function evaluated(item: ReleaseGateItem, blocked = false): ReleaseGate {
  return {
    check_id: item.check_id,
    check_status: "evaluated",
    application: { id: "1", key: "ARC-1", code: "ACME", title: "Acme", url: "" },
    version: item.version,
    environment: item.environment || "prod",
    installed: !!item.installed,
    production: true,
    mode: "block",
    result: blocked ? "fail" : "pass",
    blocked,
    summary: "",
    reasons: [],
    recorded: item.installed ? { outcome: "pass", at: "2026-12-01T10:00:00Z", change: item.change } : undefined,
  };
}

const success = (items: ReleaseGateReply[], refetch = () => {}) => ({
  data: { items, can_configure: false },
  status: "success" as const,
  refetch,
});

test("una sola versione per due change, servizi e ambienti distinti anche a risposte invertite", () => {
  const a = releaseChecks({ change: "CHG-A", components: [component(), component({ service: "claims" })] }, 0);
  const b = releaseChecks({ change: "CHG-B", components: [component({ waiting: ["prod-b", "prod-a"] })] }, 1);
  const items = [...a, ...b];
  const index = gateIndex(gateBatches(items), [success(items.map((item, i) => evaluated(item, i === 1)).reverse())]);
  assert.equal(gateCoverage(a, index).blocked, true);
  assert.equal(gateCoverage(a, index).gates.find((g) => g.blocked)?.service, "claims");
  assert.equal(gateCoverage(b, index).blocked, false);
  assert.deepEqual(
    gateCoverage(b, index).gates.map((g) => g.environment),
    ["prod-b", "prod-a"],
  );
});

test("in un rilascio parziale l'installazione e le destinazioni in attesa sono verificate separatamente", () => {
  const items = releaseChecks(
    {
      change: "CHG-A",
      components: [
        component({
          installed: ["Prod-A", "prod-B"],
          waiting: ["prod-b", "prod-C", "prod-C"],
          elsewhere: ["qa"],
        }),
      ],
    },
    0,
  );
  assert.deepEqual(
    items.map((c) => [c.environment, c.installed]),
    [
      ["Prod-A", true],
      ["prod-B", true],
      ["prod-C", false],
    ],
  );
  const index = gateIndex(gateBatches(items), [success(items.map((c) => evaluated(c, !c.installed)))]);
  assert.equal(gateCoverage(items, index).blocked, true);
  assert.equal(gateCoverage(items, index).gates.length, 3);
});

for (const n of [59, 60, 61]) {
  test(`${n} destinazioni, blocco soltanto sull'ultima`, () => {
    const items = releaseChecks(
      { change: "CHG-A", components: [component({ waiting: Array.from({ length: n }, (_, i) => "prod-" + i) })] },
      0,
    );
    const batches = gateBatches(items);
    assert.deepEqual(
      batches.map((part) => part.length),
      n > 60 ? [60, 1] : [n],
    );
    const coverage = gateCoverage(
      items,
      gateIndex(
        batches,
        batches.map((part) => success(part.map((item) => evaluated(item, item === items.at(-1))))),
      ),
    );
    assert.equal(coverage.gates.length, n);
    assert.equal(coverage.blocked, true);
    assert.equal(coverage.gates.at(-1)?.environment, "prod-" + (n - 1));
  });
}

test("un errore parziale non nasconde il blocco e la riprova riparte dal solo lotto mancante", () => {
  const items = releaseChecks(
    { change: "CHG-A", components: [component({ waiting: Array.from({ length: 62 }, (_, i) => "prod-" + i) })] },
    0,
  );
  const batches = gateBatches(items);
  let retried = 0;
  const first = success(
    batches[0].map((item, i) => evaluated(item, i === 0)),
    () => assert.fail("primo lotto già completo"),
  );
  const pending = {
    status: "pending" as const,
    refetch: () => {
      retried++;
    },
  };
  const partial = gateCoverage(items, gateIndex(batches, [first, pending]));
  assert.equal(partial.pending, 2);
  assert.equal(partial.blocked, true);
  assert.equal(partial.retry, undefined);
  const failed = gateCoverage(items, gateIndex(batches, [first, { ...pending, status: "error" }]));
  assert.equal(failed.blocked, true);
  assert.equal(failed.unavailable, 2);
  failed.retry!();
  assert.equal(retried, 1);
});

test("nessun via libera implicito con esiti assenti, non applicabili, duplicati o incoerenti", () => {
  const items = releaseChecks(
    {
      change: "",
      components: [component({ waiting: ["a", "b", "c", "d", "e", "f"] }), component({ application_ref: null })],
    },
    0,
  );
  const batches = gateBatches(items);
  assert.equal(batches[0].length, 6);
  const index = gateIndex(batches, [
    success([
      { ...evaluated(items[0]), check_status: "no_policy" },
      { ...evaluated(items[1]), check_status: "unavailable" },
      evaluated(items[2]),
      evaluated(items[2]),
      { ...evaluated(items[3]), environment: "altro" },
      { ...evaluated(items[4]), version: "2.0" },
    ]),
  ]);
  const coverage = gateCoverage(items, index);
  assert.equal(coverage.gates.length, 0);
  assert.equal(coverage.unavailable, 6);
  assert.equal(coverage.noPolicy, 1);
  assert.equal(coverage.checks.at(-1)?.status, "incomplete");
});

test("in assenza di destinazioni esplicite il server può risolvere la produzione predefinita", () => {
  const items = releaseChecks({ change: "", components: [component({ waiting: [] })] }, 0);
  assert.equal(items.length, 1);
  assert.equal(items[0].environment, undefined);
  const coverage = gateCoverage(items, gateIndex(gateBatches(items), [success([evaluated(items[0])])]));
  assert.equal(coverage.gates[0].environment, "prod");
});

test("una versione che cambia solo per maiuscole non può ricevere la valutazione di un'altra", () => {
  const items = releaseChecks({ change: "CHG-D", components: [component({ to: "v1-RC" })] }, 0);
  const target = items[0];
  const coverage = gateCoverage(
    items,
    gateIndex(gateBatches(items), [success([{ ...evaluated(target), version: "v1-rc" }])]),
  );
  assert.equal(coverage.gates.length, 0);
  assert.equal(coverage.unavailable, 1);
});

test("avviso e decisione storica assente non equivalgono a un via libera", () => {
  const items = releaseChecks({ change: "CHG-D", components: [component({ installed: ["prod-b"] })] }, 0);
  const index = gateIndex(gateBatches(items), [
    success([
      { ...evaluated(items[0]), recorded: undefined, accepted: { how: "no_decision" } },
      { ...evaluated(items[1]), result: "warn" },
    ]),
  ]);
  assert.equal(gateCoverage([items[0]], index).unrecorded, 1);
  assert.equal(gateCoverage([items[1]], index).warning, true);
});

test("la sola pubblicazione non prova il deploy, ogni arrivo in produzione ha il suo storico", () => {
  const release = { version: "2.0", environment: "", change_number: "CHG-A", application_id: "app" } as never;
  assert.equal(detailChecks({ release })[0].installed, false);
  const items = detailChecks({
    release,
    arrived: [
      { environment: "qa", production: false },
      { environment: "prod-a", production: true, change: "CHG-A" },
      { environment: "prod-b", production: true, change: "CHG-A" },
      { environment: "prod-c", production: true, change: "CHG-B" },
    ] as never,
  });
  assert.deepEqual(
    items.map((item) => [item.environment, item.installed]),
    [
      ["prod-a", true],
      ["prod-b", true],
    ],
  );
  assert.deepEqual(detailChecks({ release, plan: { status: "cancelled" } as never }), []);
});

test("una versione sostituita conserva il riferimento, il gate valuta una nuova installazione", () => {
  const c = component({
    to: "3.10.0",
    waiting: [],
    elsewhere: ["QA"],
    replaced: [{ environment: "prod", version: "3.9.0", since: "2026-12-01T10:00:00Z" }],
  });
  const a = component({ service: "polizze", to: "7.6.0", installed: ["prod"], waiting: [] });
  const checks = releaseChecks({ change: "CHG-6", components: [c, a] }, 0);
  assert.deepEqual(
    checks.map((x) => [x.service, x.version, x.environment, x.installed]),
    [
      ["gateway", "3.10.0", "prod", false],
      ["polizze", "7.6.0", "prod", true],
    ],
  );
});
