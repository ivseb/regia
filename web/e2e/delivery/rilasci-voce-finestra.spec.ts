// Rilasci in Delivery (R1), finestra con data e ora e calendario dei rilasci (L26):
//  - chi scrive (qui lo sviluppatore) trova «Rilasci» nel menu e il pulsante «Pianifica un rilascio» disattivato, con chi concede il ruolo;
//  - il release manager pianifica un rilascio con la finestra, la vede nella pagina del rilascio e nel calendario,
//    e dal calendario apre «Pianifica un rilascio» già con il giorno scelto.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, mostraTutteDaFare } from "../fixtures";

test("chi non ha il ruolo vede «Rilasci» in Delivery e il pulsante disattivato con chi lo concede", async ({
  page,
}) => {
  await login(page, "dev2");
  await page.goto("/richieste");
  const voce = page
    .getByRole("navigation", { name: "Navigazione principale" })
    .getByRole("link", { name: "Rilasci", exact: true });
  await expect(voce).toBeVisible();
  await voce.click();
  await expect(page).toHaveURL(/\/rilasci$/);
  const bottone = page.getByTestId("apri-pianifica-disattivo");
  await expect(bottone).toBeVisible();
  await expect(bottone).toBeDisabled();
  await expect(page.getByTestId("pianifica-motivo")).toContainText("Release manager");
  await expect(page.getByTestId("pianifica-motivo")).toContainText("lo concede");
  await page.screenshot({ path: "test-results/rilasci-voce-disattivato.png", fullPage: true });
  // Lo stesso nell'elenco di tutti i rilasci.
  await page.goto("/rilasci?elenco=true");
  await expect(page.getByTestId("apri-pianifica-disattivo")).toBeDisabled();
});

test("la finestra del rilascio si legge nella pagina e nel calendario, e dal calendario si pianifica per quel giorno", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const rnd = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const code = `FN${rnd}`.toUpperCase();
  const appName = `Portale finestre ${rnd}`;
  await call(admin.req, "POST", "/api/v1/architecture/applications", { name: appName, code });
  await admin.req.dispose();

  // Il rilascio il 15 del mese, dalle 21:00 alle 23:30 nell'ora del browser (Europe/Rome nella
  // configurazione delle prove), qualunque sia il fuso della macchina che lancia la prova.
  const oggi = new Date();
  const g15 = `${oggi.getFullYear()}-${String(oggi.getMonth() + 1).padStart(2, "0")}-15`;
  const offset =
    new Intl.DateTimeFormat("en-US", { timeZone: "Europe/Rome", timeZoneName: "longOffset" })
      .formatToParts(new Date(`${g15}T12:00:00Z`))
      .find((p) => p.type === "timeZoneName")!
      .value.replace("GMT", "") || "+00:00";
  const inizio = new Date(`${g15}T21:00:00${offset}`);
  const fine = new Date(`${g15}T23:30:00${offset}`);
  const rm = await apiAs(playwright, baseURL!, "rilasci");
  const versione = `7.${Date.now() % 100000}.0`;
  const giorno = g15;
  const creato = await call<{ plan: { id: string } }>(rm.req, "POST", "/api/v1/devsecops/release-plans", {
    version: versione,
    application: code,
    planned_for: giorno,
    window_start: inizio.toISOString(),
    window_end: fine.toISOString(),
  });
  await rm.req.dispose();

  await login(page, "rilasci");
  // La pagina del rilascio dice a che ora esce.
  await page.goto(`/rilasci/${creato.plan.id}`);
  await expect(page.getByTestId("finestra-quando")).toContainText("21:00");
  await expect(page.getByTestId("finestra-quando")).toContainText("23:30");

  // L'elenco porta l'orario sotto la data.
  await page.goto(`/rilasci?elenco=true&app=${code}`);
  await expect(page.getByTestId("elenco-rilasci").getByTestId("finestra-orario")).toContainText("21:00");

  // Il calendario: il rilascio sta nella griglia del mese, con la finestra nel suggerimento.
  await page.goto("/change/calendario");
  await expect(
    page.getByRole("navigation", { name: "Rilasci" }).getByRole("link", { name: "Calendario dei change" }),
  ).toHaveAttribute("aria-current", "page");
  const evento = page
    .locator("div.grid-cols-7")
    .getByRole("button", { name: new RegExp(versione.replace(/\./g, "\\.")) });
  await expect(evento).toBeVisible();
  await expect(evento).toHaveAttribute("title", /21:00/);
  await page.screenshot({ path: "test-results/rilasci-calendario.png", fullPage: true });

  // «+» nel giorno 20: apre «Pianifica un rilascio» con la data già scritta.
  const mese = `${inizio.getFullYear()}-${String(inizio.getMonth() + 1).padStart(2, "0")}`;
  await page.getByTestId("pianifica-nel-giorno").nth(19).click();
  await expect(page).toHaveURL(new RegExp(`giorno=${mese}-20`));
  const form = page.getByTestId("pianifica-rilascio");
  await expect(form.getByLabel("Data prevista")).toHaveValue(`${mese}-20`);
  await expect(form.getByTestId("piano-finestra-inizio")).toHaveValue(`${mese}-20T00:00`);

  // Chi non ha il ruolo non ha il «+» nelle celle.
  await login(page, "dev2");
  await page.goto("/change/calendario");
  await expect(
    page.locator("div.grid-cols-7").getByRole("button", { name: new RegExp(versione.replace(/\./g, "\\.")) }),
  ).toBeVisible();
  await expect(page.getByTestId("pianifica-nel-giorno")).toHaveCount(0);
  await expect(page.getByTestId("apri-pianifica-disattivo")).toBeDisabled();
});

test("a 375 px la pagina dei rilasci e il calendario non scorrono di lato", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "dev2");
  for (const url of ["/rilasci", "/change/calendario"]) {
    await page.goto(url);
    await expect(page.getByTestId("apri-pianifica-disattivo")).toBeVisible();
    const largo = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    );
    expect(largo, url).toBe(false);
    await page.screenshot({ path: `test-results/rilasci-375${url.replace(/\//g, "-")}.png`, fullPage: true });
  }
});

test("ogni rilascio del pannello dice uno stato solo, in testa e nella riga", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/rilasci");
  await expect(page.getByTestId("pannello-rilasci")).toBeVisible();
  const rilasci = page.getByTestId("rilascio");
  await expect(rilasci.first()).toBeVisible();
  const n = await rilasci.count();
  for (let i = 0; i < n; i++) {
    const r = rilasci.nth(i);
    // Anche le destinazioni non valutate dal gate hanno un riepilogo, interno al rilascio.
    const intestazione = r.locator(":scope > summary");
    await expect(intestazione).toHaveCount(1);
    if (!(await r.evaluate((el) => (el as HTMLDetailsElement).open))) await intestazione.click();
    const stato = r.getByTestId("stato-rilascio");
    await expect(stato).toHaveCount(1);
    await expect(stato).toBeVisible();
    // La riga non dice più «mancano N cose»: lo stato è uno e sta in testa.
    await expect(intestazione).not.toContainText(/mancano? \w+ cos[ae]|non manca niente/);
  }
  await page.screenshot({ path: "test-results/rilasci-pannello-stato.png", fullPage: true });
});

test("le cose da decidere del DevSecOps arrivano in «Da fare» e la vista d'insieme ha il plurale giusto", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const dec = await call<{ items: unknown[]; products: number; total: number }>(
    admin.req,
    "GET",
    "/api/v1/devsecops/decisions",
  );
  await admin.req.dispose();
  await login(page, "admin");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const riga = page.getByTestId("devsecops-da-decidere");
  if (dec.items.length > 0) {
    await expect(riga).toBeVisible();
    await expect(riga).toContainText("da decidere nel DevSecOps");
    await riga.getByRole("link", { name: "Apri la vista d'insieme" }).click();
    await expect(page).toHaveURL(/\/devsecops$/);
  } else {
    await expect(riga).toHaveCount(0);
    await page.goto("/devsecops");
  }
  await expect(page.getByRole("heading", { name: "Vista d'insieme", level: 1 })).toBeVisible();
  // Il riepilogo non scrive mai «1 prodotti».
  await expect(page.getByTestId("decidere-riepilogo")).not.toContainText(/\b1 prodotti/);
  if (dec.items.length > 0 && dec.products === 1 && dec.total > 1)
    await expect(page.getByTestId("decidere-riepilogo")).toContainText(`in 1 prodotto su ${dec.total}`);
});
