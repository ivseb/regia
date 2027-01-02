// Chi lavora le richieste grazie a un gruppo, e ne ha scritta una, resta su ciò che sta leggendo quando la prende in
// carico: non finisce sugli status report, che servono a chi ha solo chiesto e solo quando ce n'è uno.
import { test, expect } from "@playwright/test";
import { apiAs, login, newRequest, uniq } from "../fixtures";

test("prendere in carico una richiesta scritta da sé non cambia scheda", async ({ page, playwright, baseURL }) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { key } = await newRequest(dm.req, uniq("Scheda di apertura"));
  await dm.req.dispose();

  await login(page, "dm");
  await page.goto(`/requests/${key}`);
  const reading = page.getByRole("heading", { name: "Cosa si chiede" });
  await expect(reading).toBeVisible();
  await page.getByRole("button", { name: "Prendi in carico", exact: true }).click();
  await expect(page.getByRole("button", { name: "Prendi in carico", exact: true })).toHaveCount(0);
  await expect(reading).toBeVisible();
  await expect(page.getByRole("tab", { name: "Status report" })).toHaveCount(0);
});
