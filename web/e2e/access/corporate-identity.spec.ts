// Identità aziendale: mappatura di un gruppo dell'IdP, token SCIM mostrato una volta,
// utente creato da SCIM senza ruoli, gruppo governato dall'IdP, revoca del token.
import { expect, test } from "@playwright/test";
import { call, login } from "../fixtures";

test("identità aziendale: mappatura, SCIM e gruppo governato", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const groupName = `Editori IdP ${tag}`;
  const group = await call<{ id: string }>(page.request, "POST", "/api/v1/admin/groups", {
    name: groupName,
  });

  // Nel gruppo si sceglie che le persone arrivano da un gruppo aziendale, anche prima di averlo mai visto.
  await page.goto(`/settings/people?tab=groups&sel=${group.id}`);
  await page.getByRole("radio", { name: "Arrivano da un gruppo aziendale" }).check();
  await expect(page.getByRole("combobox", { name: "Persona", exact: true })).toHaveCount(0);
  await page.getByLabel("Nome del gruppo aziendale").fill(`grp-${tag}`);
  await page.getByRole("button", { name: "Collega", exact: true }).click();
  // Finché la rubrica non lo manda, un nome scritto a mano resta in attesa.
  const waiting = page.getByText(
    `In attesa: la rubrica aziendale non ha ancora mandato un gruppo che si chiama «grp-${tag}»`,
  );
  await expect(waiting).toBeVisible();

  // Il vecchio indirizzo della scheda porta ad «Accesso e sicurezza», che dice chi usa il gruppo aziendale.
  await page.goto("/settings/people?tab=identity");
  await expect(page).toHaveURL(/\/settings\/access\?tab=identity/);
  await expect(page.getByRole("heading", { name: "Accesso e sicurezza", level: 1 })).toBeVisible();
  const row = page.getByRole("listitem").filter({ hasText: `grp-${tag}` });
  await expect(row.getByRole("link", { name: groupName })).toBeVisible();

  // Token SCIM: si vede una volta sola.
  await page.getByLabel("Nome del token (per esempio Entra ID)").fill(`e2e ${tag}`);
  await page.getByRole("button", { name: "Crea token" }).click();
  const box = page.getByRole("status").filter({ hasText: "Token SCIM: copialo ora" });
  const token = (await box.locator("code").innerText()).trim();
  expect(token).toMatch(/^scim_/);
  await expect(page.getByText("Fonte dei gruppi: SCIM")).toBeVisible();

  // L'IdP crea una persona e la mette nel gruppo: entra senza ruoli diretti.
  const auth = { Authorization: `Bearer ${token}`, "Content-Type": "application/scim+json" };
  const email = `scim-${tag}@demo.test`;
  const u = await page.request.post("/scim/v2/Users", {
    headers: auth,
    data: { userName: email, displayName: `Persona SCIM ${tag}`, active: true },
  });
  expect(u.status()).toBe(201);
  const user = await u.json();
  const g = await page.request.post("/scim/v2/Groups", {
    headers: auth,
    data: { displayName: `Editori ${tag}`, externalId: `grp-${tag}`, members: [{ value: user.id }] },
  });
  expect(g.status()).toBe(201);

  await page.goto(`/settings/people?tab=members&sel=${user.id}`);
  const member = page.getByRole("row").filter({ hasText: `Persona SCIM ${tag}` });
  await expect(member.getByText("dalla rubrica aziendale")).toBeVisible();

  // Il gruppo di Regia è governato dall'IdP: niente aggiunte a mano.
  await page.goto(`/settings/people?tab=groups&sel=${group.id}`);
  await expect(page.getByText(/Chi è nel gruppo aziendale .* è anche qui/)).toBeVisible();
  await expect(waiting).toHaveCount(0);
  await expect(page.getByRole("combobox", { name: "Persona", exact: true })).toHaveCount(0);
  await expect(page.getByText(`Persona SCIM ${tag}`)).toBeVisible();

  // Revoca dall'interfaccia: il token non vale più.
  await page.goto("/settings/access");
  const tok = page.getByRole("listitem").filter({ hasText: `e2e ${tag}` });
  await tok.getByRole("button", { name: "Revoca" }).click();
  await tok.getByRole("button", { name: "Conferma la revoca" }).click();
  await expect(tok).toHaveCount(0);
  const after = await page.request.get("/scim/v2/Users", { headers: auth });
  expect(after.status()).toBe(401);
});
