// Visita guidata «La storia di una richiesta» (docs/development/guided-tour.md): si avvia dal menu e
// dal pannello «?», segue DEM-3 della demo di pagina in pagina, si usa da tastiera, resta dopo un
// ricaricamento, sul telefono non fa scorrere la pagina di lato e non ha violazioni axe gravi; in
// un'organizzazione senza richieste spiega a parole senza cambiare pagina. Più il «?» dei termini.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

type Violation = { id: string; impact: string; help: string; nodes: { target: string[] }[] };

async function axeSerious(page: Page): Promise<Violation[]> {
  await page.addScriptTag({ path: axePath });
  const all = await page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations.map((v: Violation) => ({
      id: v.id,
      impact: v.impact,
      help: v.help,
      nodes: v.nodes.slice(0, 5).map((n) => ({ target: n.target })),
    }));
  });
  return (all as Violation[]).filter((v) => v.impact === "serious" || v.impact === "critical");
}

const tour = (page: Page) => page.getByTestId("visita-guidata");

async function expectStep(page: Page, n: number, title: RegExp) {
  await expect(tour(page)).toContainText(`Passo ${n} di 11`);
  await expect(tour(page).getByRole("heading", { level: 2 })).toHaveText(title);
}

test("la visita segue DEM-3 dalla richiesta alla certificazione", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/requests");
  await page.getByTestId("avvia-visita").click();

  const dlg = page.getByRole("dialog", { name: "Tutto parte da una richiesta" });
  await expect(dlg).toBeVisible();
  await expect(dlg).toHaveAttribute("aria-modal", "false");
  await expect(dlg).toContainText("DEM-3 «Portale clienti B2B, seconda fase»");
  await expect(page).toHaveURL(/\/e\/DEM-3\?tab=summary/);
  await expect(page.getByRole("heading", { name: /Portale clienti B2B, seconda fase/, level: 1 })).toBeVisible();
  await expect(dlg.getByRole("button", { name: "Indietro" })).toBeDisabled();
  // Il fuoco va sul titolo del fumetto: il lettore di schermo annuncia il passo.
  await expect(dlg.getByRole("heading", { level: 2 })).toBeFocused();

  const next = () => tour(page).getByRole("button", { name: "Avanti" }).click();
  await next();
  await expectStep(page, 2, /Le valutazioni/);
  await expect(page).toHaveURL(/\/e\/DEM-3\?tab=assessments/);
  await expect(page.getByRole("tab", { name: /Valutazioni/ })).toHaveAttribute("aria-selected", "true");

  await next();
  await expectStep(page, 3, /Gli impatti/);
  await expect(page).toHaveURL(/tab=plan/);

  await next();
  await expectStep(page, 4, /L'approvazione/);
  await expect(page).toHaveURL(/tab=approvals/);

  // Il comitato ha approvato DEM-3 (scripts/dev-demo-project.sh): il passo apre il progetto, sui
  // work package delle applicazioni impattate.
  await next();
  await expectStep(page, 5, /Il progetto/);
  await expect(tour(page)).not.toContainText("non è ancora approvata");
  await expect(page).toHaveURL(/\/e\/PRJ-\d+\?tab=wp/);
  await expect(page.getByRole("heading", { name: /Portale clienti B2B, seconda fase/, level: 1 })).toBeVisible();
  await expect(page.getByRole("tab", { name: /Work package/ })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("tabpanel")).toContainText("Frontend area riservata");

  await next();
  await expectStep(page, 6, /Epic e story dei team/);
  await expect(page).toHaveURL(/\/e\/(INT|WEB)-\d+$/);
  await expect(page.locator("main").getByText("EPIC", { exact: false }).first()).toBeVisible();

  await next();
  await expectStep(page, 7, /Commit e produzione/);
  await expect(page.getByTestId("sezione-codice")).toBeVisible();

  await next();
  await expectStep(page, 8, /Il rilascio/);
  await expect(page).toHaveURL(/\/releases\//);

  await next();
  await expectStep(page, 9, /Le vulnerabilità/);
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilities$/);

  await next();
  await expectStep(page, 10, /La certificazione/);
  await expect(page).toHaveURL(/\/change\/DEM-3\/certification/);

  // Indietro torna alle vulnerabilità; un ricaricamento non perde il passo.
  await tour(page).getByRole("button", { name: "Indietro" }).click();
  await expectStep(page, 9, /Le vulnerabilità/);
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilities$/);
  await page.reload();
  await expectStep(page, 9, /Le vulnerabilità/);
  await next();
  await next();
  await expectStep(page, 11, /Ricapitolando/);
  await expect(tour(page).getByRole("link", { name: /Come si collegano le cose/ })).toHaveAttribute(
    "href",
    "https://ivseb.github.io/regia/documentazione/how-it-works/",
  );
  await tour(page).getByRole("button", { name: "Fine" }).click();
  await expect(tour(page)).toHaveCount(0);
});

test("dal pannello «?» e da tastiera: frecce per i passi, Esc per uscire", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/requests");
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  await page.keyboard.press("?");
  const help = page.getByRole("dialog", { name: "Scorciatoie da tastiera" });
  await expect(help.getByRole("heading", { name: "Come funziona Regia" })).toBeVisible();
  await help.getByRole("button", { name: "Inizia la visita guidata" }).click();
  await expect(help).toHaveCount(0);
  await expectStep(page, 1, /Tutto parte da una richiesta/);
  await expect(tour(page).getByRole("heading", { level: 2 })).toBeFocused();

  await page.keyboard.press("ArrowRight");
  await expectStep(page, 2, /Le valutazioni/);
  await expect(page).toHaveURL(/tab=assessments/);
  await page.keyboard.press("ArrowLeft");
  await expectStep(page, 1, /Tutto parte da una richiesta/);
  await expect(page).toHaveURL(/tab=summary/);
  await expect(tour(page).getByRole("heading", { level: 2 })).toBeFocused();
  // Con Tab dal titolo si arriva ai pulsanti («Indietro» è spento al primo passo).
  await page.keyboard.press("Tab");
  await expect(tour(page).getByRole("button", { name: "Avanti" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(tour(page).getByRole("button", { name: "Esci" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(tour(page)).toHaveCount(0);
  await expect(page).toHaveURL(/\/e\/DEM-3/);
});

test("sul telefono: fumetto in basso, nessuno scorrimento laterale, nessuna violazione axe grave", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "dm");
  await page.goto("/requests");
  await page.getByRole("button", { name: "Menu" }).click();
  await page.getByTestId("avvia-visita").click();
  await expectStep(page, 1, /Tutto parte da una richiesta/);
  await expect(page).toHaveURL(/\/e\/DEM-3/);
  const box = await tour(page).boundingBox();
  expect(box!.x).toBeGreaterThanOrEqual(0);
  expect(box!.x + box!.width).toBeLessThanOrEqual(375);
  expect(box!.height).toBeLessThanOrEqual(812 * 0.5 + 2);
  await expectNoHorizontalScroll(page);
  // I pulsanti sono da 44 px.
  const btn = await tour(page).getByRole("button", { name: "Avanti" }).boundingBox();
  expect(btn!.height).toBeGreaterThanOrEqual(44);
  expect(await axeSerious(page), "violazioni axe con la visita aperta").toEqual([]);

  await tour(page).getByRole("button", { name: "Avanti" }).click();
  await tour(page).getByRole("button", { name: "Avanti" }).click();
  await expectStep(page, 3, /Gli impatti/);
  await expect(page.getByRole("tab", { name: /Impatti nel tempo/ })).toBeInViewport();
  await expectNoHorizontalScroll(page);
  expect(await axeSerious(page), "violazioni axe sul passo degli impatti").toEqual([]);
  await tour(page).getByRole("button", { name: "Esci" }).click();
  await expect(tour(page)).toHaveCount(0);
});

test("senza richieste la visita spiega a parole e non cambia pagina", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const slug = `visita-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(req, "Org visita " + slug, slug);
  await req.dispose();
  await login(page, "admin", slug);
  await page.goto("/todo");
  await page.getByTestId("avvia-visita").click();
  await expectStep(page, 1, /Tutto parte da una richiesta/);
  await expect(tour(page)).toContainText("non c'è ancora una richiesta da mostrare");
  await expect(tour(page).getByRole("heading", { level: 2 })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expectStep(page, 2, /Le valutazioni/);
  await expect(page).toHaveURL(/\/todo$/);
});

test("il «?» accanto al tipo spiega il termine e porta alla documentazione", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/e/DEM-3");
  const hint = page.getByRole("button", { name: "Spiegazione del termine «Richiesta»" });
  await expect(hint).toHaveAttribute("aria-expanded", "false");
  await hint.focus();
  await page.keyboard.press("Enter");
  await expect(hint).toHaveAttribute("aria-expanded", "true");
  const box = page.locator('[data-term-box="richiesta"]');
  await expect(box).toContainText("Una richiesta è ciò che qualcuno chiede");
  await expect(box.getByRole("link", { name: /Come si collegano le cose/ })).toHaveAttribute(
    "href",
    "https://ivseb.github.io/regia/documentazione/how-it-works/#glossario",
  );
  // Con Tab si arriva al link, con Esc si chiude e il fuoco torna al «?».
  await page.keyboard.press("Tab");
  await expect(box.getByRole("link")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(box).toHaveCount(0);
  await expect(hint).toBeFocused();

  // Impatto: stesso aiuto con la sua definizione.
  await page.goto("/e/IMP-2");
  await page.getByRole("button", { name: "Spiegazione del termine «Impatto»" }).click();
  await expect(page.locator('[data-term-box="impatto"]')).toContainText("Un impatto è l'effetto della richiesta");
});
