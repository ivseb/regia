// Triage delle vulnerabilità e vista per CVE (internal/modules/devsecops/vulns/vulnvex.go e vulncve.go,
// pages/vulnerabilities/): un report di grype porta una CVE usata in attacchi nel mondo (KEV, EPSS 0,9) su due
// applicazioni; dalla vista per CVE chi fa sicurezza dichiara «non ci riguarda» per una sola
// applicazione, e quella riga passa a «non ci riguarda» mentre l'altra resta da correggere.
// Infine il dettaglio della vulnerabilità rimasta mostra la barra delle fasi (smistamento in corso).
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, login, scegli, uniq } from "../fixtures";
import { networkStalled } from "../fixtures";

// axe-core (come suppliers.spec.ts): la CSP dell'app blocca lo script iniettato, quindi qui la si ignora.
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

test("triage: vista per CVE, «non ci riguarda» per un'applicazione e barra delle fasi", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "7").slice(0, 5);
  const cve = `CVE-2026-8${digits}`;
  const codeA = `TA${tag}`;
  const codeB = `TB${tag}`;
  const nameA = uniq("Polizze web");
  const nameB = uniq("Sinistri mobile");

  // --- Dati: due applicazioni, ognuna con un servizio in produzione da cinque giorni e la stessa CVE
  // critica, usata in attacchi nel mondo, nel report di grype (knownExploited ed epss).
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${codeA};${nameA};alta;no;personali;Team ${codeA};\n${codeB};${nameB};alta;no;personali;Team ${codeB};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${codeA}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const at = new Date(Date.now() - 5 * 86_400_000).toISOString();
  for (const code of [codeA, codeB]) {
    const service = {
      name: `svc-${code.toLowerCase()}`,
      repository: `triage/${code.toLowerCase()}`,
      application: code,
    };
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
      scanned_at: at,
      report: {
        matches: [
          {
            vulnerability: {
              id: cve,
              severity: "Critical",
              fix: { versions: ["2.17.1"], state: "fixed" },
              knownExploited: [{ cve, vendorProject: "Apache", product: "Log4j" }],
              epss: [{ cve, epss: 0.9, percentile: 0.99, date: at.slice(0, 10) }],
            },
            artifact: {
              name: "log4j-core",
              version: "2.14.1",
              type: "java-archive",
              purl: "pkg:maven/org.apache.logging.log4j/log4j-core@2.14.1",
            },
          },
        ],
      },
    });
  }
  await ci.dispose();
  await expect
    .poll(
      async () => {
        const r = await call<{ items: { application: string | null }[] }>(
          req,
          "GET",
          `/api/v1/devsecops/vuln/items?q=${cve}&stage=all`,
        );
        return r.items.map((i) => i.application).sort();
      },
      { timeout: 20_000 },
    )
    .toEqual([nameA, nameB].sort());
  const kev = await call<{ items: { kev: boolean; epss: number | null }[] }>(
    req,
    "GET",
    `/api/v1/devsecops/vuln/items?q=${cve}&kev=1`,
  );
  expect(kev.items).toHaveLength(2);
  for (const i of kev.items) {
    expect(i.kev).toBe(true);
    expect(i.epss).toBeCloseTo(0.9, 5); // la colonna è real: 0,9 torna come 0,89999997…
  }
  await req.dispose();

  // --- Chi fa sicurezza apre la vista per CVE: la CVE è usata in attacchi nel mondo, su due applicazioni, senza triage.
  await login(page, "sicurezza");
  await page.goto(`/devsecops/vulnerabilities?q=${cve}`);
  await page.getByRole("button", { name: "Cerca una CVE" }).click();
  await expect(page).toHaveURL(/view=cve/);
  const riga = page.getByTestId("riga-cve").filter({ hasText: cve });
  await expect(riga).toHaveCount(1);
  await expect(riga).toContainText("Usata in attacchi nel mondo");
  await expect(riga).toContainText("Probabilità di attacco 90%");
  await expect(riga).toContainText("2 da correggere");
  await expect(riga).toContainText("in 2 applicazioni");
  await expect(riga).toContainText("Triage da fare");

  // Il dettaglio: l'indirizzo ricorda la CVE aperta; le due applicazioni sono da correggere.
  await riga.getByRole("button", { name: new RegExp(cve) }).click();
  await expect(page).toHaveURL(new RegExp(`cve=${cve}`));
  const det = riga.getByTestId("dettaglio-cve");
  const rowA = det.getByRole("row").filter({ hasText: nameA });
  const rowB = det.getByRole("row").filter({ hasText: nameB });
  await expect(rowA).toContainText("aperta");
  await expect(rowB).toContainText("aperta");
  await expect(det.getByText(/qualcuno l.ha già usata contro altri sistemi/)).toBeVisible();

  // --- Triage: «non ci riguarda» solo per l'applicazione A.
  const form = det.getByRole("region", { name: "Triage: ci riguarda?" });
  const declareAction = form.getByRole("button", { name: "Dichiara", exact: true });
  await expect(declareAction).toBeDisabled();
  await expect(form.getByTestId("triage-manca")).toContainText("Per dichiarare manca");
  // Nessuna risposta è preselezionata: va scelta.
  await expect(form.getByRole("radio", { name: "Non ci riguarda", exact: true })).not.toBeChecked();
  await expect(form.getByRole("radio", { name: /^Ci riguarda/ })).not.toBeChecked();
  await form.getByRole("radio", { name: "Non ci riguarda", exact: true }).check();
  await scegli(form.getByRole("combobox", { name: /Applicazione/ }), nameA);
  await scegli(
    form.getByRole("combobox", { name: /Perché non ci riguarda/ }),
    "il codice vulnerabile non viene mai eseguito",
  );
  await form
    .getByLabel("Come lo sai")
    .fill("La ricerca JNDI non è mai chiamata: verificato sul codice e sulla configurazione.");
  await expect(form.getByLabel("Vale fino al")).toHaveValue(/^\d{4}-\d{2}-\d{2}$/);
  await expect(form).toContainText(`Vale per: ${nameA}`);
  await networkStalled(page);
  expect(await axeSerious(page, '[data-testid="dettaglio-cve"]'), "accessibilità del dettaglio della CVE").toEqual([]);
  await declareAction.click();

  await expect(det.getByRole("status")).toContainText("una vulnerabilità è uscita dal lavoro da fare");
  await expect(rowA).toContainText("non ci riguarda");
  await expect(rowA).toContainText(/VEX-\d+/);
  await expect(rowB).toContainText("aperta");
  const dich = det.getByTestId("dichiarazione").first();
  await expect(dich).toContainText("non ci riguarda");
  await expect(dich).toContainText("il codice vulnerabile non viene mai eseguito");
  await expect(dich).toContainText("In vigore");
  await expect(dich.getByRole("button", { name: "Ritira" })).toBeVisible();
  await expect(riga).toContainText("1 da correggere");
  await expect(riga).toContainText("1 non ci riguarda");
  await expect(riga).toContainText("Triage in parte");

  // L'indirizzo riapre la stessa CVE con il dettaglio aggiornato.
  await page.reload();
  await expect(page.getByTestId("dettaglio-cve").getByRole("row").filter({ hasText: nameA })).toContainText(
    "non ci riguarda",
  );

  // --- Vulnerabilità: resta da correggere solo quella dell'applicazione B, con la barra delle fasi.
  await page.getByRole("button", { name: "Elenco completo" }).click();
  await expect(page).toHaveURL(/view=list/);
  const voci = page.locator("li").filter({ has: page.getByRole("button", { name: new RegExp(cve) }) });
  await expect(voci).toHaveCount(1);
  const voce = voci.filter({ hasText: nameB });
  await expect(voce).toContainText("Usata in attacchi nel mondo");
  await voce.getByRole("button", { name: new RegExp(cve) }).click();
  // Il dettaglio ha le stesse azioni della barra di selezione, applicate a questa sola vulnerabilità,
  // e le etichette non sono attaccate ai valori.
  await expect(voce.getByTestId("azioni-dettaglio").getByRole("button", { name: "Prendi in carico" })).toBeVisible();
  await expect(voce.getByTestId("azioni-dettaglio").getByRole("button", { name: "Assegna…" })).toBeVisible();
  const etichetta = voce.getByText("Strato", { exact: true });
  const margine = await etichetta.evaluate((el) => parseFloat(getComputedStyle(el).marginRight));
  expect(margine).toBeGreaterThan(0);
  const fasi = voce.getByRole("region", { name: "Tempo per fase" });
  await expect(fasi).toContainText("Smistamento");
  await expect(fasi).toContainText("5 giorni");
  await expect(fasi).toContainText("(in corso)");
  await expect(fasi.locator('[data-fase="triage"]')).toHaveAttribute("style", /width: 100%/);
});
