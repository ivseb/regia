import { test, expect } from "@playwright/test";
import { scegli, apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import type { Settings } from "../../src/workAreasApi";

test("area configuration previews membership before publishing", async ({ page }) => {
  const me = await login(page, "admin");
  await page.goto("/settings/work-areas");
  const name = uniq("Digital");
  await page.getByLabel("Nome dell’area").fill(name);
  await scegli(page.getByRole("combobox", { name: "Responsabile", exact: true }), {
    value: me.active_tenant!.member_id,
  });
  await page.getByRole("button", { name: "Controlla gli accessi" }).click();
  await expect(page.getByText("Dopo la modifica", { exact: false })).toBeVisible();
  const config = await call<Settings>(page.request, "GET", "/api/v1/work-areas/configuration");
  expect(config.areas.some((a) => a.name === name)).toBeFalsy();
  await expectNoHorizontalScroll(page);
});

test("business tracks a defect and attaches evidence from a phone", async ({ page, playwright, baseURL }) => {
  const me = await login(page, "richiedente");
  const { req, me: admin } = await apiAs(playwright, baseURL!, "admin");
  const path = "/api/v1/work-areas/configuration";
  const config = await call<Settings>(req, "GET", path);
  const team = config.teams.find((t) => t.ready)!;
  const app = config.applications[0];
  const name = uniq("Canali");
  await call(req, "POST", path, {
    name,
    mode: "restricted",
    owner: admin.active_tenant!.member_id,
    reason: "Configurazione",
    assignments: [{ member: me.active_tenant!.member_id, duty: "business" }],
    applications: [{ id: app.id, team: team.id }],
  });
  await req.dispose();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/portal");
  await page.getByRole("link", { name: "Le mie aree e le anomalie" }).click();
  await page.getByRole("button", { name: "Segnala un’anomalia" }).click();
  await scegli(page.getByRole("combobox", { name: "Applicazione", exact: true }), { value: app.id });
  await scegli(page.getByRole("combobox", { name: "Dove è successo", exact: true }), { value: "production" });
  const title = uniq("Pagamento");
  for (const [field, value] of [
    ["Titolo", title],
    ["Che cosa è successo", "Errore"],
    ["Che cosa ti aspettavi", "Conferma"],
    ["Chi è coinvolto", "Clienti"],
    ["Entro quando", "Oggi"],
  ]) {
    await page.getByLabel(field).fill(value);
  }
  await scegli(page.getByRole("combobox", { name: "Gravità", exact: true }), { value: "high" });
  await expectNoHorizontalScroll(page);
  await page.getByRole("button", { name: "Invia segnalazione" }).click();
  await expect(page.getByText(title)).toBeVisible();
  await expect(page.getByText("Apri nel backlog")).toHaveCount(0);
  await scegli(page.getByRole("combobox", { name: "Prossima azione", exact: true }), { value: "attach" });
  await page
    .getByLabel("File condiviso")
    .setInputFiles({ name: "riscontro.txt", mimeType: "text/plain", buffer: Buffer.from("Test") });
  await page.getByRole("button", { name: "Allega una prova" }).click();
  await expect(page.getByRole("link", { name: "riscontro.txt" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("assigned members open work areas from their daily tasks", async ({ page }) => {
  const me = await login(page, "admin");
  await call(page.request, "POST", "/api/v1/work-areas/configuration", {
    name: uniq("Mobile"),
    mode: "restricted",
    owner: me.active_tenant!.member_id,
    reason: "Configurazione",
  });
  await page.goto("/todo");
  await page.getByRole("link", { name: "Le mie aree e le anomalie" }).click();
  await expect(page.getByRole("heading", { name: "Aree di lavoro", exact: true })).toBeVisible();
});
