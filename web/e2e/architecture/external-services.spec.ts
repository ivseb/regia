// «Servizi esterni» (pages/externals): dall'indirizzo trovato da una pipeline alla scheda a posto, e la voce di menu quando
// Architettura è spenta.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("una pipeline trova un servizio, si descrive, si toglie e il controllo dopo lo conferma", async ({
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
  const code = `ES${tag}`.toUpperCase();
  const shop = uniq("Vetrina");
  const host = `login.${tag}.example.com`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
    name: shop,
    code,
    criticality: "high",
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${tag}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const found = (items: { address: string; way?: string }[]) =>
    call(ci, "POST", "/api/v1/devsecops/external-services", {
      format: "regia.devsecops/v1",
      service: { name: `${code.toLowerCase()}-web`, repository: `shop/${code}`, application: code },
      environment: "staging",
      complete: true,
      items,
    });
  await found([{ address: host, way: "call" }]);

  await login(page, "admin");
  await page.goto(`/external-services?q=${encodeURIComponent(host)}`);
  await expect(page.getByRole("tab", { name: "Servizi esterni" })).toHaveAttribute("aria-selected", "true");
  const row = page.getByTestId("group-new").getByTestId(`external-${host}`);
  await expect(row).toContainText("Da descrivere");
  await expect(row).toContainText(`Lo usa: ${shop}`);
  await expectNoHorizontalScroll(page);

  await row.getByRole("button", { name: "Descrivilo" }).click();
  const dialog = page.getByRole("dialog");
  const name = uniq("Accesso");
  await dialog.getByLabel("Nome", { exact: true }).fill(name);
  await dialog.getByLabel("Che cosa fa per noi").fill("Fa entrare i clienti");
  await dialog.getByRole("button", { name: "Salva" }).click();
  await expect(dialog).toBeHidden();

  await page.goto(`/external-services?q=${encodeURIComponent(name)}`);
  await expect(page.getByTestId("group-fix").getByTestId(`external-${name}`)).toContainText("Nessuno ne risponde");
  await page.getByRole("link", { name, exact: true }).click();
  await expect(page.getByTestId("external-todo")).toContainText("Non si sa che dati vede");

  // Lo stesso servizio nella scheda dell'applicazione, in DevSecOps e in Architettura.
  for (const path of [`/devsecops/applications/${app.key}`, `/e/${app.key}?tab=details`]) {
    await page.goto(path);
    await expect(page.getByTestId("external-of")).toContainText(name);
  }

  await page.getByTestId("external-of").getByRole("link", { name, exact: true }).click();
  await page.getByRole("button", { name: "Non si usa più" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Segna come tolto" }).click();
  await expect(page.getByTestId("external-todo")).toContainText("Il prossimo controllo dirà se non c'è davvero più");
  await found([]);
  await page.reload();
  await expect(page.getByTestId("external-todo")).toContainText("conferma che non c'è più");
  await ci.dispose();
  const mine = await call<{ items: { id: string; name: string }[] }>(req, "GET", "/api/v1/me/tokens");
  await call(req, "DELETE", `/api/v1/me/tokens/${mine.items.find((x) => x.name === `CI ${tag}`)!.id}`);
  await req.dispose();
});

test("con Architettura spenta la voce passa in DevSecOps, con DevSecOps spento resta in Architettura", async ({
  page,
}) => {
  await login(page, "admin");
  let off = "architecture";
  await page.route("**/api/v1/me", async (route) => {
    const r = await route.fetch();
    const me = await r.json();
    me.active_tenant.modules = { ...me.active_tenant.modules, architecture: true, devsecops: true, [off]: false };
    await route.fulfill({ response: r, json: me });
  });
  for (off of ["architecture", "devsecops"]) {
    await page.goto("/external-services");
    await expect(page.getByTestId("servizi-esterni")).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await expect(page.getByRole("navigation").getByRole("link", { name: "Servizi esterni" })).toHaveCount(1);
  }
});
