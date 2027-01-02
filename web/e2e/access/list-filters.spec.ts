// Persone, organigramma e voci di una campagna: i filtri stanno nell'indirizzo e le azioni in blocco valgono solo su ciò
// che si vede.
import { expect, test } from "@playwright/test";
import { call, login, scegli, uniq } from "../fixtures";

const person = (page: import("@playwright/test").Page, name: string) =>
  call<{ member_id: string }>(page.request, "POST", "/api/v1/admin/members", {
    email: `${name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}@demo.test`,
    display_name: name,
    mode: "create",
  });

test("people filters are in the address and an empty list blames them", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Ada Filtri");
  await person(page, name);
  await page.goto("/settings/people");
  const search = page.getByPlaceholder("Cerca per nome o email");
  await search.fill(name);
  await expect(page).toHaveURL(/q=/);
  await expect(page.getByText(name).first()).toBeVisible();
  await page.reload();
  await expect(search).toHaveValue(name);
  await scegli(page.getByRole("combobox", { name: "Stato" }), { value: "suspended" });
  await expect(page.getByText("Nessun risultato. Prova a cambiare i filtri.")).toBeVisible();
});

test("bulk decisions reach only the items in view", async ({ page }) => {
  const me = await login(page, "admin");
  const tag = Date.now().toString(36);
  const group = await call<{ id: string }>(page.request, "POST", "/api/v1/admin/groups", { name: `Filtri ${tag}` });
  for (const name of [`Visibile ${tag}`, `Nascosto ${tag}`]) {
    const { member_id } = await person(page, name);
    await call(page.request, "POST", `/api/v1/admin/groups/${group.id}/members`, { member_id });
  }
  const c = await call<{ number: number }>(page.request, "POST", "/api/v1/access-reviews", {
    kind: "regia",
    title: `Filtri ${tag}`,
    default_reviewer_id: me.active_tenant!.member_id,
    scope: { parts: ["groups"], groups: [group.id] },
  });
  await page.goto(`/settings/access-reviews/${c.number}`);
  await page.getByRole("button", { name: "Lancia la campagna" }).click();
  await page.getByRole("button", { name: "Lancia: fotografa le voci e avvisa i revisori" }).click();
  await expect(page.getByText("Aperta", { exact: true })).toBeVisible();
  const row = (name: string) => page.getByRole("listitem").filter({ hasText: `${name} ${tag}` });
  await row("Visibile").getByRole("checkbox").check();
  await row("Nascosto").getByRole("checkbox").check();
  await page.getByPlaceholder("Cerca persona, conto o accesso").fill("Visibile");
  await expect(row("Nascosto")).toHaveCount(0);
  await expect(page.getByText("1 voce scelta")).toBeVisible();
  const sent = page.waitForRequest((r) => r.method() === "POST" && /\/access-reviews\/.*\/decide$/.test(r.url()));
  await page.getByRole("button", { name: "Conferma le voci scelte" }).click();
  expect(((await sent).postDataJSON() as { ids: string[] }).ids).toHaveLength(1);
});

test("searching the chart puts aside «senza responsabile»", async ({ page }) => {
  await login(page, "admin");
  await call(page.request, "POST", "/api/v1/org/units", { name: uniq("Reparto scoperto"), kind: "department" });
  await page.goto("/settings/organization");
  const missing = page.getByRole("button", { name: /repart[oi] senza responsabile$/ });
  await missing.click();
  await expect(missing).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("searchbox", { name: "Cerca un reparto o una persona" }).fill("dir");
  await expect(missing).toHaveAttribute("aria-pressed", "false");
});
