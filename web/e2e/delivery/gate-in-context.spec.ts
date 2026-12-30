// Il gate di rilascio dove si lavora: il pannello sul change, una
// frase sola per l'esito, la prova per versione e istante con «Chiedi override», i link dei motivi verso schede che
// esistono e la pagina delle decisioni con i blocchi aperti in cima. Le regole le prova internal/itest/devsecops_gate_in_context_test.go.
import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

type Decisions = { items: { result: string; environment: string; application: { key: string } }[] };

test("il change ha la scheda «Gate di rilascio», con le versioni collegate", async ({ page }) => {
  await login(page, "admin");
  const slug = "gate-change-" + randomUUID().slice(0, 12);
  await createTenant(page.request, slug, slug);
  const me = await login(page, "admin", slug);
  expect(me.active_tenant?.tenant_id).toBe(me.tenants.find((t) => t.slug === slug)?.tenant_id);
  const env = "prod";
  const policies = "/api/v1/devsecops/gate/policies/";
  const rule = { kind: "change_approved", enabled: true, level: "block", params: { phases: [], require_change: true } };
  for (const target of [env, "collaudo"]) {
    await call(page.request, "PUT", policies + target, {
      mode: "block",
      rules: [rule],
      override_enabled: true,
      override_hours: 24,
    });
  }
  await call(page.request, "POST", "/api/v1/architecture/applications/import", {
    csv: "codice;nome;criticita\nVT;Vendite;media\n",
  });
  const apps = await call<{ items: { key: string }[] }>(page.request, "GET", "/api/v1/architecture/applications");
  const c = await call(page.request, "POST", "/api/v1/changes", { title: uniq("Gate sul change"), class: "Normale" });

  // Senza versioni collegate la scheda non c'è; chi arriva da un collegamento legge perché è vuota.
  await page.goto(`/e/${c.key}`);
  const tab = page.getByRole("tab", { name: "Gate di rilascio" });
  await expect(page.getByRole("tab", { name: "Attività" })).toBeVisible();
  await expect(tab).toHaveCount(0);
  await page.goto(`/e/${c.key}?tab=gate`);
  await expect(page.getByText("Nessuna versione è ancora collegata a questo change")).toBeVisible();

  // Con un rilascio pianificato per quel change: una cella per versione e ambiente, con la frase unica.
  await call(page.request, "POST", "/api/v1/devsecops/release-plans", {
    version: "9.8.7",
    application: apps.items[0].key,
    change: c.number,
    environment: env,
  });
  await page.goto(`/e/${c.key}`);
  await tab.click();
  await expect(page).toHaveURL(/tab=gate/);
  const frase = page.getByTestId("gate-frase").first();
  await expect(frase).toBeVisible();
  await expect(page.getByText("versione 9.8.7").first()).toBeVisible();
  await expect(page.getByText("rilascio pianificato").first()).toBeVisible();
  // una frase sola, non «via libera · in avviso · tutte le regole… · Mostra i motivi (1)».
  await expect(page.getByRole("button", { name: /Mostra i motivi \(/ })).toHaveCount(0);
  await expect(frase).toContainText(/^(✓|!|✕)\s*(Via libera|Bloccato)/);
  // Togliere una regola non deve nascondere le versioni collegate né simulare un via libera.
  await call(page.request, "DELETE", policies + env);
  await page.reload();
  await expect(page.getByTestId("gate-senza-regola")).toBeVisible();
  await expect(page.getByText("versione 9.8.7").first()).toBeVisible();
  await expect(frase).toHaveCount(0);
  await expect(page.getByTestId("gate-prova-apri")).toHaveCount(0);
  // Il pannello valuta al massimo 12 combinazioni e avvisa se il quadro è parziale.
  for (let i = 0; i < 12; i++) {
    await call(page.request, "POST", "/api/v1/devsecops/release-plans", {
      version: "9.9." + i,
      application: apps.items[0].key,
      change: c.number,
      environment: env,
    });
  }
  await page.reload();
  await expect(page.getByTestId("gate-parziale")).toBeVisible();
  await expect(page.getByTestId("gate-senza-regola")).toHaveCount(12);
  await expectNoHorizontalScroll(page);
});

test("applicazione: «Prova per» versione e istante, con «Chiedi override» e a 375 px senza scorrimento", async ({
  page,
}) => {
  await login(page, "admin");
  const d = await call<Decisions>(page.request, "GET", "/api/v1/devsecops/gate/decisions?limit=50");
  test.skip(d.items.length === 0, "nessuna decisione del gate nei dati demo");
  const key = d.items[0].application.key;
  await page.goto(`/e/${key}?tab=gate`);
  await expect(page.getByTestId("gate-frase").first()).toBeVisible();
  await expect(page.getByRole("button", { name: /Mostra i motivi \(/ })).toHaveCount(0);
  // Se non si sa quale versione valutare, non dice «bloccato»: chiede versione e change.
  for (const n of await page.getByTestId("gate-serve-versione").all())
    await expect(n).toContainText("Indica la versione e il change");

  await page.getByTestId("gate-prova-apri").first().click();
  const form = page.getByTestId("gate-prova").first();
  await expect(form.getByLabel("Versione")).toBeVisible();
  await expect(form.getByLabel("Change")).toBeVisible();
  await expect(form.getByLabel("Data e ora")).toBeVisible();
  await form.getByLabel("Versione").fill("99.0.0");
  await form.getByLabel("Data e ora").fill("2026-12-17T21:30");
  await form.getByRole("button", { name: "Prova", exact: true }).click();
  const esito = form.getByTestId("gate-prova-esito");
  await expect(esito).toBeVisible();
  await expect(esito).toContainText("99.0.0");
  await expect(esito.getByTestId("gate-frase")).toContainText(/Via libera|Bloccato/);
  // Se blocca, «Chiedi override» sta anche qui (l'amministratore può chiederlo).
  if ((await esito.getByTestId("gate-frase").textContent())?.includes("Bloccato")) {
    await expect(esito.getByRole("button", { name: "Chiedi override" })).toBeVisible();
  }
  await page.screenshot({ path: "test-results/gate-prova-1440.png", fullPage: true });

  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto(`/e/${key}?tab=gate`);
  await expect(page.getByTestId("gate-frase").first()).toBeVisible();
  await page.getByTestId("gate-prova-apri").first().click();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/gate-prova-375.png", fullPage: true });
});

test("i motivi del gate non rimandano a schede che non esistono", async ({ page }) => {
  await login(page, "admin");
  const d = await call<Decisions>(page.request, "GET", "/api/v1/devsecops/gate/decisions?limit=100");
  const keys = [...new Set(d.items.map((x) => x.application.key))].slice(0, 4);
  test.skip(keys.length === 0, "nessuna decisione del gate nei dati demo");
  const hrefs = new Set<string>();
  for (const key of keys) {
    await page.goto(`/e/${key}?tab=gate`);
    await expect(page.getByTestId("gate-frase").first()).toBeVisible();
    const motivi = page.getByRole("button", { name: "Motivi", exact: true });
    while ((await motivi.count()) > 0) await motivi.first().click(); // ogni clic lo trasforma in «Nascondi»
    for (const a of await page.getByRole("link", { name: "Apri", exact: true }).all())
      hrefs.add((await a.getAttribute("href")) ?? "");
  }
  for (const h of hrefs) {
    // I progetti non hanno né il gate né i requisiti; il change ha la finestra nella scheda «Change» (che si apre da sola).
    expect(h, `link del gate: ${h}`).not.toMatch(/\/e\/PRJ-\d+\?tab=(gate|requisiti)/);
    expect(h, `link del gate: ${h}`).not.toMatch(/\/e\/CHG-\d+\?tab=(requisiti|produzione)/);
  }
});

test("decisioni del gate: pagina propria, blocchi aperti in cima, collegamento da «Pianifica un rilascio»", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/releases?list=1");
  await expect(page.getByRole("region", { name: "Gate di rilascio" })).toHaveCount(0);
  await page.getByTestId("vai-decisioni-gate").click();
  await expect(page).toHaveURL(/\/devsecops\/gate$/);
  await expect(page.getByRole("heading", { level: 1, name: "Decisioni del gate" })).toBeVisible();
  const blocchi = page.getByTestId("gate-blocchi");
  await expect(blocchi).toBeVisible();
  // I blocchi aperti stanno sopra le altre decisioni.
  const altre = page.getByRole("region", { name: "Altre decisioni" });
  await expect(altre).toBeVisible();
  const yb = (await blocchi.boundingBox())!.y;
  const ya = (await altre.boundingBox())!.y;
  expect(yb).toBeLessThan(ya);
  // Una versione bloccata che risulta anche arrivata lo spiega.
  for (const n of await page.getByTestId("gate-nota").all()) await expect(n).not.toBeEmpty();
  await page.screenshot({ path: "test-results/gate-decisioni-1440.png", fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto("/devsecops/gate");
  await expect(page.getByTestId("gate-blocchi")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/gate-decisioni-375.png", fullPage: true });
});
