// Fornitori delegati (internal/api/suppliers.go, pages/suppliers/): l'amministratore crea un fornitore,
// gli affida un'applicazione e ne invita una persona; la scheda dell'applicazione dice a chi è affidata.
// La persona del fornitore entra con il secondo fattore (obbligatorio), vede solo l'applicazione affidata
// e le sue vulnerabilità, ne prende in carico una, e da un indirizzo interno torna al suo portale.
// Il portale non chiama API fuori dal perimetro: nessuna risposta 404 «perimeter.outside».
import { test, expect, type Page, type Response } from "@playwright/test";
import { createHmac } from "node:crypto";
import { createRequire } from "node:module";
import { PASSWORD, apiAs, call, login, scegli, uniq } from "../fixtures";
import { expectNoHorizontalScroll, networkStalled } from "../fixtures";

// axe-core (come a11y.spec.ts): la CSP dell'app blocca lo script iniettato, quindi qui la si ignora.
const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

/** Violazioni gravi (serious, critical) delle regole WCAG 2.1 A e AA nella pagina. */
async function axeSerious(page: Page): Promise<{ id: string; targets: string[][] }[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

/** Codice TOTP (RFC 6238: SHA-1, 6 cifre, 30 s) per la chiave base32 mostrata all'attivazione. */
function totp(secretB32: string, step = Math.floor(Date.now() / 1000 / 30)) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secretB32.replace(/[\s=]/g, "").toUpperCase())
    bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(step));
  const h = createHmac("sha1", key).update(msg).digest();
  const off = h[h.length - 1] & 0x0f;
  return String((h.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

test("fornitore delegato: affidamento, scheda dell'applicazione e portale del fornitore", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const code = `FN${tag}`;
  const appName = uniq("Sinistri web");
  const supplierName = uniq("Nordsoft");
  const cveHigh = `CVE-2026-9${tag.replace(/\D/g, "").padEnd(4, "1").slice(0, 4)}1`;
  const cveCrit = `CVE-2026-9${tag.replace(/\D/g, "").padEnd(4, "1").slice(0, 4)}2`;

  // --- Dati: un'applicazione nuova con un servizio in produzione e due vulnerabilità (alta e critica).
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${appName};alta;no;personali;Team ${code};\n`,
  });
  const apps = await call<{ items: { key: string; code: string }[] }>(
    req,
    "GET",
    `/api/v1/architecture/applications?q=${encodeURIComponent(appName)}`,
  );
  const appKey = apps.items.find((a) => a.code === code)!.key;
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = {
    name: `svc-${code.toLowerCase()}`,
    repository: `fornitori/${code.toLowerCase()}`,
    application: code,
  };
  const now = new Date().toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at: now,
  });
  const match = (id: string, severity: string, pkg: string) => ({
    vulnerability: { id, severity, fix: { versions: ["1.0.1"], state: "fixed" } },
    artifact: { name: pkg, version: "1.0.0", type: "npm", purl: `pkg:npm/${pkg}@1.0.0` },
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanned_at: now,
    report: { matches: [match(cveHigh, "High", "express"), match(cveCrit, "Critical", "lodash")] },
  });
  await ci.dispose();
  await expect
    .poll(
      async () =>
        (await call<{ total: number }>(req, "GET", `/api/v1/devsecops/vuln/items?application=${appKey}&stage=all`))
          .total,
      { timeout: 20_000 },
    )
    .toBe(2);

  // --- L'amministratore crea il fornitore, affida l'applicazione e invita una persona.
  await login(page, "admin");
  await page.goto("/settings/suppliers");
  await expect(page.getByRole("heading", { name: "Fornitori e affidamenti", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Nuovo fornitore" }).click();
  const panel = page.getByTestId("pannello-fornitore");
  await panel.getByLabel("Nome").fill(supplierName);
  await panel.getByRole("button", { name: "Aggiungi il fornitore" }).click();
  await expect(panel.getByRole("heading", { name: supplierName })).toBeVisible();

  await panel.getByRole("button", { name: "Affida un'applicazione" }).click();
  await scegli(panel.getByRole("combobox", { name: "Applicazione del catalogo" }), new RegExp(code), {
    cerca: appName,
  });
  const ends = panel.getByLabel("Fine dell'affidamento");
  const proposed = await ends.inputValue();
  expect(proposed).toMatch(/^\d{4}-\d{2}-\d{2}$/); // proposta: tra sei mesi
  await panel.getByRole("button", { name: "Affida", exact: true }).click();
  const [y, m, d] = proposed.split("-");
  const endIt = `${d}/${m}/${y}`;
  await expect(panel.getByTestId("affidamento").filter({ hasText: appName })).toContainText(
    new RegExp(`In corso fino al(l'| )${endIt}`),
  );
  await networkStalled(page);
  expect(await axeSerious(page), "accessibilità della gestione dei fornitori").toEqual([]);

  const email = `${uniq("fornitore").replace(" ", "-")}@demo.test`;
  const person = `Paolo ${tag}`;
  await panel.getByRole("button", { name: "Invita una persona" }).click();
  await panel.getByLabel("Email").fill(email);
  await panel.getByLabel("Nome e cognome").fill(person);
  await panel.getByRole("button", { name: "Invita", exact: true }).click();
  const link = await panel.locator("code.select-all").innerText();
  const inviteToken = link.trim().split("/").pop()!;
  const anon = await playwright.request.newContext({ baseURL });
  await call(anon, "POST", `/api/v1/auth/invitations/${inviteToken}/accept`, {
    display_name: person,
    password: PASSWORD,
  });
  await anon.dispose();

  // --- Nella scheda dell'applicazione: «Affidata a … fino al …», con il collegamento alla gestione.
  await page.goto(`/e/${appKey}`);
  const line = page.getByTestId("affidata-a");
  await expect(line).toContainText(new RegExp(`Affidata a ${supplierName} fino al(l'| )${endIt}`));
  await expect(line.getByRole("link", { name: "Gestisci" })).toBeVisible();
  await req.dispose();

  // --- La persona del fornitore entra: password, poi attivazione del secondo fattore.
  const ctx = await browser.newContext({ bypassCSP: true });
  const sp = await ctx.newPage();
  const outside: string[] = [];
  sp.on("response", (r: Response) => {
    // 401 è la richiesta di /me prima dell'accesso; tutto il resto deve rispondere bene.
    if (r.url().includes("/api/") && r.status() >= 400 && r.status() !== 401)
      outside.push(`${r.status()} ${r.request().method()} ${r.url()} @ ${sp.url()}`);
  });
  await sp.goto("/");
  await sp.getByLabel("Email").fill(email);
  await sp.getByLabel("Password").fill(PASSWORD);
  await sp.getByRole("button", { name: "Accedi", exact: true }).click();
  await expect(sp.getByRole("heading", { name: "Attiva la verifica in due passaggi" })).toBeVisible();
  await expect(sp.getByRole("img", { name: /Codice QR/ })).toBeVisible();
  const secret = (await sp.locator("code.select-all").innerText()).replace(/\s/g, "");
  await sp.getByLabel("Codice a 6 cifre").fill(totp(secret));
  await sp.getByRole("button", { name: "Conferma e accedi" }).click();
  await expect(sp.getByRole("heading", { name: "Autenticazione a due fattori attiva" })).toBeVisible();
  await sp.getByRole("button", { name: "Continua" }).first().click();

  // Il suo portale: il nome del fornitore, la frase sul perimetro, solo l'applicazione affidata.
  await expect(sp).toHaveURL(/\/supplier$/);
  await expect(sp.getByRole("heading", { name: supplierName, level: 1 })).toBeVisible();
  await expect(
    sp.getByText("Qui trovate gli incarichi personali e le applicazioni affidate alla vostra azienda."),
  ).toBeVisible();
  const table = sp.getByTestId("applicazioni-affidate");
  await expect(table.locator("tbody tr")).toHaveCount(1);
  await expect(table).toContainText(appName);
  await expect(table).toContainText(`Team ${code}`);

  // Solo le vulnerabilità dell'applicazione affidata: l'alta e la critica.
  const rows = sp.getByTestId("problema");
  await expect(rows).toHaveCount(2);
  const high = rows.filter({ hasText: cveHigh });
  const crit = rows.filter({ hasText: cveCrit });
  await expect(high).toContainText(`${appName} · Falla alta in express`);
  await expect(high).toContainText("Nessuno ci lavora ancora");
  await expect(high).toContainText(/Restano \d+ (ore|giorni)|Scade entro un'ora/);
  // La critica il fornitore non la chiude: niente «Risolta», e la frase che lo spiega.
  await expect(crit.getByText(/le chiude chi ne risponde nell'azienda/)).toBeVisible();

  await networkStalled(sp);
  expect(await axeSerious(sp), "accessibilità del portale del fornitore").toEqual([]);

  // Prende in carico l'alta.
  await high.getByRole("button", { name: "Prendo io" }).click();
  await expect(sp.getByRole("status").getByText("Fatto: risulta presa in carico da te.")).toBeVisible();
  await expect(high).toContainText(`Presa in carico da ${person}`);
  await expect(high.getByRole("button", { name: "Risolta" })).toBeVisible();
  await expect(crit.getByRole("button", { name: "Risolta" })).toHaveCount(0);

  // Il dettaglio: in parole, con i dettagli tecnici in fondo.
  await high.getByRole("link", { name: new RegExp(appName) }).click();
  await expect(sp.getByRole("heading", { name: "Falla alta in express", level: 1 })).toBeVisible();
  await expect(sp.getByText(`Presa in carico da ${person}`)).toBeVisible();
  await expect(sp.getByText(cveHigh)).toBeVisible();

  // Gli indirizzi dell'applicazione interna riportano al portale.
  for (const path of ["/lavoro", "/devsecops", "/settings/suppliers"]) {
    await sp.goto(path);
    await expect(sp).toHaveURL(/\/supplier$/);
    await expect(sp.getByRole("heading", { name: supplierName, level: 1 })).toBeVisible();
  }

  // Il link a un'applicazione affidata (per esempio da un'email) apre i suoi problemi.
  await sp.goto(`/e/${appKey}`);
  await expect(sp).toHaveURL(new RegExp(`/supplier\\?app=${appKey}$`));
  await expect(sp.getByText(`Solo ${appName}`)).toBeVisible();
  await expect(rows).toHaveCount(2);

  // Avvisi e profilo funzionano con le sole API consentite.
  await sp.getByRole("link", { name: "Avvisi" }).click();
  await expect(sp.getByRole("heading", { name: "Avvisi", level: 1 })).toBeVisible();
  await sp.getByRole("link", { name: "Profilo e accesso" }).click();
  await expect(sp.getByText("Autenticazione a due fattori").first()).toBeVisible();
  await expect(sp.getByText(/attiva/).first()).toBeVisible();

  expect(outside, "chiamate fuori dal perimetro del fornitore").toEqual([]);
  await ctx.close();
});

test("incarico personale a termine, riconsegna e rapporto approvato sul change", async ({ page, browser, baseURL }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const app = `AT${tag.toUpperCase()}`;
  const person = `Chiara ${tag}`;
  const email = `tester-${tag}@demo.test`;
  const supplier = await call(page.request, "POST", "/api/v1/suppliers", { name: `Laboratorio ${tag}` });
  const inv = await call(page.request, "POST", `/api/v1/suppliers/${supplier.id}/members`, {
    email,
    display_name: person,
    mode: "invite",
  });
  await call(page.request, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita\n${app};Contratti ${tag};alta\n`,
  });
  const change = await call(page.request, "POST", "/api/v1/changes", {
    class: "Normale",
    title: `Nuovo mandato ${tag}`,
    applications: [app],
  });
  const security = await call(page.request, "POST", "/api/v1/security-tests", {
    kind: "audit",
    applications: [app],
    scope: "Istruzioni interne riservate",
  });
  const ctx = await browser.newContext({ baseURL });
  try {
    const sp = await ctx.newPage();
    await call(sp.request, "POST", `/api/v1/auth/invitations/${inv.link.path.split("/").pop()}/accept`, {
      display_name: person,
      password: PASSWORD,
    });
    await call(sp.request, "POST", "/api/v1/auth/login", { email, password: PASSWORD });
    const mfa = await call(sp.request, "POST", "/api/v1/auth/mfa/setup");
    await call(sp.request, "POST", "/api/v1/auth/mfa/setup/confirm", { code: totp(mfa.secret) });
    await page.goto(`/security/test/${security.key}`);
    const work = page.getByTestId("security-work");
    await work.getByText("Affida il test a una persona").click();
    await scegli(work.getByRole("combobox").first(), { value: inv.member_id });
    await scegli(work.getByRole("combobox").nth(1), new RegExp(change.key));
    await work
      .locator("input[type=datetime-local]")
      .fill(new Date(Date.now() + 2 * 86_400_000).toISOString().slice(0, 16));
    await work.getByLabel("Perimetro e attività richieste").fill("Controllo documentale dei mandati di prova");
    await work.getByLabel("Materiali autorizzati").fill("Estratto anonimizzato, campione 1–3");
    await expect(work.getByRole("button", { name: "Conferisci incarico" })).toBeDisabled();
    await work.getByRole("checkbox").check();
    await work.getByRole("button", { name: "Conferisci incarico" }).click();
    await expect(work.getByTestId("security-work-record")).toContainText(person);
    await sp.goto("/supplier");
    const mine = sp.getByTestId("supplier-security-work");
    await expect(mine).toContainText("Estratto anonimizzato");
    await expect(mine).not.toContainText("Istruzioni interne riservate");
    await expect(mine).not.toContainText(change.key);
    await mine.getByRole("button", { name: "Prendi in carico" }).click();
    await mine.getByLabel("Rapporto da consegnare").fill("Campioni verificati con esito positivo.");
    await sp.setViewportSize({ width: 375, height: 820 });
    await expectNoHorizontalScroll(sp);
    await sp.screenshot({ path: "test-results/schermate/fornitori/incarico-375.png", fullPage: true });
    await mine.getByRole("button", { name: "Consegna rapporto" }).click();
    await mine.getByRole("button", { name: "Conferma l’invio definitivo" }).click();
    await expect(mine).toContainText("Rapporto consegnato");
    await page.reload();
    await work.getByRole("button", { name: "Approva rapporto" }).click();
    await work.getByRole("button", { name: "Conferma e collega al change" }).click();
    await expect(work).toContainText("Rapporto approvato");
    await page.goto(`/e/${change.key}`);
    const reports = page.getByTestId("supplier-reports");
    await reports.getByText(/Rapporto consegnato/).click();
    await expect(reports.getByText("Campioni verificati con esito positivo.")).toBeVisible();
    await reports.scrollIntoViewIfNeeded();
    await page.screenshot({ path: "test-results/schermate/fornitori/evidenza-1400.png" });
    await sp.reload();
    await expect(sp.getByRole("heading", { name: `Laboratorio ${tag}` })).toBeVisible();
    await expect(mine).toHaveCount(0);
  } finally {
    await ctx.close();
  }
});

test("il fornitore compare nella struttura e si gestisce nella sua scheda", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Fornitore in struttura");
  const supplier = await call<{ id: string }>(page.request, "POST", "/api/v1/suppliers", { name });
  await page.goto("/settings/organization");
  const link = page.getByRole("link", { name: `Apri la scheda del fornitore ${name}: persone e affidamenti` });
  await expect(link).toBeVisible();
  // Dall'organigramma il fornitore non si modifica né si sposta: c'è solo il collegamento alla sua scheda.
  await expect(page.getByRole("button", { name: new RegExp(`${name}$`) })).toHaveCount(0);
  await link.click();
  await expect(page).toHaveURL(new RegExp(`/settings/suppliers\\?sel=${supplier.id}`));
  await expect(page.getByTestId("pannello-fornitore").getByRole("heading", { name })).toBeVisible();
});
