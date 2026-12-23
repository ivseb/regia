// La pagina iniziale con una vista per attività e i grafici che ognuno si fa: ogni ruolo trova la sua vista, chi ne
// ha più d'una un riepilogo davanti, le modifiche valgono solo per chi le fa, un grafico salvato va in una vista e
// da ogni valore si arriva alle voci che lo compongono.
import { expect, test, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";

const SHOTS = "test-results/schermate/home";
const NAV = "Navigazione principale";
const tabs = (page: Page) => page.getByRole("navigation", { name: "Le tue viste" });
const titles = (page: Page) => page.getByTestId("home-tiles").getByRole("heading", { level: 2 });

test("ogni ruolo parte dalla sua vista; le schede ci sono solo con più di una", async ({ page }) => {
  const cases = [
    ["dm", "requests", "Le richieste in breve"],
    ["pmo", "projects", "I progetti in breve"],
    ["rilasci", "releases", "I rilasci in breve"],
    ["sicurezza", "security", "La sicurezza in breve"],
  ];
  for (const [who, view, first] of cases) {
    await page.context().clearCookies();
    await login(page, who);
    await page.goto("/");
    await expect(page).toHaveURL(/\/home$/);
    // Altre prove possono dare alla stessa persona un secondo incarico, e con lui una seconda vista.
    const { views } = await call<{ views: { key: string }[] }>(page.request, "GET", "/api/v1/home");
    expect(views.map((v) => v.key)).toContain(view);
    await expect(titles(page).first()).toHaveText(views.length > 1 ? "In breve" : first);
    await expect(tabs(page)).toHaveCount(views.length > 1 ? 1 : 0);
    await page.goto(`/home?view=${view}`);
    await expect(titles(page).first()).toHaveText(first);
    await expect(page.getByRole("alert")).toHaveCount(0);
  }
});

test("chi segue più attività ha il riepilogo davanti, e la scheda scelta resta nell'indirizzo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/");
  await expect(titles(page).first()).toHaveText("In breve");
  await expect(tabs(page).getByRole("button", { name: "Riepilogo" })).toHaveAttribute("aria-current", "page");
  await tabs(page).getByRole("button", { name: "Richieste" }).click();
  await expect(page).toHaveURL(/\/home\?view=requests$/);
  await page.reload();
  await expect(titles(page).first()).toHaveText("Le richieste in breve");
});

test("chi non ha una vista se la aggiunge, la sistema e ci mette un grafico suo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const request = await newRequest(rq.req, uniq("Sala riunioni su prenotazione"));
  await rq.req.dispose();
  await login(page, "arch");
  await call(page.request, "PUT", "/api/v1/home", { overview: null, views: [] });

  // Senza viste si parte da «Da fare»; «Inizio» propone quelle che la persona può leggere.
  await page.goto("/");
  await expect(page).toHaveURL(/\/todo$/);
  await page.getByRole("navigation", { name: NAV }).getByRole("link", { name: "Inizio", exact: true }).click();
  await page.getByRole("button", { name: "Aggiungi la vista Richieste" }).click();
  await expect(titles(page).first()).toHaveText("Le richieste in breve");

  // Si sposta un riquadro e se ne toglie un altro: annullando non cambia niente, salvando resta.
  await page.getByRole("button", { name: "Personalizza" }).click();
  await page.getByRole("button", { name: "Togli: Attesa media delle richieste per team" }).click();
  await page.getByRole("button", { name: "Annulla" }).click();
  await expect(page.getByTestId("tile-requests_team")).toBeAttached();
  await page.getByRole("button", { name: "Personalizza" }).click();
  const later = page.getByRole("button", { name: "Sposta dopo: Le richieste in breve" });
  await later.click();
  await expect(titles(page).first()).toHaveText("Richieste aperte per fase");
  await expect(later).toBeFocused();
  await page.getByRole("button", { name: "Togli: Attesa media delle richieste per team" }).click();
  await page.screenshot({ path: `${SHOTS}/personalizza-1400.png`, fullPage: true });
  await page.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByRole("button", { name: "Personalizza" })).toBeVisible();
  await page.reload();
  await expect(titles(page).first()).toHaveText("Richieste aperte per fase");
  await expect(page.getByTestId("tile-requests_team")).toHaveCount(0);

  // Un grafico: per mese diventa una linea; premendo una barra si legge da quali richieste nasce.
  await page.getByRole("link", { name: "Crea grafico" }).click();
  await page.getByText("Mese", { exact: true }).click();
  await expect(page.getByRole("radio", { name: "Linea" })).toBeChecked();
  await page.getByText("Tabella", { exact: true }).click();
  await page.getByTestId("chart-preview").getByRole("button").last().click();
  await expect(page.getByTestId("chart-items").getByRole("listitem").filter({ hasText: request.key })).toBeVisible();
  await page.screenshot({ path: `${SHOTS}/grafico-1400.png`, fullPage: true });
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  const name = uniq("Arrivi per mese");
  await page.getByLabel("Nome", { exact: true }).fill(name);
  await page.getByRole("button", { name: "Salva il grafico" }).click();

  // Si torna alla vista da cui si era partiti, con il grafico in fondo.
  await expect(page).toHaveURL(/\/home\?view=requests$/);
  await expect(titles(page).last()).toContainText(name);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `${SHOTS}/inizio-375.png`, fullPage: true });
  await page.setViewportSize({ width: 1400, height: 900 });

  // «I miei grafici» dice dove sta; eliminandolo il riquadro lo racconta e la vista torna come di serie.
  await page.getByRole("navigation", { name: NAV }).getByRole("link", { name: "I miei grafici" }).click();
  const row = page.getByRole("listitem").filter({ hasText: name });
  await expect(row).toContainText("Nella pagina iniziale: Richieste");
  page.once("dialog", (d) => void d.accept());
  await row.getByRole("button", { name: "Elimina" }).click();
  await expect(row).toHaveCount(0);
  await page.goto("/home");
  await expect(page.getByText("Questo grafico è stato eliminato o non è più condiviso con te.")).toBeVisible();
  await page.getByRole("button", { name: "Personalizza" }).click();
  await page.getByRole("button", { name: "Torna alla vista già pronta" }).click();
  await page.getByRole("button", { name: "Salva" }).click();
  await expect(titles(page).first()).toHaveText("Le richieste in breve");
  await expect(titles(page)).toHaveCount(5);
});

test("un grafico condiviso si apre in copia: chi lo riceve non cambia quello dell'altro", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const name = uniq("Vulnerabilità per gravità");
  const chart = await call<{ id: string }>(admin.req, "POST", "/api/v1/views", {
    page: "charts",
    kind: "report",
    name,
    query: "source=vulnerabilities&measure=count&by=severity",
    settings: { form: "bars" },
    scope: "tenant",
  });
  await login(page, "finanza");
  await page.goto("/charts");
  const row = page.getByRole("listitem").filter({ hasText: name });
  await expect(row).toContainText("Condiviso da Admin Demo");
  await expect(row.getByRole("button", { name: "Elimina" })).toHaveCount(0);
  await row.getByRole("link", { name: "Fanne una copia" }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Vulnerabilità aperte per gravità" })).toBeVisible();
  await page.getByRole("button", { name: "Salva una copia" }).click();
  const copy = uniq("La mia copia");
  await page.getByLabel("Nome", { exact: true }).fill(copy);
  await page.getByRole("button", { name: "Salva il grafico" }).click();
  await expect(page).toHaveURL(/\/charts$/);
  await expect(page.getByRole("listitem").filter({ hasText: copy })).toContainText("Lo vedi solo tu");
  await expect(row).toBeVisible();
  await call(admin.req, "DELETE", `/api/v1/views/${chart.id}`);
  await admin.req.dispose();
});

test("la fonte cambia le scelte: le vulnerabilità non hanno un budget", async ({ page }) => {
  await login(page, "sicurezza");
  await page.goto("/charts/new?measure=budget");
  await expect(page.getByRole("radio", { name: "Il budget richiesto" })).toBeChecked();
  await scegli(page.getByLabel("Parti da"), "Vulnerabilità aperte");
  await expect(page.getByRole("radio", { name: "Il budget richiesto" })).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 2, name: "Vulnerabilità aperte per applicazione" })).toBeVisible();
  await expect(page.getByRole("radio", { name: "Linea" })).toBeDisabled();
});

test("progetti e rilasci: si sceglie il periodo e da un valore si arriva alle voci", async ({ page }) => {
  await login(page, "pmo");
  await page.goto("/charts/new");
  const chart = page.getByTestId("chart-preview");
  await scegli(page.getByLabel("Parti da"), "Progetti aperti");
  await expect(chart.getByRole("heading", { level: 2, name: "Progetti aperti per andamento" })).toBeVisible();
  await expect(page.getByLabel("Periodo")).toHaveCount(0);
  await chart.getByRole("list").first().getByRole("button").first().click();
  await expect(page.getByTestId("chart-items").getByRole("link").first()).toHaveAttribute("href", /\/e\//);

  await scegli(page.getByLabel("Parti da"), "Rilasci in produzione");
  await expect(
    chart.getByRole("heading", { level: 2, name: "Rilasci in produzione per mese, ultimi 12 mesi" }),
  ).toBeVisible();
  await expect(page.getByRole("radio", { name: "Linea" })).toBeChecked();
  await scegli(page.getByLabel("Periodo"), "Ultimi 3 mesi");
  await page.getByText("Quanti sono andati male", { exact: true }).click();
  await expect(
    chart.getByRole("heading", { level: 2, name: "Rilasci andati male per mese, ultimi 3 mesi" }),
  ).toBeVisible();
  await expect(page.getByRole("radio", { name: "Com'è andato" })).toBeDisabled();
  // Il periodo resta nel collegamento: ricaricando si ritrova lo stesso grafico.
  await page.reload();
  await expect(
    chart.getByRole("heading", { level: 2, name: "Rilasci andati male per mese, ultimi 3 mesi" }),
  ).toBeVisible();
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});

test("ore: ognuno vede le proprie, il costo solo chi ha accesso alle tariffe", async ({ page }) => {
  await login(page, "dev");
  await page.goto("/charts/new?source=hours");
  await expect(page.getByRole("heading", { level: 2, name: "Le mie ore per richiesta, ultimi 3 mesi" })).toBeVisible();
  await expect(page.getByText("Vedi solo le tue ore.")).toBeVisible();
  await expect(page.getByRole("radio", { name: "Quanto costano" })).toHaveCount(0);
  await expect(page.getByRole("radio", { name: "Persona" })).toHaveCount(0);
  await expect(page.getByLabel("Team", { exact: true })).toHaveCount(0);
  // Un collegamento ricevuto da chi vede i costi non li apre.
  await page.goto("/charts/new?source=hours&measure=cost&by=team");
  await expect(page.getByText("Il costo delle ore lo vede solo chi ha accesso alle tariffe.")).toBeVisible();

  // Senza ore da contare non si parla della riga della stima, che non c'è.
  await page.context().clearCookies();
  await login(page, "pmo");
  await page.goto("/charts/new?source=hours&measure=estimate");
  await expect(page.getByText("Nessuna ora da contare nel periodo tra quelle che puoi vedere.")).toBeVisible();
  await expect(page.getByText("La riga verticale è la stima.")).toHaveCount(0);

  await page.context().clearCookies();
  await login(page, "finanza");
  await page.goto("/charts/new?source=hours");
  await expect(page.getByText("Vedi le ore di tutti.")).toBeVisible();
  await page.getByText("Quanto costano", { exact: true }).click();
  await expect(
    page.getByRole("heading", { level: 2, name: "Costo delle ore per richiesta, ultimi 3 mesi" }),
  ).toBeVisible();
  await expect(page.getByTestId("chart-preview").getByText("€").first()).toBeVisible();
});
