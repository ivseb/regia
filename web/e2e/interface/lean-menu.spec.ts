// Menu snello (web/src/nav.ts): una ventina di voci per l'amministratore, Configurazione ed Elenchi
// come indici, Portafoglio e Finanza a schede, azioni nelle testate delle pagine e in ⌘K, sezioni
// richiudibili ricordate nel browser. Gli indirizzi, «g» + lettera e i titoli delle pagine restano.
import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

const NAV = "Navigazione principale";

test("l'amministratore ha un menu corto: indici, schede e azioni fuori dal menu", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/requests");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Cruscotto", exact: true })).toBeVisible();
  // Prima erano circa 59 voci; ora le pagine sorelle e le impostazioni sono dietro una voce sola.
  // «Organi e sedute» è una voce propria per chi siede in un organo (l'amministratore lo presiede).
  // Finché il profilo non è arrivato il menu resta intero: si guarda quello definitivo.
  await expect.poll(() => nav.locator(".nav-voce:visible").count()).toBeLessThanOrEqual(24); // con «Rilasci» in Delivery, «Sicurezza in sintesi», «Inizio» e «I miei grafici»
  for (const name of ["Portafoglio", "Finanza", "Rischi e conformità", "Elenchi", "Configurazione"]) {
    await expect(nav.getByRole("link", { name, exact: true }), name).toBeVisible();
  }
  // DevSecOps ha più voci: è un'area che si apre, chiusa finché non serve.
  await expect(nav.getByRole("button", { name: "DevSecOps", exact: true })).toBeVisible();
  for (const name of [
    "Campagne",
    "Monitoraggio",
    "Indicatori",
    "Graduatoria",
    "Cabina di portafoglio",
    "Persone",
    "Programmi",
    "Webhook",
    "Nuova richiesta",
    "Nuovo progetto",
    "Metriche di consegna",
    "Vulnerabilità",
    "Conformità",
    "Privacy (DPO)",
    "Spazio dell'auditor",
  ]) {
    await expect(nav.getByRole("link", { name, exact: true }), name).toHaveCount(0);
  }
  // Le azioni sono nella testata delle pagine.
  // Le testate delle pagine (PageHeader), non il contenuto: lo stato vuoto può avere un pulsante uguale.
  const main = page.locator("main header");
  await expect(main.getByRole("link", { name: "Nuova richiesta" })).toBeVisible();
  await expect(main.getByRole("link", { name: "Portale richieste", exact: true })).toHaveAttribute("href", "/portal");
  // La pagina di chi risponde della sicurezza è una voce sua, dentro l'area DevSecOps aperta.
  await page.goto("/devsecops");
  await expect(nav.getByRole("link", { name: "Sicurezza in sintesi", exact: true })).toBeVisible();
  await page.goto("/projects");
  await expect(main.getByRole("link", { name: "Nuovo progetto" })).toBeVisible();

  // Portafoglio: quattro schede (Portafoglio, Campagne, Programmi e Comitati); la voce resta attiva su ognuna e il titolo è quello della scheda.
  await nav.getByRole("link", { name: "Portafoglio", exact: true }).click();
  const tabs = page.getByRole("navigation", { name: "Portafoglio" });
  await expect(tabs.getByRole("link")).toHaveText(["Portafoglio", "Campagne", "Programmi", "Organi e sedute"]);
  await tabs.getByRole("link", { name: "Campagne", exact: true }).click();
  await expect(page).toHaveURL(/\/campaigns$/);
  await expect(nav.getByRole("link", { name: "Portafoglio", exact: true })).toHaveAttribute("aria-current", "page");
  await tabs.getByRole("link", { name: "Organi e sedute", exact: true }).click();
  await expect(page).toHaveURL(/\/governance$/);
  await tabs.getByRole("link", { name: "Portafoglio", exact: true }).click();
  await expect(page).toHaveURL(/\/control-room$/);
  await expect(page.getByRole("heading", { name: "Portafoglio", level: 1 })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Portafoglio", exact: true })).toHaveAttribute("aria-current", "page");

  // Cruscotto: con il monitoraggio per eccezione e gli indicatori come schede.
  await nav.getByRole("link", { name: "Cruscotto", exact: true }).click();
  const cru = page.getByRole("navigation", { name: "Cruscotto" });
  await expect(cru.getByRole("link")).toHaveText(["Cruscotto", "Monitoraggio", "Indicatori"]);
  await cru.getByRole("link", { name: "Indicatori", exact: true }).click();
  await expect(page).toHaveURL(/\/indicators$/);
  await expect(nav.getByRole("link", { name: "Cruscotto", exact: true })).toHaveAttribute("aria-current", "page");

  // Finanza: le aree sono una scheda con un indirizzo suo.
  await nav.getByRole("link", { name: "Finanza", exact: true }).click();
  await expect(page).toHaveURL(/\/finance/);
  await page.getByRole("navigation", { name: "Finanza" }).getByRole("link", { name: "Aree", exact: true }).click();
  await expect(page).toHaveURL(/\/budget/);
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveAttribute("aria-current", "page");

  // Rilasci: una voce di Delivery, con il calendario come seconda scheda.
  await nav.getByRole("link", { name: "Rilasci", exact: true }).click();
  await expect(page).toHaveURL(/\/releases$/);
  const ril = page.getByRole("navigation", { name: "Rilasci" });
  await expect(ril.getByRole("link")).toHaveText(["Rilasci e certificazioni", "Calendario dei change"]);
  await expect(nav.getByRole("link", { name: "Rilasci", exact: true })).toHaveAttribute("aria-current", "page");
  await ril.getByRole("link", { name: "Calendario dei change" }).click();
  await expect(page).toHaveURL(/\/change\/calendar$/);
  await expect(nav.getByRole("link", { name: "Rilasci", exact: true })).toHaveAttribute("aria-current", "page");

  // DevSecOps: una voce per ogni domanda; i pannelli per servizio sono le schede di «Dettagli tecnici».
  await page.goto("/devsecops/map");
  for (const name of ["Sicurezza in sintesi", "Applicazioni", "Pipeline", "Test di sicurezza", "Dettagli tecnici"])
    await expect(nav.getByRole("link", { name, exact: true }), name).toBeVisible();
  await expect(nav.getByRole("link", { name: "Mappa", exact: true })).toHaveAttribute("aria-current", "page");
  const dso = page.getByRole("navigation", { name: "Dettagli tecnici" });
  await expect(dso).toHaveCount(0);
  await nav.getByRole("link", { name: "Pipeline", exact: true }).click();
  await expect(page.getByTestId("pannello-pipeline")).toBeVisible();
  await expect(dso).toHaveCount(0);
  await nav.getByRole("link", { name: "Dettagli tecnici", exact: true }).click();
  await expect(page).toHaveURL(/\/devsecops$/);
  await expect(dso.getByRole("link")).toHaveText([
    "Vista d'insieme",
    "Cruscotto",
    "Sviluppo",
    "Ambienti",
    "Vulnerabilità",
  ]);
  await expect(dso.getByRole("link", { name: "Vista d'insieme" })).toHaveAttribute("aria-current", "page");
  await dso.getByRole("link", { name: "Sviluppo" }).click();
  await expect(dso.getByRole("link", { name: "Sviluppo" })).toHaveAttribute("aria-current", "page");
  await expect(dso.getByRole("link", { name: "Vista d'insieme" })).not.toHaveAttribute("aria-current", "page");
  // Le metriche stanno in fondo ai pannelli.
  await page.goto("/releases");
  await page.locator("main").getByRole("link", { name: "Metriche di consegna" }).click();
  await expect(page).toHaveURL(/\/devsecops\/metrics/);
  await expect(nav.getByRole("link", { name: "Dettagli tecnici", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );

  // Rischi e conformità: le schede che i permessi lasciano (l'amministratore le vede tutte).
  await nav.getByRole("link", { name: "Rischi e conformità", exact: true }).click();
  await expect(page).toHaveURL(/\/risks/);
  const grc = page.getByRole("navigation", { name: "Rischi e conformità" });
  // Le schede stanno su una riga: quelle che non ci stanno sono in «Altro», in fondo (si contano anche quelle).
  await expect(grc.locator("a[href]:not([role=tab])")).toHaveCount(5); // con «Scadenze»
  const privacy = grc.locator("a[href='/privacy']");
  if (!(await privacy.isVisible())) await grc.getByTestId("schede-altro").locator("summary").click();
  await privacy.click();
  await expect(page).toHaveURL(/\/privacy/);
  await expect(nav.getByRole("link", { name: "Rischi e conformità", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );

  // Configurazione: l'indice porta alle pagine uscite dal menu; la voce resta attiva dentro.
  await nav.getByRole("link", { name: "Configurazione", exact: true }).click();
  await expect(page).toHaveURL(/\/settings$/);
  await page.getByRole("link", { name: "Apri Impostazioni dei progetti" }).click();
  await expect(page).toHaveURL(/\/settings\/projects$/);
  await expect(nav.getByRole("link", { name: "Configurazione", exact: true })).toHaveAttribute("aria-current", "page");
  // Il titolo della scheda del browser viene dalla pagina, anche se non è più una voce del menu.
  await expect(page).toHaveTitle("Progetti · Regia");

  // Elenchi: l'indice con i sette elenchi.
  await nav.getByRole("link", { name: "Elenchi", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Elenchi", level: 1 })).toBeVisible();
  await expect(page.getByTestId("elenchi").locator(":scope > li")).toHaveCount(7);
  await page.locator('a[href="/lists/risks"]').first().click();
  await expect(page).toHaveURL(/\/lists\/risks/);
  await expect(nav.getByRole("link", { name: "Elenchi", exact: true })).toHaveAttribute("aria-current", "page");
});

test("«g» + lettera e ⌘K raggiungono anche le pagine fuori dal menu", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/requests");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  // «g g» porta a Governance, che ora è una scheda del Portafoglio.
  await page.locator("body").press("g");
  await page.locator("body").press("g");
  await expect(page).toHaveURL(/\/governance$/);

  await page.keyboard.press("ControlOrMeta+k");
  const dialog = page.getByRole("dialog", { name: "Palette dei comandi" });
  const input = dialog.getByRole("combobox");
  await input.fill("nuovo progetto");
  await expect(dialog.getByRole("option", { name: /Nuovo progetto/ })).toBeVisible();
  await input.fill("accesso e sicurezza");
  await expect(dialog.getByRole("option", { name: /Accesso e sicurezza/ })).toBeVisible();
  await input.fill("elenchi");
  await dialog
    .getByRole("option", { name: /Elenchi/ })
    .first()
    .click();
  await expect(page).toHaveURL(/\/lists$/);
});

test("le sezioni si chiudono, restano chiuse dopo il ricaricamento e quella attiva è sempre aperta", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/requests");
  const nav = page.getByRole("navigation", { name: NAV });
  // La sezione della pagina attiva (Demand) non si chiude.
  await expect(nav.getByRole("link", { name: "Cruscotto", exact: true })).toBeVisible();
  await expect(nav.getByRole("button", { name: "Demand", exact: true })).toHaveCount(0);

  const delivery = nav.getByRole("button", { name: "Delivery", exact: true });
  await expect(delivery).toHaveAttribute("aria-expanded", "true");
  await delivery.click();
  await expect(delivery).toHaveAttribute("aria-expanded", "false");
  await expect(nav.getByRole("link", { name: "Board dei team" })).toBeHidden();

  await page.reload();
  await expect(nav.getByRole("button", { name: "Delivery", exact: true })).toHaveAttribute("aria-expanded", "false");
  await expect(nav.getByRole("link", { name: "Board dei team" })).toBeHidden();

  // Sulla pagina di una sezione chiusa, la sezione si apre da sola.
  await page.goto("/delivery/board");
  await expect(nav.getByRole("link", { name: "Board dei team" })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Board dei team" })).toHaveAttribute("aria-current", "page");
});

test.describe("telefono (375 px)", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("le testate richiudibili sono bersagli da 44 px", async ({ page }) => {
    await login(page, "admin");
    await page.goto("/requests");
    await page.locator("header").first().getByRole("button", { name: "Menu", exact: true }).click();
    const nav = page.getByRole("navigation", { name: NAV });
    for (const name of ["Delivery"]) {
      const box = await nav.getByRole("button", { name, exact: true }).boundingBox();
      expect(box!.height, `altezza di «${name}»`).toBeGreaterThanOrEqual(43.5);
    }
    for (const name of ["Configurazione", "Rischi e conformità"]) {
      const box = await nav.getByRole("link", { name, exact: true }).boundingBox();
      expect(box!.height, `altezza di «${name}»`).toBeGreaterThanOrEqual(43.5);
    }
  });
});
