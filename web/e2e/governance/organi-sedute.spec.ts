// Organi e sedute (verifica di usabilità, giro 10/12): nuovo organo con i campi obbligatori segnati e l'errore
// sotto il campo, «Dove interviene questo organo» a organo salvato, «Cambia giorno o ora» su una serie di
// finestre e «Riunisci questi organi» per chi ne ha due dello stesso tipo.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

test("nuovo organo: obbligatori segnati, errore sotto il campo e «Dove interviene»", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/governance");
  await expect(page.getByRole("heading", { name: "Organi e sedute" })).toBeVisible();
  await page.getByRole("button", { name: "Nuovo organo" }).click();
  const nome = uniq("Comitato di prova");
  const form = page.locator("form", { has: page.getByLabel(/^Nome/) });
  // K22: il tipo iniziale è vuoto, da scegliere («Scegli il tipo»), né «Steering committee» né «Altro organo» già messo.
  await expect(form.locator("#organo-tipo")).toContainText("Scegli il tipo");
  await expect(form.getByText("obbligatorio").first()).toBeVisible();
  await form.getByRole("button", { name: "Crea l'organo" }).click();
  await expect(form.getByRole("alert").filter({ hasText: "Scrivi il nome" })).toBeVisible();
  await form.getByLabel(/^Nome/).fill(nome);
  await form.getByRole("button", { name: "Crea l'organo" }).click();
  await expect(form.getByRole("alert").filter({ hasText: "Scegli il presidente" })).toBeVisible();
  // L'errore sta sotto il campo, vicino al pulsante, non in un fumetto lontano.
  const err = await form.getByRole("alert").filter({ hasText: "Scegli il presidente" }).boundingBox();
  const campo = await page.locator("#organo-presidente").boundingBox();
  expect(Math.abs(err!.y - campo!.y)).toBeLessThan(120);
  await scegli(page.locator("#organo-presidente"), { index: 1 });
  // Senza tipo il salvataggio lo chiede, sotto il campo.
  await form.getByRole("button", { name: "Crea l'organo" }).click();
  await expect(form.getByRole("alert").filter({ hasText: "Scegli il tipo" })).toBeVisible();
  await scegli(page.locator("#organo-tipo"), "Altro organo");
  await form.getByRole("button", { name: "Crea l'organo" }).click();
  const riga = page.locator("li", { hasText: nome });
  await expect(riga.getByTestId("organo-dove")).toBeVisible();
  await expect(riga.getByTestId("organo-aggiungi-cancello")).toHaveAttribute("href", "/configurazione/chi-approva");
  await page.screenshot({ path: test.info().outputPath("organo-nuovo-1440.png"), fullPage: true });
  await expectNoHorizontalScroll(page);
});

test("finestre: si cambia giorno a una serie, con le prenotazioni, e si vede cosa cambia", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const me = (await call(admin.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const nome = uniq("Board finestre");
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: nome,
    kind: "architecture_board",
    chair_id: me,
    quorum: 1,
    members: [{ member_id: me }],
    bookable: true,
    slot_minutes: 30,
    outcome_days: 10,
  });
  const tra = new Date(Date.now() + 14 * 86_400_000);
  await call(admin.req, "POST", `/api/v1/governance/bodies/${body.id}/slots`, {
    from: ymd(tra),
    weeks: 3,
    weekday: 2,
    time: "10:00",
    duration: 60,
    capacity: 2,
    location: "Sala Verdi",
  });
  await login(page, "admin");
  await page.goto("/governance");
  const sezione = page.locator("li", { hasText: nome }).getByTestId("finestre-organo");
  // Le prossime date si leggono senza aprire niente.
  await expect(sezione.getByTestId("finestre-prossime")).toBeVisible();
  await sezione.getByRole("button", { name: `Finestre di ${nome}` }).click();
  // Il luogo della serie precedente è già proposto.
  await expect(sezione.getByTestId("pubblica-finestre").getByLabel("Luogo o collegamento")).toHaveValue("Sala Verdi");
  await sezione.getByTestId("cambia-serie").click();
  const sposta = sezione.getByTestId("sposta-serie");
  await scegli(sposta.getByLabel("Nuovo giorno della settimana"), /giovedì/i);
  await expect(sposta.getByTestId("sposta-anteprima")).toContainText("Si spostano 3 finestre");
  await page.screenshot({ path: test.info().outputPath("sposta-serie-1440.png"), fullPage: true });
  await sposta.getByTestId("sposta-conferma").click();
  await expect(sezione.getByTestId("serie-spostata")).toContainText("spostate 3 finestre");
  const lista = await call<{ items: { scheduled_at: string }[] }>(
    admin.req,
    "GET",
    `/api/v1/governance/slots?body=${body.id}`,
  );
  expect(lista.items).toHaveLength(3);
  for (const s of lista.items) expect(new Date(s.scheduled_at).getDay()).toBe(4);
  await expectNoHorizontalScroll(page);
});

test("due organi dello stesso tipo: «Riunisci questi organi» mostra cosa si sposta e li riunisce", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const me = (await call(admin.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const tipo = "doppio_" + Math.random().toString(36).slice(2, 8);
  const a = uniq("Organo uno");
  const b = uniq("Organo due");
  for (const name of [a, b]) {
    await call(admin.req, "POST", "/api/v1/governance/bodies", {
      name,
      kind: tipo,
      chair_id: me,
      members: [{ member_id: me }],
    });
  }
  await login(page, "admin");
  await page.goto("/governance");
  // Il tipo non è una chiave grezza.
  await expect(page.getByText(tipo, { exact: true })).toHaveCount(0);
  // Altri test lasciano organi doppi di altri tipi: si guarda il gruppo di questo tipo.
  const doppi = page.getByTestId("organi-doppi").locator(":scope > div").filter({ hasText: a });
  await expect(doppi).toContainText(b);
  await doppi.getByTestId("organi-riunisci").click();
  await expect(doppi.getByTestId("riunisci-anteprima")).toBeVisible();
  await doppi.getByTestId("riunisci-conferma").click();
  await expect(page.getByTestId("organi-riuniti")).toBeVisible();
  // Ne resta uno solo dei due: l'altro è archiviato.
  await expect
    .poll(
      async () =>
        (await page.locator("li", { hasText: a }).count()) + (await page.locator("li", { hasText: b }).count()),
    )
    .toBe(1);
});
