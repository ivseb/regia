// Che cosa si raggiunge da Internet (pages/reach): si completa ciò che manca, si vede il ramo che parte da
// un'applicazione aperta, una protezione provata toglie l'urgenza, e chi non può completare non vede la scheda.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

test("da Internet: completare, il ramo, la protezione che ferma e quella che non vale", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 6)
    .padEnd(6, "x");
  const code = `RI${tag}`.toUpperCase();
  const [front, back] = [uniq("Portale"), uniq("Archivio")];
  const cve = `CVE-2026-${10000 + Math.floor(Math.random() * 89999)}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const make = (name: string, c: string) =>
    call<{ key: string; id: string }>(req, "POST", "/api/v1/architecture/applications", {
      name,
      code: c,
      criticality: "critical",
    });
  const site = await make(front, code);
  await make(back, `${code}B`);
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const at = new Date(Date.now() - 86_400_000).toISOString();
  const service = { name: `portale-${tag}`, repository: `shop/${tag}`, application: code };
  const deploy = { format: "regia.devsecops/v1", service, version: "1.0.0", environment: "prod", at };
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...deploy,
    status: "succeeded",
    url: `https://www.${tag}.test`,
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: [
      { id: cve, severity: "critical", package: `lib-${tag}`, version: "1.0", fixed_in: "1.1", layer: "app" },
    ],
  });
  await ci.dispose();

  await login(page, "admin");
  await page.setViewportSize({ width: 1440, height: 900 });

  // --- La prima piattaforma si aggiunge dalla sua scheda: senza nessuna, «Dove girano?» non si chiede.
  const dialog = page.getByRole("dialog");
  await page.goto("/devsecops/reach?view=platforms");
  await page.getByRole("button", { name: "Aggiungi una piattaforma" }).click();
  await dialog.getByLabel("Nome").fill(`Sala macchine ${tag}`);
  await dialog.getByRole("button", { name: "Salva" }).click();
  await expect(dialog).toHaveCount(0);

  // --- Le altre si aggiungono mentre si completa.
  await page.goto("/devsecops/reach?view=missing");
  const group = page.getByTestId("reach-group").filter({ hasText: `${tag}.test` });
  await expect(group).toContainText(front);
  await scegli(group.getByRole("combobox", { name: "Chi le raggiunge?" }), { value: "internet" });
  await scegli(group.getByRole("combobox", { name: "Dove girano?" }), { value: "new" });
  await dialog.getByLabel("Nome").fill(`AWS ${tag}`);
  await dialog.getByRole("button", { name: "Salva" }).click();
  await expect(dialog).toHaveCount(0);
  await group.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(page.getByText("Aggiornata 1 installazione.")).toBeVisible();
  await expect(group).toHaveCount(0);

  // --- Aperta, grave e senza protezioni: subito.
  await page.goto(`/devsecops/reach?all=1&platform=${encodeURIComponent(`AWS ${tag}`)}`);
  const row = page.getByTestId(`reach-${site.key}`);
  await expect(row).toContainText("Subito");
  await expect(row).toContainText("Chiunque può raggiungerla da Internet.");

  // --- La protezione vale solo dopo che qualcuno l'ha provata.
  await page.getByRole("tab", { name: "Protezioni" }).click();
  await page.getByRole("button", { name: "Aggiungi una protezione" }).click();
  await dialog.getByLabel("Nome").fill(`Filtro ${tag}`);
  await dialog.getByLabel(new RegExp(`AWS ${tag}`)).check();
  await dialog.getByRole("button", { name: "Salva" }).click();
  const shield = page.getByTestId("reach-protection").filter({ hasText: `Filtro ${tag}` });
  await expect(shield).toContainText("Non vale ancora");
  await page.getByRole("tab", { name: "Che cosa è a rischio" }).click();
  await row.getByRole("button", { name: `Vedi che cosa fare per ${front}` }).click();
  await dialog.getByRole("button", { name: "Una protezione lo ferma" }).click();
  await dialog.getByLabel("Come lo sapete?").fill("Regola attiva");
  await dialog.getByRole("button", { name: "Conferma" }).click();
  await expect(dialog).toContainText("La priorità cambia appena la protezione vale");
  await page.keyboard.press("Escape");
  await expect(row).toContainText("Subito");
  await page.getByRole("tab", { name: "Protezioni" }).click();
  await shield.getByRole("button", { name: "L'abbiamo provata" }).click();
  await shield.getByLabel("Che cosa avete provato e com'è andata?").fill("Attacco di prova respinto");
  await shield.getByRole("button", { name: "Conferma" }).click();
  await expect(shield).toContainText("Vale fino al");
  await page.getByRole("tab", { name: "Che cosa è a rischio" }).click();
  await expect(row).toContainText("Presto");
  await expect(row).toContainText("Una protezione ferma il problema");

  await page.setViewportSize({ width: 375, height: 812 });
  await expect(row).toBeVisible();
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
  ).toBeLessThanOrEqual(0);
});

test("da Internet: si completa da un foglio, e una protezione sta davanti a una sola installazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 6)
    .padEnd(6, "x");
  const code = `RF${tag}`.toUpperCase();
  const name = uniq("Preventivi");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications", { name, code, criticality: "critical" });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    format: "regia.devsecops/v1",
    service: { name: `preventivi-${tag}`, repository: `shop/${tag}`, application: code },
    version: "1.0.0",
    environment: "prod",
    at: new Date(Date.now() - 86_400_000).toISOString(),
    status: "succeeded",
    url: `https://www.${tag}.test`,
  });
  await ci.dispose();
  await login(page, "admin");
  await page.goto("/devsecops/reach?view=missing");
  const dialog = page.getByRole("dialog");
  await page.getByRole("button", { name: "Compila da un foglio" }).click();

  // --- Il foglio scaricato porta l'installazione con ciò che si sa già.
  const downloading = page.waitForEvent("download");
  await dialog.getByRole("button", { name: "Scarica il foglio" }).click();
  const chunks: Buffer[] = [];
  for await (const c of await (await downloading).createReadStream()) chunks.push(c as Buffer);
  const lines = Buffer.concat(chunks).toString("utf8").split("\r\n");
  const mine = lines.find((l) => l.includes(`preventivi-${tag}`));
  expect(mine).toContain(`https://www.${tag}.test`);

  // --- Compilato, con una riga che non torna: prima si vede che cosa cambia.
  const cells = mine!.split(";");
  cells[4] = "Solo dalla rete interna";
  cells[5] = `Sala ${tag}`;
  const upload = (rows: string[]) =>
    dialog.getByLabel("File del foglio compilato").setInputFiles({
      name: "compilato.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(rows.join("\r\n")),
    });
  await upload([lines[0], cells.join(";"), `Mai vista ${tag};;prod;;;;`]);
  const preview = page.getByTestId("reach-sheet-preview");
  await expect(preview).toContainText("Cambia 1 installazione.");
  await expect(preview).toContainText(`Si aggiunge una piattaforma nuova: Sala ${tag}.`);
  await expect(preview).toContainText(`Riga 3, Mai vista ${tag}: non la riconosciamo.`);
  await preview.getByRole("button", { name: "Aggiorna 1 installazione" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByText("Aggiornata 1 installazione.")).toBeVisible();

  // --- Una protezione davanti a quella sola installazione, che si ritrova riaprendo la scheda.
  await page.getByRole("tab", { name: "Protezioni" }).click();
  await page.getByRole("button", { name: "Aggiungi una protezione" }).click();
  await dialog.getByLabel("Nome").fill(`Accesso ${tag}`);
  await dialog.getByText("Scegli singole installazioni").click();
  await dialog.getByLabel("Cerca per applicazione o indirizzo").fill(tag);
  await dialog.getByRole("button", { name: new RegExp(`^Aggiungi ${name}, preventivi-${tag}`) }).click();
  await dialog.getByRole("button", { name: "Salva" }).click();
  const shield = page.getByTestId("reach-protection").filter({ hasText: `Accesso ${tag}` });
  await expect(shield).toContainText("Protegge 1 applicazione.");
  await shield.getByRole("button", { name: `Modifica Accesso ${tag}` }).click();
  await expect(dialog.getByRole("checkbox", { name: new RegExp(name) })).toBeChecked();
});

test("l'ultimo rilascio dice altro: aperta subito, chiusa solo se qualcuno conferma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const tag = uniq("rx")
    .replace(/[^a-z0-9]/gi, "")
    .toLowerCase();
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
    name: `Sportello ${tag}`,
    code: tag.toUpperCase(),
    criticality: "critical",
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const release = (minutesAgo: number, where: object) =>
    call(ci, "POST", "/api/v1/devsecops/deployments", {
      format: "regia.devsecops/v1",
      service: { name: `sportello-${tag}`, repository: `shop/${tag}`, application: tag.toUpperCase() },
      version: "1.0.0",
      environment: "prod",
      status: "succeeded",
      at: new Date(Date.now() - minutesAgo * 60_000).toISOString(),
      ...where,
    });
  const url = `https://${tag}.test`;
  await release(30, { platform: `ocp-${tag}`, url, exposure: "internet" });
  await release(20, { exposure: "internal", url });
  await ci.dispose();

  await login(page, "admin");
  await page.goto("/devsecops/reach?view=missing");
  const card = page.getByTestId("reach-difference").filter({ hasText: `Sportello ${tag}` });
  await expect(card).toContainText("Solo dalla rete interna");
  await card.getByRole("button", { name: "È cambiato: aggiorna" }).click();
  await expect(card).toHaveCount(0);

  // --- La piattaforma è nata da sola, con sotto ciò che ci gira.
  await page.getByRole("tab", { name: "Dove girano" }).click();
  const platform = page.getByTestId("reach-platform").filter({ hasText: `ocp-${tag}` });
  await expect(platform).toContainText("Aggiunta da un rilascio");
  await platform.getByText("Vedi che cosa ci gira").click();
  await expect(platform.getByRole("link", { name: `Sportello ${tag}` })).toHaveAttribute(
    "href",
    new RegExp(`/e/${app.key}`),
  );
  await expect(platform).toContainText("dalla pipeline");
});
