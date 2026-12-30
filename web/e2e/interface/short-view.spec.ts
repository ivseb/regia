// Vista breve della richiesta e del progetto, e i ritocchi di chiarezza
//: schede con nomi chiari, barra della query chiusa per chi non la usa,
// titolo che apre il progetto, unità richiedente nei dati della domanda, avvisi della
// cabina cliccabili. Dati della demo: DEM-3 (approvata, in Pianificazione) e il progetto PRJ-1
// nato da lei, con sponsor@ come sponsor.
import { test, expect } from "@playwright/test";
import { call, login } from "../fixtures";

test("chi non pianifica apre la richiesta sulla vista breve e passa a «Mostra tutto»", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/e/DEM-3");
  const brief = page.getByTestId("vista-breve");
  await expect(brief).toBeVisible();
  for (const name of ["Come va", "Cosa tocca a te", "I numeri", "Chi è coinvolto"]) {
    await expect(brief.getByRole("region", { name })).toBeVisible();
  }
  await expect(brief.getByRole("region", { name: "Chi è coinvolto" })).toContainText("Sponsor");
  await expect(brief.getByRole("region", { name: "I numeri" })).toContainText("Stima dei costi");
  // Nella vista breve niente schede né colonna laterale.
  await expect(page.getByRole("tablist", { name: /schede/i })).toHaveCount(0);
  const sw = page.getByRole("group", { name: "Come mostrare la scheda" });
  await expect(sw.getByRole("button", { name: "Vista breve" })).toHaveAttribute("aria-pressed", "true");

  // «Mostra tutto»: le schede con i nomi nuovi; la scelta resta anche ricaricando.
  await sw.getByRole("button", { name: "Mostra tutto" }).click();
  await expect(brief).toHaveCount(0);
  await page.locator('[data-gruppo="analisi"]').click();
  await expect(page.getByRole("tab", { name: "Dati, stima e budget" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Valutazioni dei team" })).toBeVisible();
  await page.locator('[data-gruppo="seguito"]').click();
  await expect(page.getByRole("tab", { name: "Status report" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("tab", { name: "Status report" })).toBeVisible();
  // E si torna alla vista breve.
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByRole("menuitem", { name: "Vista breve" }).click();
  await expect(page.getByTestId("vista-breve")).toBeVisible();
  await expect(page).not.toHaveURL(/tab=/);
});

test("un link a una scheda apre la vista completa anche a chi preferisce quella breve", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/e/DEM-3?tab=approvals");
  await expect(page.getByTestId("vista-breve")).toHaveCount(0);
  await expect(page.getByRole("tab", { name: /Approvazioni/ })).toHaveAttribute("aria-selected", "true");
});

test("progetto: semaforo, numeri e persone nella vista breve dello sponsor", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/e/PRJ-1");
  const brief = page.getByTestId("vista-breve");
  await expect(brief).toBeVisible();
  await expect(brief.getByTestId("breve-semaforo")).toBeVisible();
  await expect(brief.getByRole("region", { name: "I numeri" })).toContainText("Avanzamento");
  // La fine prevista c'è quando il piano ha date: un numero che manca non occupa una casella.
  const { numbers } = await call<{ numbers: { end: string | null } }>(
    page.request,
    "GET",
    "/api/v1/projects/PRJ-1/overview",
  );
  await expect(brief.getByRole("region", { name: "I numeri" }).getByText("Fine prevista", { exact: true })).toHaveCount(
    numbers.end ? 1 : 0,
  );
  await expect(brief.getByRole("region", { name: "Chi è coinvolto" })).toContainText("Project manager");
  await brief.getByRole("button", { name: "Mostra tutti i dettagli" }).click();
  await expect(page.getByRole("tab", { name: "Panoramica" })).toHaveAttribute("aria-selected", "true");
});

test("chi pianifica apre la vista completa; la fila delle fasi della richiesta compare una volta", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/e/DEM-3");
  await expect(page.getByTestId("vista-breve")).toHaveCount(0);
  await expect(page.locator('[data-gruppo="richiesta"]')).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("Fase attuale: Pianificazione")).toBeVisible();
  // Le fasi stanno nel Percorso; la testata non ripete la barra.
  await expect(page.getByRole("group", { name: /^Fase: / })).toHaveCount(0);
});

test("richiesta appena inviata: Requisiti, Piano e Gate di rilascio non ci sono ancora", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/requests?q=" + encodeURIComponent('tipo: business_request fase: "Inviata"'));
  const first = page.getByRole("table").getByRole("rowgroup").nth(1).getByRole("link").first();
  const key = (await first.textContent())!.trim();
  await page.goto(`/e/${key}`);
  await page.locator('[data-gruppo="analisi"]').click();
  await expect(page.getByRole("tab", { name: "Dati, stima e budget" })).toBeVisible();
  for (const name of ["Requisiti", "Impatti nel tempo", "Gate di rilascio"])
    await expect(page.getByRole("tab", { name, exact: true })).toHaveCount(0);
  // Chiesta dal link, la scheda c'è.
  await page.goto(`/e/${key}?tab=plan`);
  await expect(page.getByRole("tab", { name: "Impatti nel tempo", exact: true })).toHaveAttribute(
    "aria-selected",
    "true",
  );
});

test("Richieste: niente barra della query per chi non la usa; il tipo nei filtri ha il suo nome", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/requests");
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "QUERY" })).toHaveCount(0);
  await expect(page.getByText("business_request")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /Tipo\s*è\s*Richiesta/ })).toBeVisible();
  await page.getByRole("button", { name: "Scrivi una query" }).click();
  await expect(page.getByRole("combobox", { name: "QUERY" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("combobox", { name: "QUERY" })).toBeVisible();
  await page.getByRole("button", { name: "Nascondi la query" }).click();
  await expect(page.getByRole("combobox", { name: "QUERY" })).toHaveCount(0);
});

test("Progetti: il titolo apre il progetto", async ({ page }) => {
  await login(page, "pmo");
  await page.goto("/projects");
  const table = page.getByRole("table", { name: "Progetti" });
  const row = table.getByRole("row").filter({ has: page.getByRole("link", { name: "PRJ-1", exact: true }) });
  const title = (await row.getByRole("link").nth(1).textContent())!.trim();
  await row.getByRole("link", { name: title }).click();
  await expect(page).toHaveURL(/\/e\/PRJ-1/);
});

test("l'unità richiedente si cambia nei dati della domanda, non nel budget", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/e/DEM-4?tab=details");
  await page.locator('[data-rimedio="estimate"]').getByRole("button", { name: "Modifica", exact: true }).click();
  const form = page.getByRole("form", { name: "Modifica i dati" });
  await expect(form.getByLabel("Unità richiedente")).toBeVisible();
  await expect(page.getByRole("region", { name: "Budget e costi" }).getByLabel("Unità richiedente")).toHaveCount(0);
});
