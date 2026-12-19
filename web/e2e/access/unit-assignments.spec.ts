import { test, expect } from "@playwright/test";
import { call, login, uniq, scegli, expectNoHorizontalScroll } from "../fixtures";

test("an administrator assigns a role on a unit with a reason and revokes it", async ({ page }) => {
  const me = await login(page, "admin");
  const name = uniq("Reparto sinistri");
  await call(page.request, "POST", "/api/v1/org/units", { name, kind: "department" });
  const { items } = await call<{ items: { id: string; display_name: string }[] }>(
    page.request,
    "GET",
    "/api/v1/members",
  );
  const person = items.find((m) => m.id !== me.active_tenant!.member_id)!;

  await page.goto("/settings/organization");
  const chart = page.getByRole("region", { name: "Organigramma", exact: true });
  await chart.getByRole("button", { name: new RegExp(name) }).click();
  const section = chart.getByRole("region", { name: "Incarichi" });
  await expect(section.getByText("Nessun incarico su quest'unità.")).toBeVisible();
  await section.getByRole("button", { name: "Assegna un incarico" }).click();

  const dialog = page.getByRole("dialog", { name: new RegExp("Assegna un incarico") });
  await scegli(dialog.getByRole("combobox").first(), "Editor");
  await scegli(
    dialog.getByRole("combobox", { name: "Una persona" }),
    { value: person.id },
    { cerca: person.display_name },
  );
  await dialog.getByLabel("Motivo").fill("Copre le ferie del PM");
  await dialog.getByRole("button", { name: "Assegna", exact: true }).click();
  await expect(dialog).toHaveCount(0);

  const row = section.getByRole("listitem").filter({ hasText: person.display_name });
  await expect(row).toContainText("Editor");
  await expect(row).toContainText("Copre le ferie del PM");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);

  await row.getByRole("button", { name: "Revoca" }).click();
  const revoke = page.getByRole("dialog", { name: "Revoca dell'incarico" });
  await revoke.getByLabel("Motivo").fill("Rientro del PM");
  await revoke.getByRole("button", { name: "Revoca adesso" }).click();
  await expect(row).toContainText("concluso");
  await expect(row.getByRole("button", { name: "Revoca" })).toHaveCount(0);
});

test("the unit form sets who sees its work and the role of its members", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Reparto canali");
  const unit = await call<{ id: string }>(page.request, "POST", "/api/v1/org/units", { name, kind: "department" });
  await page.goto("/settings/organization");
  await page.getByRole("button", { name: `Modifica ${name}` }).click();
  const form = page.getByRole("form", { name: `Modifica ${name}` });
  await scegli(form.getByRole("combobox", { name: "Chi non ha incarichi vede" }), "Tutto, in lettura");
  await expect(form).toContainText("Tutti gli interni leggono il lavoro dell'unità");
  await scegli(form.getByRole("combobox", { name: "Ruolo di chi ne fa parte" }), "Collaboratore");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(form).toHaveCount(0);
  const { items } = await call<{ items: { id: string; visibility: string; member_role_name: string | null }[] }>(
    page.request,
    "GET",
    "/api/v1/org/units",
  );
  const saved = items.find((u) => u.id === unit.id)!;
  expect(saved.visibility).toBe("open");
  expect(saved.member_role_name).toBe("Collaboratore");
});
