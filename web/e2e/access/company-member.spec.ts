// Chi sta in un'unità come «Persona della società» legge e commenta, apre richieste e corregge le sue; sulle altre la
// scheda non offre comandi di modifica.
import { expect, test } from "@playwright/test";
import { PASSWORD, apiAs, call, login, memberId, uniq } from "../fixtures";

test("chi appartiene soltanto alla società apre una richiesta e non modifica quelle degli altri", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const { items: roles } = await call<{ items: { id: string; key: string }[] }>(
    admin.req,
    "GET",
    "/api/v1/admin/roles",
  );
  const role = (key: string) => roles.find((r) => r.key === key)!.id;
  const name = uniq("Società prova");
  const unit = await call<{ id: string }>(admin.req, "POST", "/api/v1/org/units", { name, kind: "department" });
  await call(admin.req, "PATCH", `/api/v1/org/units/${unit.id}`, { member_role_id: role("company_member") });
  const local = `impiegata-${Date.now().toString(36)}`;
  const person = uniq("Impiegata");
  const added = await call<{ link: { path: string } }>(admin.req, "POST", "/api/v1/admin/members", {
    email: `${local}@demo.test`,
    display_name: person,
    member_type: "standard",
    mode: "invite",
    role_ids: [role("viewer")],
  });
  await call(admin.req, "POST", `/api/v1/auth/invitations/${added.link.path.split("/").pop()}/accept`, {
    display_name: person,
    password: PASSWORD,
  });
  const id = await memberId(admin.req, person);
  await call(admin.req, "PUT", `/api/v1/org/units/${unit.id}/members/${id}`, { role: "member" });
  await login(page, local);
  const title = uniq("Richiesta di tutti");
  const theirs = await call<{ id: string }>(admin.req, "POST", "/api/v1/demand/requests", {
    title,
    unit_id: unit.id,
  });

  await page.goto(`/e/${theirs.id}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(title);
  await expect(page.getByRole("heading", { level: 1 }).getByRole("button")).toHaveCount(0);

  // Il portale non è la sua strada: dice da dove si aprono le richieste.
  await page.goto("/portal");
  await page.getByTestId("portale-solo-lettura").getByRole("link", { name: "Nuova richiesta" }).click();
  await expect(page).toHaveURL(/\/requests\/new/);
  const mine = uniq("Nuovo badge");
  await page.getByRole("textbox", { name: "Titolo" }).fill(mine);
  await page.getByRole("button", { name: /^Crea/ }).click();
  await expect(page).toHaveURL(/\/e\//);
  await expect(page.getByRole("heading", { level: 1 }).getByRole("button")).toContainText(mine);
  await admin.req.dispose();
});
