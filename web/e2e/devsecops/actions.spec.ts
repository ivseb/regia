// «Azioni» (pages/actions): chi fa sicurezza chiede di correggere, chi risponde dell'applicazione dice che è fatta, e la
// chiude il controllo successivo. Si segue nella pagina, nella scheda dell'applicazione e in «Le mie applicazioni».
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("dalla richiesta di correggere alla conferma del controllo", async ({ page, playwright, baseURL }) => {
  test.setTimeout(120_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 6)
    .padEnd(6, "x");
  const code = `AZ${tag}`.toUpperCase();
  const name = uniq("Sportello");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const lead = await apiAs(playwright, baseURL!, "lead");
  const team = await call<{ id: string }>(req, "POST", "/api/v1/teams", {
    name: uniq("Squadra"),
    lead_id: lead.me.active_tenant!.member_id,
  });
  const app = await call<{ key: string; id: string }>(req, "POST", "/api/v1/architecture/applications", {
    name,
    code,
    criticality: "high",
    team_id: team.id,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  const service = { name: `${code.toLowerCase()}-api`, repository: `shop/${code}`, application: code };
  const send = (path: string, body: object) =>
    call(ci, "POST", `/api/v1/devsecops/${path}`, { format: "regia.devsecops/v1", service, ...body });
  const vuln = {
    id: `CVE-2026-${10000 + Math.floor(Math.random() * 89999)}`,
    severity: "critical",
    package: `lib-${tag}`,
    version: "1.0",
    fixed_in: "1.1",
    layer: "app",
  };
  const deploy = (version: string, environment: string, minutes: number) =>
    send("deployments", { version, environment, at: ago(minutes), status: "succeeded", exposure: "internet" });
  const scan = (version: string, minutes: number, vulnerabilities: unknown[]) =>
    send("vuln-reports", { version, scanner: "grype", scanned_at: ago(minutes), vulnerabilities });
  await deploy("1.0.0", "staging", 300);
  await deploy("1.0.0", "prod", 290);
  await scan("1.0.0", 280, [vuln]);

  await login(page, "sicurezza");
  await page.goto(`/devsecops/applications/${app.key}`);
  await page.getByRole("button", { name: "Che cosa puoi fare" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("radio")).toHaveCount(3);
  await expect(dialog).toContainText("Che cosa succede dopo");
  await dialog.getByRole("button", { name: "Manda la richiesta" }).click();
  const asked = page.getByTestId("fleet-asked");
  await expect(asked).toContainText(`Aggiornare lib-${tag} alla 1.1`);
  await expect(asked).toContainText("deve ancora prenderla in carico");

  // Chi risponde la trova fra le sue e la fa avanzare.
  await login(page, "lead");
  await page.goto("/my-applications");
  const mine = page.getByRole("region", { name: "Ti hanno chiesto" }).getByRole("listitem").filter({ hasText: name });
  await mine.getByRole("button", { name: "Ci penso io" }).click();
  await mine.getByRole("button", { name: "È corretta ovunque" }).click();
  await page.getByText("Fatte, in attesa o chiuse").click();
  await expect(page.getByTestId("asked-rest")).toContainText(name);

  // Corretta solo in produzione non basta; quando lo è ovunque si chiude da sola.
  await scan("1.1.0", 2, []);
  await deploy("1.1.0", "prod", 1);
  await login(page, "sicurezza");
  await page.goto(`/devsecops/actions?q=${tag}`);
  await expect(page.getByTestId("turn-check")).toContainText("staging");
  await deploy("1.1.0", "staging", 0);
  await page.reload();
  await expect(page.getByTestId("turn-closed")).toContainText("non trova più il problema");
  await expect(page.getByTestId("turn-check")).toHaveCount(0);
  await expect(page.locator(".nav-voce[aria-current=page]:visible")).toHaveText(["Azioni"]);
  await ci.dispose();
});
