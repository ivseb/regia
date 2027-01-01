// Chi dà i pareri in un'organizzazione nuova: nessuno è nominato d'ufficio, nemmeno chi amministra. Si sceglie un
// reparto dell'organigramma, oppure si dice che da noi quel parere non serve.
import { expect, test } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, scegli } from "../fixtures";
import { newOrganization } from "../sdlc-regulated-helpers";

test("a new organization has empty places and the administrator chooses who gives opinions", async ({ page }) => {
  await login(page, "admin");
  const org = await newOrganization(page.request);
  const me = await call<{ tenants: { slug: string; tenant_id: string }[] }>(page.request, "GET", "/api/v1/me");
  const tenant_id = me.tenants.find((t) => t.slug === org.slug)!.tenant_id;
  await call(page.request, "POST", "/api/v1/me/tenant", { tenant_id });
  await call(page.request, "POST", "/api/v1/setup/start", { choice: "regulated", finance: true });

  await page.goto("/settings/organization");
  await expect(page.locator("[data-unit]")).toHaveCount(0);
  await page.getByRole("button", { name: "Aggiungi reparto" }).click();
  const form = page.getByRole("region", { name: "Aggiungi reparto" });
  await form.getByLabel("Nome", { exact: true }).fill("Ufficio legale");
  await form.getByRole("button", { name: "Aggiungi", exact: true }).click();
  await page.getByRole("button", { name: "Chiudi" }).click();

  // «Inizia da qui» ricorda che cosa manca e porta alla scelta.
  await page.goto("/settings/setup");
  await page.getByTestId("passo-advice").getByRole("link").click();
  const panel = page.getByRole("region", { name: "Chi dà i pareri" });
  const privacy = panel.getByRole("combobox", { name: /Privacy/ });
  await expect(privacy).toContainText("Da assegnare");
  // I pareri e i reparti arrivano con due richieste indipendenti.
  await expect(page.locator('[data-unit="Ufficio legale"]')).toHaveCount(1);
  await scegli(privacy, "Ufficio legale");
  await expect(page.locator('[data-unit="Ufficio legale"]')).toContainText("Dà il parere: Privacy");
  const infrastructure = panel.getByRole("combobox", { name: /Infrastruttura/ });
  await scegli(infrastructure, "Da noi non serve");
  await expect(infrastructure).toContainText("Da noi non serve");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await panel.getByRole("button", { name: "Chiudi" }).click();
  await expect(page.getByRole("button", { name: /3 pareri da assegnare/ })).toBeVisible();

  // I gruppi nascono vuoti.
  const groups = await call<{ items: { system: boolean; members: unknown[] }[] }>(
    page.request,
    "GET",
    "/api/v1/admin/groups",
  );
  expect(groups.items.filter((g) => !g.system && g.members.length > 0)).toEqual([]);
});
