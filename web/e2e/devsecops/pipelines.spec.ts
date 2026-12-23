// «Pipeline» (pages/pipelines): una riga per applicazione, divise per chi deve muoversi, e gli stessi rami nella scheda.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("dalla riga dell'applicazione ferma ai suoi rami, con gli stessi numeri", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(90_000);
  const tag = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 6)
    .padEnd(6, "x");
  const code = `PL${tag}`.toUpperCase();
  const name = uniq("Agenda");
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
    name,
    code,
    criticality: "high",
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  let n = 0;
  const built = (ref: string, verdict: "passed" | "failed", days: number, pr?: number) =>
    call(ci, "POST", "/api/v1/devsecops/check-runs", {
      format: "regia.devsecops/v1",
      service: { name: `${code.toLowerCase()}-api`, repository: `shop/${code}`, application: code },
      commit: `${(++n).toString(16).padStart(2, "0")}abcdef`,
      run_id: String(n),
      ref,
      verdict,
      at: new Date(Date.now() - days * 86_400_000 - 3_600_000).toISOString(),
      checks: [{ name: "unit", stage: "Prove", mode: "block", outcome: verdict }],
      ...(pr ? { target: "main", pull_request: pr } : {}),
    });
  await built("main", "passed", 8);
  await built("main", "failed", 4);
  await built("main", "failed", 1);
  await built("feature/ready", "passed", 3, 7);
  await built("feature/wrong", "failed", 2, 8);

  await login(page, "admin");
  await page.goto(`/devsecops/pipeline?q=${encodeURIComponent(name)}`);
  const row = page.getByTestId("state-broken").getByTestId(`line-${app.key}`);
  await expect(row).toContainText("Sistemare il ramo principale");
  await expect(row).toContainText("Non passa «Prove», da 4 giorni");
  await expect(row).toContainText("Anche una modifica da guardare. Anche una modifica da sistemare");
  await expect(
    row.getByRole("img", { name: "Gli ultimi 3 controlli del ramo principale: 2 non passati" }),
  ).toBeVisible();
  await row.getByText("Vedi quali").click();
  await expect(row).toContainText("feature/ready");
  await expect(row).toContainText("feature/wrong");
  await expectNoHorizontalScroll(page);

  // Un conteggio filtra e resta nell'indirizzo.
  await page
    .getByRole("group", { name: "Che cosa aspettano" })
    .getByRole("button", { name: /da guardare/ })
    .click();
  await expect(page).toHaveURL(/wait=review/);
  await expect(row).toBeVisible();

  // Nella scheda i rami hanno la stessa divisione e gli stessi giorni.
  await row.getByRole("link", { name }).click();
  await expect(page).toHaveURL(new RegExp(`/applications/${app.key}#branches`));
  await expect(page.getByTestId("branches-broken")).toContainText("Pipeline ferma da 4 giorni");
  await expect(page.getByTestId("branches-review").getByTestId("ramo-feature/ready")).toBeVisible();
  await expect(page.getByTestId("branches-fix").getByTestId("ramo-feature/wrong")).toBeVisible();
  await expect(page.getByTestId("application-branches")).toBeInViewport();
  await expect(page.getByRole("link", { name: "Rami e modifiche" })).toBeVisible();

  // Tornato a posto, il ramo principale non chiede più niente a nessuno.
  await built("main", "passed", 0);
  await page.goto(`/devsecops/pipeline?q=${encodeURIComponent(name)}`);
  await expect(page.getByTestId("state-broken")).toHaveCount(0);
  await expect(page.getByTestId("state-review").getByTestId(`line-${app.key}`)).toContainText("Guardare una modifica");
  await ci.dispose();
  await req.dispose();
});
