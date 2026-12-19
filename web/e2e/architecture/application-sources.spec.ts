import { test, expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { call, createTenant, login, scegli, expectNoHorizontalScroll } from "../fixtures";

test("application sources follow catalog consent", async ({ page }) => {
  const slug = "source-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(page.request, "Catalogo applicativo", slug);
  await login(page, "admin", slug);
  await call(page.request, "PUT", "/api/v1/tenant/modules", {
    modules: { discovery: true, architecture: true, devsecops: true },
  });
  await call(page.request, "POST", "/api/v1/admin/groups", { name: "Analisti catalogo" });
  const app = await call(page.request, "POST", "/api/v1/architecture/applications", {
    name: "Gestione ordini",
    code: "ORD",
  });
  await page.goto(`/e/${app.key}?tab=details`);
  const sources = page.getByTestId("application-sources");
  await sources.getByRole("button", { name: "Collega repository GitHub" }).click();
  await scegli(sources.getByRole("combobox", { name: "Origine del codice" }), "GitHub pubblico in sola lettura");
  await sources.getByLabel(/^URL pubblico/).fill("https://github.com/esempio/ordini");
  await sources.getByLabel("Ramo di analisi").fill("release/next");
  await sources.getByLabel(/^Autorizza Discovery/).check();
  await sources.getByLabel("Cerca una persona o un gruppo").fill("Analisti catalogo");
  await sources.getByRole("button", { name: "+ Gruppo · Analisti catalogo" }).click();
  const save = sources.getByRole("button", { name: "Salva configurazione" });
  await expect(save).toBeDisabled();
  await sources.getByLabel(/^Motivazione/).fill("Conferma del ramo del catalogo");
  await save.click();
  await expect(sources.getByText("Discovery autorizzata")).toBeVisible();
  await page.reload();
  await expect(sources.getByText(/release\/next/)).toBeVisible();
  await page.setViewportSize({ width: 390, height: 900 });
  await expectNoHorizontalScroll(page);
  await sources.getByRole("button", { name: "Configura", exact: true }).click();
  await expect(sources.getByRole("button", { name: "Rimuovi Analisti catalogo" })).toBeVisible();
  await expectNoHorizontalScroll(page);
  await sources.getByLabel(/^Autorizza Discovery/).uncheck();
  await expect(sources.getByTestId("source-readers")).toBeHidden();
  await sources.getByLabel(/^Motivazione/).fill("Revoca consenso alla lettura");
  await save.click();
  await expect(sources.getByText("Escluso da Discovery")).toBeVisible();
});
