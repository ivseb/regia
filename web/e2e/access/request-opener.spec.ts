// Chi apre una richiesta non ne è lo sponsor, finché l'organizzazione non lo permette nella pagina dei ruoli.
import { expect, test } from "@playwright/test";
import { PASSWORD, apiAs, call, createTenant, login, scegli, uniq } from "../fixtures";

test("the opener of a request cannot be its sponsor until the organisation allows it", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const slug = `opener-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const platform = await apiAs(playwright, baseURL!, "admin");
  await createTenant(platform.req, uniq("Piccola azienda"), slug);
  await platform.req.dispose();
  const admin = await apiAs(playwright, baseURL!, "admin", slug);
  await call(admin.req, "POST", "/api/v1/setup/models/demand_project", {});
  const { items: roles } = await call<{ items: { id: string; key: string }[] }>(
    admin.req,
    "GET",
    "/api/v1/admin/roles",
  );
  const local = `titolare-${Date.now().toString(36)}`;
  const person = uniq("Tullia Titolare");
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

  await login(page, local, slug);
  await page.goto("/requests/new");
  await page.getByRole("textbox", { name: "Titolo" }).fill(uniq("Furgone nuovo"));
  await scegli(page.getByLabel("Sponsor"), person, { cerca: "Tullia" });
  await page.getByRole("button", { name: /^Crea/ }).click();
  await expect(page.getByText("Chi ha aperto la richiesta non può esserne lo sponsor")).toBeVisible();

  // Chi amministra lo permette, e la stessa richiesta si crea.
  const office = await (await browser.newContext({ baseURL })).newPage();
  await login(office, "admin", slug);
  await office.goto("/settings/people?tab=roles");
  const allow = office.getByRole("checkbox", {
    name: "Chi apre una richiesta può esserne lo sponsor e approvarne il budget",
  });
  await expect(allow).not.toBeChecked();
  await allow.click();
  await expect(allow).toBeChecked();
  await office.getByTestId("opener-rule").screenshot({ path: test.info().outputPath("opener-rule.png") });
  await office.context().close();

  await page.getByRole("button", { name: /^Crea/ }).click();
  await expect(page).toHaveURL(/\/e\//);
  await expect(page.getByTestId("persone-e-ruoli").locator('[data-role="sponsor"]')).toContainText(person);
  await admin.req.dispose();
});
