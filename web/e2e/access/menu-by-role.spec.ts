// Menu per ruolo: si vedono solo le aree su cui la persona lavora (ruoli, team, organi, scelta dell'organizzazione); l'amministratore vede tutto; una riga in fondo, «Mostra tutto il menu», riapre il
// resto e la scelta si ricorda. Le pagine nascoste restano raggiungibili dall'indirizzo.
import { expect, test } from "@playwright/test";
import { apiAs, createTenant, login } from "../fixtures";

const NAV = "Navigazione principale";
const LAVORO = ["Board dei team", "Backlog e sprint", "Il mio lavoro", "Timesheet", "Rilasci"];

test("lo sponsor, che solo approva, non vede il lavoro dei team; «Mostra tutto il menu» lo riapre e si ricorda", async ({
  page,
}) => {
  await login(page, "sponsor");
  await page.goto("/requests");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: /^Da fare/ }).first()).toBeVisible();
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Documenti", exact: true })).toBeVisible();
  for (const name of LAVORO) await expect(nav.getByRole("link", { name: new RegExp(`^${name}`) }), name).toHaveCount(0);

  await expect(nav.getByRole("button", { name: "DevSecOps", exact: true })).toHaveCount(0);

  const tutto = nav.getByTestId("menu-mostra-tutto");
  await expect(tutto).toHaveText("Mostra tutto il menu");
  await tutto.click();
  for (const name of [/^Board dei team$/, /^Backlog e sprint$/, /^Il mio lavoro$/, /^Timesheet/])
    await expect(nav.getByRole("link", { name }), String(name)).toBeVisible();

  // La scelta resta dopo il ricaricamento, e si può tornare al menu del proprio ruolo.
  await page.reload();
  await expect(nav.getByRole("link", { name: "Board dei team", exact: true })).toBeVisible();
  await nav.getByTestId("menu-mostra-tutto").click();
  await expect(nav.getByRole("link", { name: "Board dei team", exact: true })).toHaveCount(0);
});

test("la pagina nascosta resta raggiungibile dall'indirizzo e dalla ricerca", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/delivery/board");
  const nav = page.getByRole("navigation", { name: NAV });
  // La pagina aperta resta nel menu, così non si perde il filo.
  await expect(nav.getByRole("link", { name: "Board dei team", exact: true })).toHaveAttribute("aria-current", "page");
  await page.keyboard.press("ControlOrMeta+k");
  const dialog = page.getByRole("dialog", { name: "Palette dei comandi" });
  await dialog.getByRole("combobox").fill("backlog");
  await expect(dialog.getByRole("option", { name: /Backlog/ }).first()).toBeVisible();
});

test("lo sviluppatore vede la consegna; vede «Budget», la finanza «Finanza»; l'amministratore tutto", async ({
  page,
}) => {
  await login(page, "dev");
  await page.goto("/requests");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Board dei team", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: /^Timesheet/ })).toBeVisible();
  // Chi scrive trova «Rilasci» in Delivery: non deve cercarlo sotto DevSecOps.
  await expect(nav.getByRole("link", { name: "Rilasci", exact: true })).toBeVisible();
  // Due nomi per due pagine: chi vede solo il budget apre «Budget», chi ha la finanza «Finanza».
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveAttribute("href", "/budget");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveCount(0);

  await login(page, "finanza");
  await page.goto("/requests");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveAttribute("href", "/finance");
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveCount(0);
  // Chi tiene i budget non lavora sulle board né sulla sicurezza, e non configura l'organizzazione.
  for (const name of ["Board dei team", "Rilasci", "Architettura", "Configurazione"])
    await expect(nav.getByRole("link", { name, exact: true }), name).toHaveCount(0);
  await expect(nav.getByRole("button", { name: "DevSecOps", exact: true })).toHaveCount(0);

  await login(page, "admin");
  await page.goto("/requests");
  for (const name of [/^Board dei team$/, /^Backlog e sprint$/, /^Timesheet/, /^Rilasci$/, /^Finanza$/])
    await expect(nav.getByRole("link", { name }), String(name)).toBeVisible();
  await expect(nav.getByRole("button", { name: "DevSecOps", exact: true })).toBeVisible();
  await expect(nav.getByTestId("menu-mostra-tutto")).toHaveCount(0);
});

test("chi vede solo il budget trova «Budget», che porta all'albero dei budget", async ({ page }) => {
  await login(page, "lead");
  await page.goto("/todo");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveAttribute("href", "/budget");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveCount(0);
});

test("l'amministratore che segue richieste e progetti parte dal riepilogo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/");
  await expect(page).toHaveURL(/\/home$/);
});

test("chi amministra sceglie che cosa trova nel menu chi ha un ruolo, e torna alla proposta", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Un'organizzazione sua: la scelta cambia il menu di tutti quelli che hanno il ruolo.
  const { req: platform } = await apiAs(playwright, baseURL!, "admin");
  const slug = `menu-${Date.now().toString(36)}`;
  await createTenant(platform, "Org menu " + slug, slug);
  await platform.dispose();
  await login(page, "admin", slug);
  await page.goto("/settings/people?tab=roles");
  await page.getByRole("button", { name: /^Finanza/ }).click();
  const areas = page.getByTestId("ruolo-menu");
  await expect(areas.getByRole("checkbox", { name: "Progetti" })).toBeChecked();
  await expect(areas.getByRole("checkbox", { name: "DevSecOps" })).not.toBeChecked();
  await expect(areas).toContainText("È la proposta di Regia");
  await areas.getByRole("checkbox", { name: "Architettura" }).click();
  await expect(areas).toContainText("L'ha scelto la tua organizzazione");
  await page.reload();
  await expect(areas.getByRole("checkbox", { name: "Architettura" })).toBeChecked();
  await areas.getByRole("button", { name: "Torna alla proposta" }).click();
  await expect(areas.getByRole("checkbox", { name: "Architettura" })).not.toBeChecked();
});
