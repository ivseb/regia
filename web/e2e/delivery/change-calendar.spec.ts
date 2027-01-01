// Calendario dei change (/change/calendar): blocchi dei rilasci condivisi, vista mensile e a elenco su mobile;
// regola «Finestra di rilascio» con i tre interruttori del change.
import { expect, test } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

test("calendario dei change: un blocco condiviso si aggiunge, si vede e si toglie", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const label = uniq("Chiusura contabile");
  const today = new Date();
  // Il blocco di prova sta nel mese corrente, tra il 2 e il 3 se possibile, per non coprire «oggi».
  const day = new Date(today.getFullYear(), today.getMonth(), today.getDate() === 2 ? 5 : 2);
  const created = await call<{ id: string }>(req, "POST", "/api/v1/change-blackouts", {
    from: ymd(day),
    to: ymd(day),
    label,
    environments: ["prod"],
  });

  // Un change vero, con la sua finestra nel mese corrente.
  const apps = await call<{ items: { code: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  const changeTitle = uniq("Aggiornamento del motore tariffe");
  const finestra = new Date(today.getFullYear(), today.getMonth(), 15, 21, 0);
  await call<{ key: string }>(req, "POST", "/api/v1/changes", {
    title: changeTitle,
    class: "Normale",
    applications: [apps.items[0].code],
    window_start: finestra.toISOString(),
    window_end: new Date(finestra.getTime() + 3 * 3600_000).toISOString(),
  });

  await login(page, "admin");
  await page.goto("/change/calendar");
  await expect(page.getByRole("heading", { name: "Calendario dei change", level: 1 })).toBeVisible();
  // La voce di menu porta qui, e il change sta nella griglia con il suo colore di classe.
  await expect(page.getByRole("link", { name: "Calendario dei change" }).first()).toBeVisible();
  await expect(page.locator("div.grid-cols-7").getByText(changeTitle).first()).toBeVisible();
  const elenco = page
    .getByRole("region", { name: "Blocchi dei rilasci" })
    .or(page.locator("section").filter({ hasText: "Blocchi dei rilasci" }).last());
  await expect(elenco.getByText(label)).toBeVisible();
  // La griglia del mese mostra il blocco nella sua cella.
  await expect(page.locator("div.grid-cols-7").getByText(label)).toBeVisible();

  // Un blocco nuovo dal modulo.
  const label2 = uniq("Inventario");
  await page.getByLabel("Dal", { exact: true }).fill(ymd(new Date(today.getFullYear(), today.getMonth(), 20)));
  await page.getByLabel("Motivo").fill(label2);
  await page.getByLabel("Ambienti").fill("prod, collaudo");
  await page.getByRole("button", { name: "Aggiungi il blocco" }).click();
  const riga = elenco.getByRole("listitem").filter({ hasText: label2 });
  await expect(riga).toBeVisible();
  await expect(riga).toContainText("prod, collaudo");
  await riga.getByRole("button", { name: "Togli" }).click();
  await expect(riga.getByTestId("togli-blocco-conferma")).toContainText("prod, collaudo");
  await riga.getByTestId("togli-blocco-si").click();
  await expect(elenco.getByText(label2)).toHaveCount(0);

  // Mese successivo e ritorno.
  await page.getByRole("button", { name: "Mese successivo" }).click();
  await expect(elenco.getByText(label)).toHaveCount(0);
  await page.getByRole("button", { name: "Mese precedente" }).click();
  await expect(elenco.getByText(label)).toBeVisible();

  // Su mobile la griglia lascia il posto a un elenco per data, senza scorrimento orizzontale.
  await page.setViewportSize({ width: 390, height: 800 });
  await expect(page.locator("div.grid-cols-7")).toBeHidden();
  await expect(page.getByRole("list", { name: "Elenco per data" }).getByText(label)).toBeVisible();
  await expectNoHorizontalScroll(page);

  await call(req, "DELETE", `/api/v1/change-blackouts/${created.id}`);
  await req.dispose();
});

test("calendario dei change: chi non configura il gate vede i blocchi ma non il modulo", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/change/calendar");
  await expect(page.getByRole("heading", { name: "Calendario dei change", level: 1 })).toBeVisible();
  await expect(page.getByText("Puoi vedere i blocchi ma non cambiarli")).toBeVisible();
  await expect(page.getByRole("button", { name: "Aggiungi il blocco" })).toHaveCount(0);
});

test("gate di rilascio: la regola finestra ha gli interruttori del change", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const env = "cal" + Date.now().toString(36);
  await call(req, "PUT", `/api/v1/devsecops/gate/policies/${env}`, {
    mode: "warn",
    override_enabled: true,
    override_hours: 24,
    rules: [
      {
        kind: "window",
        enabled: true,
        level: "warn",
        params: { days: [1, 2, 3, 4, 5], from: "08:00", to: "18:00", timezone: "Europe/Rome", blackouts: [] },
      },
    ],
  });
  await login(page, "admin");
  await page.goto("/settings/gate");
  await page.getByRole("tab", { name: new RegExp(`^${env}`, "i") }).click();
  // La regola della finestra è una riga compatta: si apre per vederne i parametri.
  await page.getByTestId("gate-regola-apri-window").click();
  const uso = page.getByRole("checkbox", { name: /Un change autorizzato può rilasciare nella sua finestra/ });
  await expect(uso).toBeVisible();
  await expect(page.getByRole("link", { name: "Apri il calendario" })).toBeVisible();
  await uso.check();
  const emergenza = page.getByRole("checkbox", { name: /emergenza autorizzato può rilasciare a qualsiasi ora/ });
  await emergenza.check();
  await expect(uso).toBeChecked();
  await expect(emergenza).toBeChecked();
  // La bozza dice cosa cambia, a parole.
  await expect(page.getByRole("region", { name: "Bozza e pubblicazione" })).toContainText(
    "vale la finestra del change",
  );
  await call(req, "DELETE", `/api/v1/devsecops/gate/policies/${env}`);
  await req.dispose();
});
