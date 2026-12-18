import { expect, test, type Page } from "@playwright/test";
import { PASSWORD, login, scegli } from "../fixtures";

// Una nuova scheda nello stesso contesto conserva la cache HTTP senza riusare React.
// Non intercettare richieste qui: page.route disabilita la cache di Chromium.
async function measure(page: Page) {
  await page.goto("/");
  await expect(page.getByLabel("Email")).toBeVisible();
  await page.waitForLoadState("networkidle");
  return page.evaluate(async () => {
    await document.fonts.ready;
    const entries = [
      ...performance.getEntriesByType("navigation"),
      ...performance.getEntriesByType("resource"),
    ] as PerformanceResourceTiming[];
    const http = entries.filter((entry) => entry.name.startsWith("http"));
    const net = http.filter((entry) => entry.transferSize > 0);
    return {
      paths: http.map((entry) => new URL(entry.name).pathname),
      requests: net.length,
      bytes: net.reduce((sum, entry) => sum + entry.encodedBodySize, 0),
    };
  });
}

test("login di produzione entro il budget, anche al secondo avvio", async ({ page, context }) => {
  const cold = await measure(page);
  const warm = await measure(await context.newPage());
  for (const result of [cold, warm]) {
    expect(result.paths.filter((path) => path === "/api/v1/me")).toHaveLength(1);
    expect(result.paths.filter((path) => path.endsWith("/auth/oidc/config"))).toHaveLength(1);
    expect(result.paths.some((path) => /\/assets\/(app-|home-|element-|(?:it|en)-app\.)/.test(path))).toBe(false);
  }
  expect(cold.requests).toBeLessThan(15);
  expect(cold.bytes).toBeLessThan(300_000);
  expect(warm.requests).toBeLessThanOrEqual(4);
  expect(warm.bytes).toBeLessThan(10_000);
});

test("SSO obbligatorio, ritorno, cambio lingua e accesso di emergenza", async ({ page }) => {
  await page.route("**/auth/oidc/config", (route) =>
    route.fulfill({ json: { name: "SSO Demo", enabled: true, password_login: false } }),
  );
  await page.goto("/richieste?q=prova&sso_error=denied");
  await expect(page.getByRole("alert")).toHaveText("Accesso annullato.");
  await expect(page).toHaveURL(/\/richieste\?q=prova$/);
  await expect(page.getByRole("link", { name: /SSO Demo/ })).toHaveAttribute(
    "href",
    "/api/v1/auth/oidc/start?next=%2Frichieste%3Fq%3Dprova",
  );
  await expect(page.getByLabel("Email")).toHaveCount(0);
  await scegli(page.getByRole("combobox", { name: "Lingua" }), { value: "en" });
  await expect(page.getByRole("alert")).toHaveText("Sign-in canceled.");
  await page.getByRole("button", { name: /Emergency password/ }).click();
  await expect(page.getByLabel("Email")).toBeVisible();
});

test("accesso da /login mantiene la destinazione interna e la query", async ({ page }) => {
  const preferences: string[] = [];
  page.on("request", (req) => {
    if (new URL(req.url()).pathname === "/api/v1/me/preferences") preferences.push(req.url());
  });
  await page.goto("/login?next=%2Frichieste%3Fvista%3Dtabella");
  await page.getByLabel("Email").fill("dm@demo.test");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Accedi", exact: true }).click();
  await expect(page).toHaveURL(/\/richieste\?vista=tabella$/);
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  expect(preferences.length).toBeLessThanOrEqual(1);
});

test("sessione esistente senza login, seconda verifica o preferenze ridondanti", async ({ page }) => {
  await login(page, "dm");
  const calls: string[] = [];
  page.on("request", (req) => calls.push(new URL(req.url()).pathname));
  const profile = page.waitForResponse((response) => response.url().endsWith("/api/v1/me/profilo"));
  await page.goto("/");
  await expect(page).toHaveURL(/\/da-fare$/);
  await profile;
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  expect(calls.filter((path) => path === "/api/v1/me")).toHaveLength(1);
  expect(calls).not.toContain("/api/v1/me/preferences");
  expect(calls).not.toContain("/api/v1/auth/oidc/config");
  expect(calls.some((path) => path.startsWith("/assets/login-"))).toBe(false);
});
