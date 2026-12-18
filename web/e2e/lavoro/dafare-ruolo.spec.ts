// «Chi sei per Regia» in testa a «Da fare» (docs/sviluppo/lavoro.md): i profili vengono dai ruoli veri
// della persona (ruoli del tenant, ruoli sugli oggetti anche tramite i gruppi, team) e per ognuno c'è
// il prossimo passo; da lì parte anche la visita guidata.
import { test, expect } from "@playwright/test";
import { apriChiSei, expectNoHorizontalScroll, login } from "../fixtures";

test("il demand manager si riconosce dal gruppo e parte dalle richieste", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/da-fare");
  const box = await apriChiSei(page);
  await expect(box.getByRole("heading", { level: 2 })).toHaveText(/^Per Regia sei: Demand manager/);
  const row = box.locator('[data-profile="demand_manager"]');
  await expect(row).toContainText("prepara la decisione");
  await row.getByRole("link", { name: "Apri le richieste" }).click();
  await expect(page).toHaveURL(/\/richieste$/);
});

test("ogni persona vede i propri profili", async ({ page }) => {
  await login(page, "lead");
  await page.goto("/da-fare");
  await apriChiSei(page);
  await expect(page.getByTestId("chi-sei").getByRole("heading", { level: 2 })).toHaveText(
    "Per Regia sei: Project manager e Team Web",
  ); // PM di PRJ-1 nella demo (dev-demo-progetto.sh)
  await expect(page.getByTestId("chi-sei").getByRole("link", { name: "Apri la board" })).toHaveAttribute(
    "href",
    "/delivery/board",
  );

  await page.context().clearCookies();
  await login(page, "sponsor");
  await page.goto("/da-fare");
  await apriChiSei(page);
  await expect(page.getByTestId("chi-sei").locator('[data-profile="decider"]')).toContainText("Sponsor.");

  await page.context().clearCookies();
  await login(page, "sicurezza");
  await page.goto("/da-fare");
  await apriChiSei(page);
  await expect(
    page
      .getByTestId("chi-sei")
      .locator('[data-profile="assurance"]')
      .getByRole("link", { name: "Apri le valutazioni" }),
  ).toBeVisible();
});

test("sul telefono resta in colonna e avvia la visita guidata", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "finanza");
  await page.goto("/da-fare");
  const box = page.getByTestId("chi-sei");
  // Il riquadro parte chiuso, in una riga: «Sei: … · mostra» (sul telefono come sul computer).
  await expect(box).toHaveAttribute("aria-expanded", "false");
  await box.click();
  await expect(box.locator('[data-profile="finance"]')).toBeVisible();
  await expectNoHorizontalScroll(page);
  await box.getByRole("button", { name: "Come funziona Regia" }).click();
  await expect(page.getByTestId("visita-guidata")).toContainText("Passo 1 di 11");
  await expect(page).toHaveURL(/\/e\/DEM-3/);
});

test("un Lettore richiedente di una richiesta altrui non è invitato ad aprirne una", async ({ page }) => {
  // Lo sponsor della demo è solo Lettore: il server gli dà anche il profilo «richiedente» quando è
  // richiedente di un elemento; «Nuova richiesta» non gli va proposta, perché non può aprirne.
  await page.route("**/api/v1/me/profilo", async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    await route.fulfill({ response: res, json: { ...body, profiles: [...new Set([...body.profiles, "requester"])] } });
  });
  await login(page, "sponsor");
  await page.goto("/da-fare");
  const box = await apriChiSei(page);
  await expect(box.locator('[data-profile="decider"]')).toBeVisible();
  await expect(box.locator('[data-profile="requester"]')).toHaveCount(0);
  await expect(box.getByRole("link", { name: "Nuova richiesta" })).toHaveCount(0);
});
