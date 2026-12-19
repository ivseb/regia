import { test, expect } from "@playwright/test";
import { call, login, uniq, scegli, expectNoHorizontalScroll } from "../fixtures";

test("program persists across lists and reloads without leaving the current view", async ({ page }) => {
  const me = await login(page, "admin");
  const name = uniq("Orizzonte");
  const program = await call<{ id: string }>(page.request, "POST", "/api/v1/org/programs/configuration", {
    name,
    mode: "restricted",
    owner: me.active_tenant!.member_id,
    reason: "Configurazione",
  });
  const picker = page.getByRole("combobox", { name: "Mostra il lavoro di" });
  await page.goto("/projects");
  await scegli(picker, { value: program.id });
  await expect(picker).toHaveAttribute("data-value", program.id);
  await expect(page).toHaveURL(/\/projects(?:\?|$)/);
  const spaces = page.waitForResponse(
    (r) => r.url().includes("/api/v1/work/spaces") && r.request().headers()["x-regia-scope"] === program.id,
  );
  await page.goto("/delivery/board");
  expect((await spaces).ok()).toBeTruthy();
  await expect(picker).toHaveText(new RegExp(name));
  await page.setViewportSize({ width: 768, height: 900 });
  await expect(page.getByRole("button", { name: /Cerca in tutta Regia/ })).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(picker).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.goto("/todo");
  await expect(picker).toHaveAttribute("data-value", program.id);
  await scegli(picker, { value: "" });
  await expect(page).toHaveURL(/\/todo(?:\?|$)/);
  await expectNoHorizontalScroll(page);
});

test("a unit can be the scope: lists show its part of the tree", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Reparto perimetro");
  const unit = await call<{ id: string }>(page.request, "POST", "/api/v1/org/units", { name, kind: "department" });
  const picker = page.getByRole("combobox", { name: "Mostra il lavoro di" });
  await page.goto("/projects");
  await scegli(picker, { value: unit.id });
  await expect(picker).toHaveText(new RegExp(name));
  const list = page.waitForResponse(
    (r) => r.url().includes("/api/v1/projects") && r.request().headers()["x-regia-scope"] === unit.id,
  );
  await page.reload();
  expect((await list).ok()).toBeTruthy();
  // Il reparto non ha team: la board dice che il perimetro nasconde gli spazi e permette di toglierlo.
  await page.goto("/delivery/board");
  await expect(page.getByText("Nessuno spazio nel perimetro scelto")).toBeVisible();
  await page.getByRole("button", { name: "Mostra tutto ciò che vedi" }).click();
  await expect(picker).toHaveAttribute("data-value", "");
  await expect(page.getByText("Nessuno spazio nel perimetro scelto")).toHaveCount(0);
});

test("chart opens the native person and group editors and prefills a program draft", async ({ page }) => {
  const me = await login(page, "admin");
  const parent = uniq("Direzione"),
    name = uniq("Canale");
  const create = (name: string, parent_id?: string) =>
    call<{ id: string }>(page.request, "POST", "/api/v1/org/units", { name, parent_id, kind: "department" });
  const root = await create(parent);
  const child = await create(name, root.id);
  await call(page.request, "PUT", "/api/v1/org/units/" + child.id + "/members/" + me.active_tenant!.member_id, {
    role: "manager",
  });
  await page.goto("/settings/organization");
  const chart = page.getByRole("region", { name: "Organigramma", exact: true });
  await chart.getByRole("button", { name: new RegExp(parent) }).click();
  await chart.getByRole("button", { name: new RegExp(name) }).click();
  await expect(chart.getByText("Nessun responsabile")).toHaveCount(0);
  await chart.getByRole("button", { name: /Responsabile$/ }).click();
  await expect(page.getByRole("dialog", { name: "Dettaglio della persona" })).toBeVisible();
  await page.keyboard.press("Escape");
  await scegli(chart.getByRole("combobox", { name: "Tutti i gruppi" }), { index: 1 });
  await expect(page.getByRole("dialog", { name: "Dettaglio del gruppo" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await chart.getByRole("link", { name: "Crea un programma per questa unità" }).click();
  await expect(page.getByRole("combobox", { name: /Unità dell’organigramma/ })).toHaveAttribute("data-value", child.id);
  await expectNoHorizontalScroll(page);
});
