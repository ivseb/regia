// Perimetro, roadmap e programmi: un filtro si offre solo dove cambia qualcosa, e dice quando non trova niente.
import { expect, test } from "@playwright/test";
import { call, login, scegli, uniq } from "../fixtures";

test("the scope is neither offered nor applied where the numbers are of the whole organisation", async ({ page }) => {
  const me = await login(page, "admin");
  const program = await call<{ id: string }>(page.request, "POST", "/api/v1/org/programs/configuration", {
    name: uniq("Perimetro"),
    mode: "restricted",
    owner: me.active_tenant!.member_id,
    reason: "Configurazione",
  });
  const picker = page.getByRole("combobox", { name: "Mostra il lavoro di" });
  await page.goto("/projects");
  await scegli(picker, { value: program.id });
  const asked = page.waitForRequest((r) => r.url().includes("/api/v1/finance/overview"));
  await page.goto("/finance");
  expect((await asked).headers()["x-regia-scope"]).toBeUndefined();
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(picker).toHaveCount(0);
  await page.goto("/projects");
  await expect(picker).toHaveAttribute("data-value", program.id);
});

test("the regulatory filter of the roadmap stands with the requests it narrows", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/roadmap");
  const box = page.getByRole("checkbox", { name: "solo obblighi normativi" });
  const projects = page.getByTestId("roadmap-progetti");
  await expect(projects).toBeVisible();
  await expect(box).toBeVisible();
  const [above, below] = [await projects.boundingBox(), await box.boundingBox()];
  expect(below!.y).toBeGreaterThan(above!.y + above!.height - 1);
  await box.check();
  await expect(box).toBeVisible();
});

test("the spaces of a program say when the search finds none", async ({ page }) => {
  await login(page, "admin");
  const many = await call<{ spaces?: unknown[] }>(page.request, "GET", "/api/v1/org/programs/configuration");
  for (let i = many.spaces?.length ?? 0; i < 9; i++)
    await call(page.request, "POST", "/api/v1/teams", { name: uniq("Team spazio") });
  await page.goto("/settings/programs");
  await page.getByLabel("Cerca uno spazio").fill("zzz-nessuno");
  await expect(page.getByText("Nessuno spazio trovato.")).toBeVisible();
  await page.getByLabel("Cerca uno spazio").fill("");
  await expect(page.getByText("Nessuno spazio trovato.")).toHaveCount(0);
});
