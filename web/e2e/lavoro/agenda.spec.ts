// Agenda prenotabile degli organi (ondata 5, C10): l'organo pubblica le finestre, chi porta un progetto ne
// prenota una con nota e allegato, a seduta svolta si promette la data dell'esito e poi lo si consegna.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const pad = (n: number) => String(n).padStart(2, "0");

test("agenda prenotabile: pubblica, prenota con allegato, promette la data e consegna l'esito", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const me = (await call(admin.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const nome = uniq("Comitato architettura");
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: nome,
    kind: "committee",
    chair_id: me,
    quorum: 1,
    auto_agenda: false,
    sample_size: 0,
    members: [{ member_id: me }],
    bookable: true,
    slot_minutes: 30,
    outcome_days: 10,
  });
  const prj = await call<{ key: string; title: string }>(admin.req, "POST", "/api/v1/projects", {
    title: uniq("Piattaforma ordini"),
    template: "agile",
    no_phases: true,
  });

  // L'organo pubblica una finestra, dal modulo nell'elenco degli organi.
  await login(page, "admin");
  await page.goto("/governance");
  const sezione = page.locator("li", { hasText: nome }).getByTestId("finestre-organo");
  await sezione.getByRole("button", { name: `Finestre di ${nome}` }).click();
  const tra7 = new Date(Date.now() + 7 * 86_400_000);
  const form = sezione.getByTestId("pubblica-finestre");
  await form
    .getByLabel("A partire dal")
    .fill(`${tra7.getFullYear()}-${pad(tra7.getMonth() + 1)}-${pad(tra7.getDate())}`);
  await form.getByLabel("Per quante settimane").fill("1");
  await form.getByLabel("Durata della finestra (minuti)").fill("60");
  await form.getByLabel("Iniziative per finestra").fill("2");
  await form.getByRole("button", { name: "Pubblica le finestre" }).click();
  await expect(sezione.getByTestId("finestre-pubblicate")).toBeVisible();
  await expect(sezione.getByTestId("finestra")).toHaveCount(1);
  await expectNoHorizontalScroll(page);

  // Chi porta il progetto prenota la finestra, con una nota e un allegato.
  // Fuori dal processo (P14): «Altro» → «Porta a un comitato…»; la scheda «Agenda degli organi» non c'è più.
  await page.goto(`/e/${prj.key}`);
  await expect(page.getByRole("tab", { name: "Agenda degli organi" })).toHaveCount(0);
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByTestId("porta-comitato-apri").click();
  const porta = page.getByTestId("porta-comitato");
  if (await porta.getByLabel("Organo", { exact: true }).count())
    await porta.getByLabel("Organo", { exact: true }).selectOption({ label: nome });
  const pannello = porta.getByTestId("prenota-pannello");
  await pannello.getByLabel("Nota per l'organo").fill("Chiediamo il parere sull'architettura a eventi");
  await pannello
    .getByTestId("prenota-carica")
    .setInputFiles({ name: "architettura.txt", mimeType: "text/plain", buffer: Buffer.from("schema dei componenti") });
  await expect(pannello.getByText("architettura.txt")).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("prenota-1440.png"), fullPage: true });
  await pannello.getByRole("button", { name: "Prenota la finestra" }).click();
  // Dice dove vederla: Avanzamento, dove sta il passo.
  await porta.getByRole("button", { name: "Vedi la prenotazione" }).click();
  const voce = page.getByTestId("prenotazione");
  await expect(voce).toContainText(nome);
  await expect(voce).toContainText("Prenotata");
  await expect(voce).toContainText("architettura.txt");

  // La seduta si tiene; la pagina della seduta mostra chi ha prenotato, la nota e l'allegato.
  const lista = await call<{ items: { meeting_id: string; body_id: string }[] }>(
    admin.req,
    "GET",
    `/api/v1/governance/slots?body=${body.id}`,
  );
  const meeting = lista.items[0].meeting_id;
  await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting}/status`, { status: "held" });
  await page.goto(`/governance/sedute/${meeting}`);
  const prenSeduta = page.getByTestId("prenotazione-seduta");
  await expect(prenSeduta).toContainText(prj.key);
  await expect(prenSeduta).toContainText("Chiediamo il parere sull'architettura a eventi");
  await expect(prenSeduta.getByRole("link", { name: "architettura.txt" })).toBeVisible();

  // Chi presiede promette la data dell'esito (Regia ne propone una) e la scadenza compare sull'elemento.
  const promessa = prenSeduta.getByTestId("promessa-esito");
  await expect(promessa.getByTestId("promessa-data")).not.toHaveValue("");
  await promessa.getByRole("button", { name: "Prometti la data" }).click();
  await expect(page.getByTestId("esito-atteso-seduta")).toContainText(/attese entro (il |l')/);
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("seduta-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1440, height: 900 });

  await page.goto(`/e/${prj.key}?scheda=agenda`);
  await expect(page.getByTestId("esito-atteso")).toContainText(/attese entro (il |l')/);

  // La consegna dell'esito chiude la scadenza.
  await page.goto(`/governance/sedute/${meeting}`);
  await page.getByTestId("apri-consegna").click();
  await page
    .getByTestId("consegna-esito")
    .getByLabel("Esito o linee guida")
    .fill("Via libera, con il vincolo dei contratti degli eventi");
  await page.getByTestId("consegna-esito").getByRole("button", { name: "Consegna l'esito" }).click();
  await expect(page.getByTestId("esito-atteso-seduta")).toContainText("Esito consegnato");
  await page.screenshot({ path: test.info().outputPath("seduta-1440.png"), fullPage: true });

  await page.setViewportSize({ width: 375, height: 900 });
  await page.goto(`/e/${prj.key}?scheda=agenda`);
  await expect(page.getByTestId("prenotazione")).toContainText("Esito consegnato");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("elemento-375.png"), fullPage: true });
  await admin.req.dispose();
});
