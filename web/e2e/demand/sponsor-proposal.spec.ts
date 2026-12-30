// Lo sponsor di una richiesta nuova si propone dall'organigramma: chi guida l'unità che chiede o, se è chi apre la
// richiesta, chi sta sopra. Si può cambiare; nel portale si sceglie con un clic.
import { expect, test } from "@playwright/test";
import { call, login, scegli } from "../fixtures";
import { newNotebook } from "../discovery/notebookHelpers";

test("sponsor proposto dall'organigramma, a mano e dal portale", async ({ page }) => {
  const { slug, members } = await newNotebook(page);
  const api = page.request;
  await login(page, "admin", slug);
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { demand: true } });
  const unit = (name: string, kind: string, manager_id: string, parent_id?: string) =>
    call(api, "POST", "/api/v1/org/units", { name, kind, manager_id, parent_id });
  const above = await unit("Direzione clienti", "division", members.lead);
  await unit("Area digitale", "department", members.dm, above.id);
  await unit("Assistenza", "department", members.pmo, above.id);
  const entry = await call(api, "POST", "/api/v1/portal/catalog", { label: "Una idea", type: "business_request" });
  const key = entry.key as string;
  await call(api, "PUT", `/api/v1/portal/catalog/${key}`, {
    form: { ...(entry.draft ?? entry.form), sponsor: { mode: "requester" } },
  });
  await call(api, "POST", `/api/v1/portal/catalog/${key}/publish`, {});

  await login(page, "dm", slug);
  await page.goto("/requests/new");
  const sponsor = page.getByLabel("Sponsor");
  await expect(sponsor).toContainText("Bruno Galli");
  await expect(page.getByText("È responsabile di «Direzione clienti».")).toBeVisible();
  // La proposta segue l'unità, finché la persona non sceglie.
  const unitField = page.getByRole("combobox", { name: "Unità responsabile" });
  await scegli(unitField, /Assistenza/, { cerca: "Assistenza" });
  await expect(sponsor).toContainText("Carla Riva");
  await scegli(sponsor, "— da definire —");
  await scegli(unitField, /Area digitale/, { cerca: "Area" });
  await expect(sponsor).toContainText("da definire");
  await page.screenshot({ path: test.info().outputPath("a-mano.png"), fullPage: true });

  await page.goto(`/portal/new?kind=${key}`);
  const usual = page.getByTestId("sponsor-usual");
  await expect(usual).toContainText("Di solito è Bruno Galli, responsabile di «Direzione clienti».");
  await page.screenshot({ path: test.info().outputPath("portale.png"), fullPage: true });
  await usual.getByRole("button", { name: "Scegli Bruno Galli" }).click();
  await expect(page.getByRole("group", { name: "Sponsor" })).toContainText("Bruno Galli");
  await expect(usual).toHaveCount(0);
});
