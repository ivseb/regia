// Menu per ruolo: una voce di lavoro (Board, Backlog, Il mio lavoro, Timesheet, Test, DevSecOps) compare solo a
// chi ci lavora davvero; l'amministratore vede tutto; una riga in fondo, «Mostra tutto il menu», riapre il
// resto e la scelta si ricorda. Le pagine nascoste restano raggiungibili dall'indirizzo.
import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

const NAV = "Navigazione principale";
const LAVORO = ["Board dei team", "Backlog e sprint", "Il mio lavoro", "Timesheet", "Rilasci", "DevSecOps"];

test("lo sponsor, che solo approva, non vede il lavoro dei team; «Mostra tutto il menu» lo riapre e si ricorda", async ({
  page,
}) => {
  await login(page, "sponsor");
  await page.goto("/richieste");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: /^Da fare/ }).first()).toBeVisible();
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Documenti", exact: true })).toBeVisible();
  for (const name of LAVORO) await expect(nav.getByRole("link", { name: new RegExp(`^${name}`) }), name).toHaveCount(0);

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
  await page.goto("/richieste");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Board dei team", exact: true })).toBeVisible();
  await expect(nav.getByRole("link", { name: /^Timesheet/ })).toBeVisible();
  // Chi scrive trova «Rilasci» in Delivery (R1): non deve cercarlo sotto DevSecOps.
  await expect(nav.getByRole("link", { name: "Rilasci", exact: true })).toBeVisible();
  // Due nomi per due pagine (A10): chi vede solo il budget apre «Budget», chi ha la finanza «Finanza».
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveAttribute("href", "/budget");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveCount(0);

  await login(page, "finanza");
  await page.goto("/richieste");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveAttribute("href", "/finanza");
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveCount(0);

  await login(page, "admin");
  await page.goto("/richieste");
  for (const name of [/^Board dei team$/, /^Backlog e sprint$/, /^Timesheet/, /^Rilasci$/, /^DevSecOps$/, /^Finanza$/])
    await expect(nav.getByRole("link", { name }), String(name)).toBeVisible();
  await expect(nav.getByTestId("menu-mostra-tutto")).toHaveCount(0);
});

test("chi vede solo il budget trova «Budget», che porta all'albero dei budget", async ({ page }) => {
  await login(page, "lead");
  await page.goto("/da-fare");
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Budget", exact: true })).toHaveAttribute("href", "/budget");
  await expect(nav.getByRole("link", { name: "Finanza", exact: true })).toHaveCount(0);
});

test("tutti partono da «Da fare», anche l'amministratore che segue le richieste", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/");
  await expect(page).toHaveURL(/\/da-fare$/);
});
