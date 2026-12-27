// Chi crea un elemento dice di quale unità è: il proprio reparto è già proposto, chi non ne ha uno deve scegliere.
import { expect, test } from "@playwright/test";
import { PASSWORD, apiAs, call, createTenant, login, memberId, uniq } from "../fixtures";

test("a new item asks which unit it belongs to and proposes one's own department", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const slug = `owner-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const platform = await apiAs(playwright, baseURL!, "admin");
  await createTenant(platform.req, uniq("Assicurazione"), slug);
  await platform.req.dispose();
  const admin = await apiAs(playwright, baseURL!, "admin", slug);
  await call(admin.req, "POST", "/api/v1/setup/models/demand_project", {});
  const unit = (name: string, kind: string, parent_id?: string) =>
    call<{ id: string }>(admin.req, "POST", "/api/v1/org/units", { name, kind, parent_id });
  const companyName = uniq("Compagnia");
  const claimsName = uniq("Sinistri");
  const company = await unit(companyName, "company");
  const claims = await unit(claimsName, "department", company.id);
  await unit(uniq("Vendite"), "department", company.id);
  const { items: roles } = await call<{ items: { id: string; key: string }[] }>(
    admin.req,
    "GET",
    "/api/v1/admin/roles",
  );
  const local = `perito-${Date.now().toString(36)}`;
  const person = uniq("Piera Perito");
  const added = await call<{ link: { path: string } }>(admin.req, "POST", "/api/v1/admin/members", {
    email: `${local}@demo.test`,
    display_name: person,
    member_type: "standard",
    mode: "invite",
    role_ids: [roles.find((r) => r.key === "editor")!.id],
  });
  await call(admin.req, "POST", `/api/v1/auth/invitations/${added.link.path.split("/").pop()}/accept`, {
    display_name: person,
    password: PASSWORD,
  });
  const id = await memberId(admin.req, person);
  await call(admin.req, "PUT", `/api/v1/org/units/${claims.id}/members/${id}`, { role: "member" });

  // Il reparto è già proposto: basta il titolo.
  await login(page, local, slug);
  await page.goto("/requests/new");
  await expect(page.getByTestId("owner-unit")).toContainText(claimsName);
  await page.getByRole("textbox", { name: "Titolo" }).fill(uniq("Perizia dal telefono"));
  await page.getByRole("button", { name: /^Crea/ }).click();
  await expect(page).toHaveURL(/\/e\//);
  const key = page.url().split("/e/")[1].split(/[?#]/)[0];
  const sharing = await call<{ unit_name: string }>(admin.req, "GET", `/api/v1/elements/${key}/sharing`);
  expect(sharing.unit_name).toBe(claimsName);

  // Chi non sta in un reparto sceglie: senza risposta il progetto non si crea.
  const office = await (await browser.newContext({ baseURL })).newPage();
  await login(office, "admin", slug);
  await office.goto("/projects/new");
  await office.getByRole("textbox", { name: "Titolo", exact: true }).fill(uniq("Nuova sede"));
  await office.getByRole("button", { name: "Crea il progetto" }).click();
  await expect(office).toHaveURL(/\/projects\/new/);
  const field = office.getByTestId("owner-unit");
  await field.screenshot({ path: test.info().outputPath("owner-unit-empty.png") });
  await field.getByRole("button", { name: "È di tutta la società" }).click();
  await expect(field).toContainText(companyName);
  await field.screenshot({ path: test.info().outputPath("owner-unit-company.png") });
  await office.getByRole("button", { name: "Crea il progetto" }).click();
  await expect(office).toHaveURL(/\/e\//);
  await office.context().close();
  await admin.req.dispose();
});
