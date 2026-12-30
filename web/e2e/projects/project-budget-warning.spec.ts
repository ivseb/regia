// L'avviso «manca il budget approvato» del progetto: dice che cosa manca e chi lo prepara, solo finché serve e solo a
// chi il budget lo può vedere. Il server manda il budget nullo anche a chi non ne ha il permesso.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, uniq } from "../fixtures";

test("budget non approvato: prima dell'avvio, a lavori partiti e a progetto chiuso; niente a chi non vede il budget", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ id: string; key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Budget da preparare"),
    template: "agile",
    no_phases: true,
  });
  // Con una voce nel piano la Panoramica mostra lo stato del progetto.
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Prima parte",
    delivery_mode: "waterfall",
  });

  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=overview`);
  const warning = page.getByTestId("budget-non-approvato");
  await expect(warning).toContainText("Budget non approvato.");
  await expect(warning).toContainText("Lo prepara chi segue la finanza.");
  await expect(warning.getByRole("link")).toHaveAttribute("href", new RegExp(`/finance\\?.*request=${p.key}`));

  // Chi legge il progetto ma non il suo budget non sa se manca: nessun avviso.
  const dev = await apiAs(playwright, baseURL!, "dev");
  const seen = await call<{ numbers: { budget: unknown; budget_visible: boolean } }>(
    dev.req,
    "GET",
    `/api/v1/projects/${p.key}/overview`,
  );
  expect(seen.numbers).toMatchObject({ budget: null, budget_visible: false });
  await login(page, "dev");
  await page.goto(`/e/${p.key}?tab=overview`);
  await expect(page.getByTestId("semaforo")).toBeVisible();
  await expect(warning).toHaveCount(0);

  await advance(req, p.id, "In esecuzione");
  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=overview`);
  await expect(warning).toContainText("Il lavoro è partito senza un budget approvato.");

  await advance(req, p.id, "In chiusura", "Chiuso");
  await page.reload();
  await expect(page.getByTestId("semaforo")).toBeVisible();
  await expect(warning).toHaveCount(0);
  await dev.req.dispose();
  await req.dispose();
});
