// Requisiti in blocco sul progetto: chi coordina li accetta tutti con un pulsante solo, chi verifica conferma in una
// volta quelli pronti con una nota. I pulsanti compaiono solo se c'è qualcosa da fare.
import { test, expect } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

test("requisiti del progetto accettati e verificati in una volta", async ({ page, playwright, baseURL }) => {
  const root = await apiAs(playwright, baseURL!, "admin");
  const slug = `req-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(root.req, "Org requisiti " + slug, slug);
  await root.req.dispose();
  const { req: admin } = await apiAs(playwright, baseURL!, "admin", slug);
  const project = await call(admin, "POST", "/api/v1/projects", { title: "Nuovo CRM", template: "mixed" });
  await call(admin, "POST", `/api/v1/projects/${project.key}/items`, {
    kind: "work_package",
    title: "Area clienti",
    delivery_mode: "agile",
  });
  const team = await call(admin, "POST", "/api/v1/teams", { name: "Controlli" });
  for (const title of ["Piano di test", "Registro degli accessi"])
    await call(admin, "POST", `/api/v1/elements/${project.key}/requirements`, {
      title,
      text: title,
      scope: "project",
      verifier_team: team.id,
    });

  await login(page, "admin", slug);
  await page.goto(`/e/${project.key}?tab=requirements`);
  const bar = page.getByTestId("requisiti-in-blocco");
  await expect(bar.getByRole("button", { name: /^Verifica tutti/ })).toHaveCount(0);
  await bar.getByRole("button", { name: "Accetta tutti i requisiti (2)" }).click();
  await expect(bar.getByRole("status")).toContainText("Accetta 2 requisiti");
  await bar.getByRole("button", { name: "Conferma" }).click();
  await expect(bar.getByRole("status")).toContainText("2 requisiti accettati");
  await expect(bar.getByRole("button", { name: /^Accetta tutti/ })).toHaveCount(0);

  await bar.getByRole("button", { name: "Segna come realizzati (2)" }).click();
  await bar.getByRole("button", { name: "Conferma" }).click();

  await bar.getByRole("button", { name: "Verifica tutti quelli pronti (2)" }).click();
  await expect(bar.getByRole("button", { name: "Conferma" })).toBeDisabled();
  await bar.getByLabel("Che cosa hai controllato").fill("Visti in collaudo con il fornitore.");
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await bar.getByRole("button", { name: "Conferma" }).click();
  await expect(bar.getByRole("status")).toContainText("2 verifiche registrate");
  await expect(bar.getByRole("button")).toHaveCount(0);
  await admin.dispose();
});
