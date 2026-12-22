// Campagne con ricette e Renovate governato (internal/modules/devsecops/remedy/campaigns.go e renovate.go,
// pages/vulnerabilities/VulnCampaigns.tsx, RenovatePolicyEditor.tsx e RenovateService.tsx): la stessa CVE critica
// su due servizi. Dalla vista per CVE l'amministratore apre una campagna con una ricetta nuova; la
// campagna parte con due servizi «da fare» e la scadenza di 48 ore. Il correttore manda un override
// su uno dei due: il servizio avanza e la strada si segnala come peggiore della ricetta. Renovate
// manda un aggiornamento che tocca il pacchetto bloccato dalla correzione: nel dettaglio
// dell'applicazione è in rosso, con la configurazione generata nei dettagli tecnici. La campagna si
// chiude solo con una nota, perché non tutti i servizi sono chiusi.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, login, scegli, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA dentro un elemento. */
async function axeSerious(page: Page, selector: string): Promise<{ id: string; targets: string[][] }[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async (sel) => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(sel, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  }, selector);
}

test("campagne: aperta dalla CVE, bersagli che avanzano, strada peggiore, Renovate in rosso, chiusura con nota", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "7").slice(0, 5);
  const cve = `CVE-2026-7${digits}`;
  const code = `CM${tag}`;
  const name = uniq("Negozio");
  const svcA = `negozio-api-${tag.toLowerCase()}`;
  const svcB = `negozio-web-${tag.toLowerCase()}`;

  // --- Dati: un'applicazione a criticità media con due servizi in produzione e la stessa CVE critica.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${name};media;no;personali;Team ${code};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const at = new Date(Date.now() - 36 * 3_600_000).toISOString();
  for (const svc of [svcA, svcB]) {
    const service = { name: svc, repository: `negozio/${svc}`, application: code };
    await call(ci, "POST", "/api/v1/devsecops/releases", {
      format: "regia.devsecops/v1",
      service,
      version: "2.0.0",
      environment: "prod",
      at,
    });
    await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
      format: "regia.devsecops/v1",
      service,
      version: "2.0.0",
      scanner: "grype",
      scanned_at: at,
      vulnerabilities: [
        { id: cve, severity: "critical", package: "express", version: "4.19.2", fixed_in: "4.21.0", layer: "app" },
      ],
    });
  }
  await expect
    .poll(
      async () => (await call<{ total: number }>(req, "GET", `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`)).total,
      { timeout: 20_000 },
    )
    .toBe(2);

  // --- Dalla vista per CVE: «Apri una campagna» con una ricetta nuova.
  await login(page, "admin");
  await page.goto(`/devsecops/vulnerabilities?view=cve&cve=${cve}`);
  const box = page.getByTestId("campagne-cve");
  await box.getByRole("button", { name: "Apri una campagna" }).click();
  const dlg = page.getByRole("dialog", { name: `Nuova campagna per ${cve}` });
  await expect(dlg.getByLabel("Nome della campagna")).toHaveValue(`${cve} in express`);
  await expect(dlg).toContainText("48 ore dalla prima rilevazione critica");
  const due = dlg.locator('input[type="datetime-local"]');
  const ms = await due.evaluate((e) => new Date((e as HTMLInputElement).value).getTime());
  expect(Math.abs(ms - Date.parse(at) - 48 * 3_600_000)).toBeLessThan(60_000);
  await expect(dlg).toContainText(/Restano (11|12) h/);
  // Una ricetta nuova: se una prova precedente ne ha lasciata una su express, il modulo la propone.
  await scegli(dlg.getByRole("combobox", { name: "Ricetta" }), { value: "new" });
  await dlg.getByLabel("Versione sicura").fill("4.21.0");
  await dlg.getByLabel("Note per i team").fill("Aggiornare express direttamente, senza override.");
  await dlg.getByRole("button", { name: "Apri la campagna" }).click();

  // --- La campagna: l'indirizzo la ricorda; due servizi da fare, la ricetta, scadenza a 48 ore dalla prima rilevazione.
  await expect(page).toHaveURL(/view=campaigns.*cmp=CMP-\d+|cmp=CMP-\d+.*view=campaigns/);
  const cmp = new URL(page.url()).searchParams.get("cmp")!;
  const riga = page.getByTestId("riga-campagna").filter({ hasText: cmp });
  await expect(riga).toHaveCount(1);
  await expect(riga).toContainText("0 su 2 chiusi (0%)");
  await expect(riga).toContainText("48 ore dalla prima rilevazione critica");
  const det = riga.getByTestId("dettaglio-campagna");
  await expect(det.getByTestId("ricetta")).toContainText("Portare express almeno alla versione 4.21.0.");
  await expect(det.getByTestId("ricetta")).toContainText("Aggiornare la dipendenza diretta");
  await expect(det.getByTestId("bersaglio")).toHaveCount(2);
  await expect(det.locator(`[data-servizio="${svcA}"] [data-stato]`)).toHaveAttribute("data-stato", "todo");
  await expect(det.locator(`[data-servizio="${svcB}"] [data-stato]`)).toHaveAttribute("data-stato", "todo");
  // I dettagli tecnici sono chiusi.
  const technical = det.getByTestId("dettagli-tecnici");
  await expect(technical.getByText("Come si calcola")).toBeHidden();
  await technical.getByText("Dettagli tecnici").click();
  await expect(technical).toContainText("direct");

  await networkStalled(page);
  expect(
    await axeSerious(page, '[data-testid="dettaglio-campagna"]'),
    "accessibilità del dettaglio della campagna",
  ).toEqual([]);

  // --- Il correttore forza express con un override su negozio-web: avanza, ma con una strada peggiore.
  const serviceB = { name: svcB, repository: `negozio/${svcB}`, application: code };
  await call(ci, "POST", "/api/v1/devsecops/fix-attempts", {
    format: "regia.devsecops/v1",
    service: serviceB,
    ref: "fix/express",
    base_version: "2.0.0",
    version: "2.0.1",
    status: "ready",
    engine: "correttore",
    changes: [{ package: "express", from: "4.19.2", to: "4.21.0", strategy: "override", parent: "body-parser" }],
    checks: [{ name: "test", before: "passed", after: "passed" }],
    fixed: [cve],
  });
  // Renovate: un aggiornamento che tocca express, bloccato dalla correzione appena arrivata.
  await call(ci, "POST", "/api/v1/devsecops/dependency-updates", {
    format: "regia.devsecops/v1",
    service: serviceB,
    engine: "renovate",
    updates: [
      {
        ref: "renovate/express-4.x",
        title: "Aggiorna express alla 4.20.0",
        url: `https://git.example.test/negozio/${svcB}/pull/12`,
        update_type: "minor",
        opened_at: new Date(Date.now() - 3 * 86_400_000).toISOString(),
        packages: [{ name: "express", from: "4.19.2", to: "4.20.0" }],
      },
      {
        ref: "renovate/lodash-4.x",
        title: "Aggiorna lodash alla 4.17.22",
        update_type: "patch",
        packages: [{ name: "lodash", from: "4.17.21", to: "4.17.22" }],
      },
    ],
  });
  await ci.dispose();

  await page.reload();
  const det2 = page.getByTestId("riga-campagna").filter({ hasText: cmp }).getByTestId("dettaglio-campagna");
  const b = det2.locator(`[data-servizio="${svcB}"]`);
  await expect(b.locator("[data-stato]")).not.toHaveAttribute("data-stato", "todo");
  await expect(b).toContainText(/FX-\d+/);
  await expect(b.getByTestId("strada-peggiore")).toContainText("Forzare la versione (override)");
  await expect(page.getByTestId("riga-campagna").filter({ hasText: cmp })).toContainText(
    "1 con una strada peggiore della ricetta",
  );

  // --- Chiudere con un servizio ancora aperto chiede il perché.
  await det2.getByRole("button", { name: "Chiudi la campagna" }).click();
  const chiudi = page.getByRole("dialog", { name: `Chiudere ${cmp}` });
  await expect(chiudi).toContainText("2 servizi non sono ancora chiusi");
  await expect(chiudi.getByRole("button", { name: "Chiudi la campagna" })).toBeDisabled();
  await chiudi.getByLabel("Perché si chiude").fill("Prova: chiusa per passare alla prossima ondata.");
  await chiudi.getByRole("button", { name: "Chiudi la campagna" }).click();
  await expect(page.getByRole("status").filter({ hasText: `Campagna ${cmp} chiusa.` })).toBeVisible();
  await expect(page.getByTestId("riga-campagna").filter({ hasText: cmp })).toHaveCount(0);
  await page.getByRole("group", { name: "Stato delle campagne" }).getByRole("button", { name: "Chiuse" }).click();
  await expect(page.getByTestId("riga-campagna").filter({ hasText: cmp })).toContainText(/chiusa (il |l')/);

  // --- Renovate nel dettaglio dell'applicazione: l'aggiornamento di express è in rosso e viene prima.
  const ups = await call<{ items: { service_id: string; ref: string; risk: string }[] }>(
    req,
    "GET",
    `/api/v1/devsecops/dependency-updates?service=${svcB}`,
  );
  expect(ups.items.find((u) => u.ref === "renovate/express-4.x")?.risk).toBe("locked");
  const view = await call<{ application_key: string }>(
    req,
    "GET",
    `/api/v1/devsecops/renovate/services/${ups.items[0].service_id}`,
  );
  await req.dispose();
  await page.goto(`/e/${view.application_key}?tab=production`);
  const rnv = page.getByTestId("renovate-servizio");
  await scegli(rnv.getByRole("combobox", { name: "Servizio" }), svcB);
  const primo = rnv.getByTestId("aggiornamento").first();
  await expect(primo).toHaveAttribute("data-rischio", "locked");
  await expect(primo).toContainText("Aggiorna express alla 4.20.0");
  await expect(primo).toContainText("aperto da 3 giorni");
  await expect(primo).toContainText(/Tocca express, fermo per la correzione FX-\d+/);
  await expect(rnv).toContainText("1 da guardare");
  // La configurazione generata sta nei dettagli tecnici e ferma express.
  const generato = rnv.getByTestId("renovate-generato");
  await expect(generato).toBeHidden();
  await rnv.getByTestId("renovate-tecnici").getByText("Dettagli tecnici").click();
  await expect(generato).toContainText('"matchPackageNames": [');
  await expect(generato).toContainText('"express"');

  // --- Tutti gli aggiornamenti in un posto: Sviluppo → Aggiornamenti e immagini, una riga per servizio.
  await rnv.getByRole("link", { name: "Gli aggiornamenti di tutte le applicazioni" }).click();
  await expect(page).toHaveURL(/\/devsecops\/development\?view=updates/);
  const aggiornamenti = page.getByTestId("tabella-aggiornamenti").getByRole("row").filter({ hasText: svcB });
  await expect(aggiornamenti).toContainText("Renovate");
  await aggiornamenti.getByText("2 proposte aperte").click();
  await expect(aggiornamenti.getByRole("link", { name: "Aggiorna express alla 4.20.0" })).toHaveAttribute(
    "href",
    `https://git.example.test/negozio/${svcB}/pull/12`,
  );
  await expect(aggiornamenti).toContainText("lodash 4.17.21 → 4.17.22");
  await networkStalled(page);
  expect(await axeSerious(page, '[data-testid="tabella-aggiornamenti"]'), "accessibilità degli aggiornamenti").toEqual(
    [],
  );

  // --- La politica di Renovate in Configurazione → Vulnerabilità.
  await page.goto("/settings/vulnerabilities?tab=renovate");
  const pol = page.getByTestId("politica-renovate");
  await expect(pol.getByRole("heading", { name: "Renovate" })).toBeVisible();
  await expect(pol.getByLabel("Unione da sé, criticità Critica")).toBeDisabled();
});
