import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { createTenant, login } from "../fixtures";
import type { Rilascio } from "../../src/api/panelsApi";
import type { ReleaseGate, ReleaseGateItem } from "../../src/api/gateApi";

// Fotografia sintetica isolata nel browser. Nessuna modifica alle regole del tenant.
function release(change: string, waiting: string[], installed: string[] = []): Rilascio {
  return {
    key: change,
    change_id: change,
    title: `Pagamenti · ${change}`,
    change,
    provisional: false,
    request: null,
    planned_for: null,
    at: "2026-12-01T10:00:00Z",
    assets: [],
    expected: [],
    missing: [],
    done: false,
    certified_at: null,
    cert_path: "",
    before: null,
    after: null,
    components: [
      {
        service_id: "1",
        service: "gateway",
        application_ref: "ACME",
        application: "Acme",
        release_id: "",
        from: "0.9",
        to: "1.0",
        state: "approved",
        before: null,
        after: null,
        proofs: [{ key: "tests", ok: true, state: "passed" }],
        installed,
        waiting,
        elsewhere: [],
        planned: "",
      },
    ],
    phases: [
      { key: "prepared", done: 1, at: null },
      { key: "approved", done: 1, at: null },
      { key: "installed", done: installed.length ? 0.5 : 0, at: null },
    ],
  };
}

function outcome(item: ReleaseGateItem, blocked: boolean): ReleaseGate {
  return {
    check_id: item.check_id,
    check_status: "evaluated",
    application: { id: "1", key: "ARC-1", code: "ACME", title: "Acme", url: "" },
    version: item.version,
    environment: item.environment!,
    installed: !!item.installed,
    production: true,
    mode: "block",
    result: blocked ? "fail" : "pass",
    blocked,
    summary: "",
    recorded: item.installed ? { outcome: "pass", change: item.change, at: "2026-12-01T10:00:00Z" } : undefined,
    reasons: blocked
      ? [
          {
            rule: "1",
            kind: "change_approved",
            label: "Change autorizzato",
            status: "fail",
            message: "Autorizzazione mancante per " + item.change,
          },
        ]
      : [],
  };
}

async function setup(page: Page, groups: Rilascio[]) {
  // Le modifiche contemporanee delle altre suite pubblicano eventi SSE sulla demo.
  // Una propria organizzazione rende misurabili le richieste della sola riprova.
  const slug = "gate-isolato-" + randomUUID().slice(0, 12);
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  await login(page, "admin", slug);
  await page.route("**/api/v1/devsecops/release-board*", (route) =>
    route.fulfill({
      json: {
        groups,
        plans: [],
        unreleased: [],
        certifications: [],
        can_certify: false,
        can_plan: false,
        truncated: false,
      },
    }),
  );
}

test("lo stesso componente sugli stessi ambienti resta distinto per change durante la verifica e a esiti invertiti", async ({
  page,
}) => {
  await setup(page, [release("CHG-A", ["prod-b"], ["prod-a"]), release("CHG-B", ["prod-b"])]);
  let respond!: () => void;
  const wait = new Promise<void>((resolve) => {
    respond = resolve;
  });
  await page.route("**/api/v1/devsecops/gate/release", async (route) => {
    const { items }: { items: ReleaseGateItem[] } = route.request().postDataJSON();
    await wait;
    await route.fulfill({
      json: {
        items: items.map((item) => outcome(item, item.change === "CHG-A" && !item.installed)).reverse(),
        can_configure: false,
      },
    });
  });
  await page.goto("/releases");
  const a = page.getByTestId("rilascio").first();
  const b = page.getByTestId("rilascio").nth(1);
  try {
    await expect(a.getByTestId("gate-attesa")).toBeVisible();
    await expect(b.getByTestId("gate-attesa")).toBeVisible();
    await expect(a.getByTestId("stato-rilascio")).toContainText("prod-b");
    await expect(a.getByTestId("gate-copertura")).not.toContainText("Gate superato");
  } finally {
    respond();
  }
  await expect(a.getByTestId("gate-copertura")).toContainText("2 su 2");
  await expect(a.getByTestId("gate-bloccato")).toContainText("prod-b");
  await expect(a.getByTestId("gate-installata")).toContainText("prod-a");
  await expect(b.getByTestId("gate-copertura")).toContainText("Gate superato");
  await expect(b.getByTestId("rilascio-bloccato-gate")).toHaveCount(0);
  await page.screenshot({ path: "test-results/gate-rilasci-per-change.png", fullPage: true });
});

test("l'ultima di 61 destinazioni è bloccata e la riprova ripete solo il lotto in errore", async ({ page }) => {
  await setup(page, [
    release(
      "CHG-C",
      Array.from({ length: 61 }, (_, i) => "prod-" + (i + 1)),
    ),
  ]);
  const sizes: number[] = [];
  let failed = false;
  await page.route("**/api/v1/devsecops/gate/release", async (route) => {
    const { items }: { items: ReleaseGateItem[] } = route.request().postDataJSON();
    sizes.push(items.length);
    if (items.length === 1 && !failed) {
      failed = true;
      return route.fulfill({ status: 503, json: { detail: "Gate non disponibile" } });
    }
    await route.fulfill({
      json: {
        items: items.map((item) => outcome(item, item.environment === "prod-61")),
        can_configure: false,
      },
    });
  });
  await page.goto("/releases");
  await expect(page.getByTestId("gate-indisponibile")).toBeVisible();
  await expect(page.getByTestId("gate-copertura")).toContainText("60 su 61");
  await expect(page.getByTestId("gate-copertura")).not.toContainText("Gate superato");
  await page.getByTestId("gate-riprova").click();
  await expect(page.getByTestId("gate-copertura")).toContainText("61 su 61");
  await expect(page.getByTestId("gate-bloccato")).toContainText("prod-61");
  await expect(page.getByTestId("gate-riprova")).toHaveCount(0);
  expect(sizes.sort((a, b) => a - b)).toEqual([1, 1, 60]);
});

test("CHG-6 separa l'arrivo storico dalla versione corrente e dalla nuova verifica", async ({ page }) => {
  const group = release("CHG-6", []);
  const gateway = group.components[0];
  gateway.to = "3.10.0";
  gateway.elsewhere = ["QA"];
  gateway.replaced = [{ environment: "prod", version: "3.9.0", since: "2026-12-11T09:00:00Z" }];
  group.components.push({
    ...gateway,
    service_id: "2",
    service: "polizze",
    to: "7.6.0",
    installed: ["prod"],
    elsewhere: [],
    replaced: [],
  });
  await setup(page, [group]);
  await page.route("**/api/v1/devsecops/gate/release", async (route) => {
    const { items }: { items: ReleaseGateItem[] } = route.request().postDataJSON();
    await route.fulfill({ json: { items: items.map((x) => outcome(x, !x.installed)) } });
  });
  await page.goto("/releases");
  await expect(page.getByTestId("stato-rilascio")).toContainText("1 su 2");
  const history = page.getByTestId("rilascio-sostituito");
  await expect(history).toContainText("3.10.0");
  await expect(history).toContainText("3.9.0");
  await expect(history).toContainText("UAT");
  await expect(page.getByTestId("rilascio")).toContainText("QA");
  await expect(page.getByTestId("rilascio")).toContainText("Autorizzazione mancante per CHG-6");
  await page.screenshot({ path: "test-results/chg-6-sostituzione.png", fullPage: true });
});

test("i rilasci stanno sotto chi deve muoversi; per quelli conclusi il gate si chiede solo aprendoli", async ({
  page,
}) => {
  const done = release("CHG-FATTO", [], ["prod"]);
  done.done = true;
  done.phases[2].done = 1;
  const big = release("CHG-GRANDE", ["prod"]);
  big.components = Array.from({ length: 40 }, (_, i) => ({
    ...big.components[0],
    service_id: "s" + i,
    service: "parte-" + i,
  }));
  const waiting = release("CHG-FIRMA", ["prod"]);
  waiting.phases[1].done = 0;
  waiting.missing = [{ code: "approval", names: [] }];
  await setup(page, [release("CHG-FERMO", ["prod"]), big, waiting, release("CHG-LIBERO", ["prod"]), done]);
  const asked = new Set<string>();
  await page.route("**/api/v1/devsecops/gate/release", async (route) => {
    const { items }: { items: ReleaseGateItem[] } = route.request().postDataJSON();
    for (const x of items) asked.add(x.change ?? "");
    await route.fulfill({
      json: { items: items.map((x) => outcome(x, x.change === "CHG-FERMO")), can_configure: false },
    });
  });
  await page.goto("/releases");
  const row = (change: string) => page.getByTestId("rilascio").filter({ hasText: change });
  await expect(page.getByTestId("turn-approve")).toContainText("Fai approvare il change CHG-FIRMA");
  // Un rilascio che il gate ferma non dice «installa»: dice che cosa lo ferma.
  await expect(row("CHG-FERMO")).toContainText("Fermo al gate: Change autorizzato");
  await expect(row("CHG-FERMO")).not.toContainText("Installa");
  await expect(row("CHG-LIBERO")).toContainText("Installa");
  await expect(row("CHG-LIBERO")).toContainText("Gate superato");
  await expect(row("CHG-FATTO")).toHaveCount(0);
  expect([...asked].sort()).toEqual(["CHG-FERMO", "CHG-FIRMA", "CHG-GRANDE", "CHG-LIBERO"]);
  // Centinaia di componenti: i primi, gli altri a richiesta.
  await row("CHG-GRANDE").locator("summary").first().click();
  await expect(row("CHG-GRANDE").locator("tbody tr")).toHaveCount(10);
  await row("CHG-GRANDE").getByRole("button", { name: "Mostra altri 30" }).click();
  await expect(row("CHG-GRANDE").locator("tbody tr")).toHaveCount(40);
  await page.getByTestId("turn-done").getByRole("button", { name: "Mostra", exact: true }).click();
  await row("CHG-FATTO").locator("summary").first().click();
  await expect(row("CHG-FATTO").getByTestId("gate-installata")).toContainText("gate superato");
  expect(asked.has("CHG-FATTO")).toBe(true);
});
