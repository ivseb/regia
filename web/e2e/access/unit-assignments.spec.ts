import { test, expect } from "@playwright/test";
import { apiAs, call, login, openSection, uniq, scegli, expectNoHorizontalScroll } from "../fixtures";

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
  await page.locator(`[data-unit="${name}"]`).click();
  const chart = page.getByRole("region", { name, exact: true });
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
  // Prima di salvare la finestra dice cosa cambia sull'ambito scelto.
  await expect(dialog.getByTestId("incarico-impatto")).toContainText(`in ${name} e sotto`);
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
  await page.locator(`[data-unit="${name}"]`).click();
  await page.getByRole("button", { name: "Modifica", exact: true }).click();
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

test("a unit manager without administration finds their units and gives a delegable role in their unit", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const { items } = await call<{ items: { id: string; display_name: string }[] }>(admin.req, "GET", "/api/v1/members");
  const lead = items.find((m) => m.display_name === "Paolo Riva")!;
  const helper = items.find((m) => m.display_name !== "Paolo Riva" && m.id !== admin.me.active_tenant!.member_id)!;
  const name = uniq("Reparto liquidazioni");
  // Due reparti: l'organizzazione è condivisa fra le prove, così il nome della voce non dipende dalle altre.
  for (const n of [name, uniq("Reparto perizie")])
    await call(admin.req, "POST", "/api/v1/org/units", { name: n, kind: "department", manager_id: lead.id });

  await login(page, "lead");
  await page.goto("/requests");
  const nav = page.getByRole("navigation", { name: "Navigazione principale" });
  await nav.getByRole("link", { name: "I miei reparti", exact: true }).click();
  await expect(page).toHaveURL(/\/my-units/);
  await page.locator(`[data-unit="${name}"]`).click();
  const chart = page.getByRole("article", { name, exact: true });
  await expect(chart.getByRole("button", { name: "Modifica" })).toHaveCount(0);
  const section = chart.getByRole("region", { name: "Incarichi" });
  await expect(section).toContainText("Puoi assegnare i ruoli delegabili");
  await section.getByRole("button", { name: "Assegna un incarico" }).click();
  const dialog = page.getByRole("dialog", { name: new RegExp("Assegna un incarico") });
  await dialog.getByRole("combobox").first().click();
  await expect(page.getByRole("option", { name: "Finanza" })).toHaveCount(0);
  await page.getByRole("option", { name: "Editor", exact: true }).click();
  await scegli(
    dialog.getByRole("combobox", { name: "Una persona" }),
    { value: helper.id },
    { cerca: helper.display_name },
  );
  await dialog.getByLabel("Motivo").fill("Aiuta sulle liquidazioni");
  await dialog.getByRole("button", { name: "Assegna", exact: true }).click();
  await expect(section.getByRole("listitem").filter({ hasText: helper.display_name })).toContainText(
    "dato dal responsabile",
  );
});

test("an item is shared with a unit from its page and the share can be removed", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Reparto liquidazioni");
  const unit = await call<{ id: string }>(page.request, "POST", "/api/v1/org/units", { name, kind: "department" });
  const { key } = await call<{ key: string }>(page.request, "POST", "/api/v1/work/spaces/WEB/items", {
    type: "story",
    title: uniq("Calcolo del rimborso"),
  });
  await page.goto(`/e/${key}`);
  const section = await openSection(page, "Unità e condivisione");
  await section.getByRole("button", { name: "Condividi con un'unità" }).click();
  await scegli(section.getByRole("combobox", { name: "Unità" }), { value: unit.id }, { cerca: name });
  await section.getByLabel("collabora").check();
  await section.getByLabel("Motivo").fill("Liquidazioni calcola i rimborsi");
  await section.getByRole("button", { name: "Salva" }).click();
  const list = section.getByRole("list", { name: "Unità con cui è condiviso" });
  await expect(list.getByRole("listitem").filter({ hasText: name })).toContainText("collabora");
  await expectNoHorizontalScroll(page);
  await list.getByRole("button", { name: `Togli la condivisione con ${name}` }).click();
  await expect(section.getByRole("list", { name: "Unità con cui è condiviso" })).toHaveCount(0);
});

test("an administrator assigns a role from the person's card, choosing the unit", async ({ page }) => {
  const me = await login(page, "admin");
  const name = uniq("Reparto incassi");
  await call(page.request, "POST", "/api/v1/org/units", { name, kind: "department" });
  const { items } = await call<{ items: { id: string; display_name: string }[] }>(
    page.request,
    "GET",
    "/api/v1/members",
  );
  const person = items.find((m) => m.id !== me.active_tenant!.member_id)!;

  await page.goto(`/settings/people?sel=${person.id}`);
  await page.getByRole("button", { name: "Assegna un incarico" }).click();
  const dialog = page.getByRole("dialog", { name: "Assegna un incarico" });
  await scegli(dialog.getByRole("combobox", { name: "Unità dell'incarico" }), name, { cerca: name });
  await scegli(dialog.getByRole("combobox").nth(1), "Editor");
  await expect(dialog.getByTestId("incarico-impatto")).toContainText("e sotto");
  await dialog.getByLabel("Fino al (compreso)").fill("2030-03-31");
  await dialog.getByLabel("Motivo").fill("Segue gli incassi");
  await dialog.getByRole("button", { name: "Assegna", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  // Lo stesso incarico compare anche fra le consegne da passare: qui conta la riga che si gestisce.
  const assigned = page
    .getByRole("listitem")
    .filter({ hasText: name })
    .filter({ has: page.getByRole("link", { name: "Gestisci l’incarico nell’unità" }) });
  await expect(assigned).toContainText("Editor");
  // La scheda dice dove vale l'incarico, da dove arriva e dove si cambia.
  await expect(assigned).toContainText(`${name} e le sotto-unità`);
  await expect(assigned).toContainText("Assegnazione diretta");
  await expect(assigned).toContainText("fino al 31/03/2030");
  await expect(assigned.getByRole("link", { name: "Gestisci l’incarico nell’unità" })).toBeVisible();

  // Dalla stessa finestra si passa ai ruoli sull'organizzazione: i ruoli che valgono solo su un'unità non ci sono.
  await page.getByRole("button", { name: "Assegna un incarico" }).click();
  await page.getByRole("button", { name: "Assegna sull’organizzazione" }).click();
  const org = page.getByRole("dialog", { name: "Assegna sull’organizzazione" });
  await org.getByRole("combobox", { name: "Ruolo da assegnare" }).click();
  await expect(page.getByRole("option", { name: /^Architetto/ })).toBeVisible();
  await expect(page.getByRole("option", { name: /^Lettura/ })).toHaveCount(0);
  await page.getByRole("option", { name: /^Architetto/ }).click();
  await org.getByRole("button", { name: "Assegna", exact: true }).click();
  await expect(org).toHaveCount(0);
  const wide = page
    .getByRole("listitem")
    .filter({ hasText: "Architetto" })
    .filter({ hasText: "Tutta l’organizzazione" });
  await expect(wide).toBeVisible();
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await wide.getByRole("button", { name: "Revoca" }).click();
  await expect(wide).toHaveCount(0);
});
