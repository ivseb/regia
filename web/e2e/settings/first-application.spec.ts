// Un'organizzazione appena nata, senza applicazioni: ogni pagina che ne ha bisogno dice a che cosa serve e da dove si
// comincia, e il pulsante c'è solo per chi può usarlo.
import { test, expect, type Page } from "@playwright/test";
import { call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const PAGES = [
  "/devsecops/map",
  "/devsecops/applications",
  "/devsecops/actions",
  "/my-applications",
  "/settings/links",
];

/** Ogni pagina mostra lo stato atteso, con o senza pulsante. */
async function each(page: Page, step: "register" | "enable" | "ask") {
  for (const path of PAGES) {
    await page.goto(path);
    const start = page.getByTestId("first-application");
    await expect(start, path).toHaveAttribute("data-step", step);
    await expect(start.getByRole("link"), path).toHaveCount(step === "ask" ? 0 : 1);
  }
}

test("senza applicazioni ogni pagina porta a registrare la prima, e poi si riempie", async ({ page }) => {
  test.setTimeout(180_000);
  const slug = uniq("nata")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-");
  const api = page.request;
  await login(page, "admin");
  await createTenant(api, slug, slug);
  await login(page, "admin", slug);

  // --- Chi amministra: con il catalogo spento lo accende, con il catalogo acceso registra.
  const modules = (architecture: boolean) => call(api, "PUT", "/api/v1/tenant/modules", { modules: { architecture } });
  await modules(false);
  await each(page, "enable");
  await modules(true);
  await each(page, "register");

  // --- Gli elenchi non ripetono «nessuna vista»: una frase sola dice come nasce la prima.
  await page.goto("/lists");
  await expect(page.getByText("se li salvi come vista, la ritrovi qui")).toHaveCount(1);
  await expect(page.getByTestId("elenchi")).not.toContainText("Viste salvate");

  // --- Chi può solo leggere sa a chi tocca, e non vede pulsanti.
  const roles = await call(api, "GET", "/api/v1/admin/roles");
  const { member_id } = await call(api, "POST", "/api/v1/admin/members", {
    email: `lettore@${slug}.test`,
    display_name: "Lettore",
    mode: "create",
    member_type: "standard",
    role_ids: [roles.items.find((r: { key: string }) => r.key === "viewer").id],
  });
  await call(api, "POST", "/api/v1/admin/impersonation", { member_id, read_only: true });
  await each(page, "ask");
  await page.goto("/architecture?tab=applications");
  await expect(page.getByTestId("catalog-start")).toContainText("le registra chi gestisce il catalogo");
  await call(api, "DELETE", "/api/v1/admin/impersonation");

  // --- Dal pulsante alla prima applicazione.
  await page.goto("/settings/links");
  await page.getByRole("link", { name: "Registra un'applicazione" }).click();
  await expect(page.getByTestId("catalog-start")).toContainText("basta il nome");
  await expect(page.locator("main table")).toHaveCount(0);
  await page.getByRole("button", { name: /applicazione/i }).click();
  await page.getByLabel("Nome").fill("Sportello");
  await page.getByRole("button", { name: "Crea", exact: true }).click();
  await expect(page.getByRole("link", { name: "Sportello" })).toBeVisible();

  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/settings/links");
  await expect(page.getByTestId("salute-collegamenti")).toContainText("0 applicazioni su 1");
  await expectNoHorizontalScroll(page);
  // --- Chi legge soltanto e non è referente non resta davanti a un'attesa senza fine: sa a chi chiedere.
  await call(api, "POST", "/api/v1/admin/impersonation", { member_id, read_only: true });
  for (const path of ["/devsecops/map", "/devsecops/applications", "/devsecops/actions", "/my-applications"]) {
    await page.goto(path);
    await expect(page.getByTestId("none-mine"), path).toContainText("chiedi a chi gestisce i team");
    await expect(page.getByTestId("none-mine").getByRole("link"), path).toHaveCount(0);
  }
  await call(api, "DELETE", "/api/v1/admin/impersonation");
  // --- Un'applicazione c'è, ma nessuno mi ha indicato come referente: si dice dove si fa.
  await page.goto("/my-applications");
  await expect(page.getByTestId("none-mine").getByRole("link", { name: "Apri i team" })).toBeVisible();
});
