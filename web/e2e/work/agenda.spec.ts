// Agenda prenotabile degli organi: l'organo pubblica le finestre, chi porta un progetto ne
// prenota una con nota e allegato, a seduta svolta si promette la data dell'esito e poi lo si consegna.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq, scegli } from "../fixtures";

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

  // Finché l'organo non ha finestre libere c'è solo la frase che dice chi le apre: niente modulo.
  await login(page, "admin");
  await page.goto(`/e/${prj.key}`);
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByTestId("porta-comitato-apri").click();
  const vuoto = page.getByTestId("porta-comitato");
  await expect(vuoto).toBeVisible();
  const scelta = vuoto.getByRole("combobox", { name: "Organo" });
  if (await scelta.count()) await scegli(scelta, nome);
  await expect(vuoto.getByTestId("nessuna-finestra")).toContainText(nome);
  await expect(vuoto.getByTestId("prenota-pannello")).toHaveCount(0);

  // L'organo apre una seduta prenotabile dal calendario.
  await page.goto("/governance");
  const calendario = page.getByTestId("calendario-organi");
  await scegli(calendario.getByLabel("Quali organi"), nome);
  await calendario.getByRole("button", { name: "Nuova seduta", exact: true }).click();
  const tra7 = new Date(Date.now() + 7 * 86_400_000);
  const form = page.getByTestId("nuova-seduta");
  await form.getByLabel("Giorno").fill(`${tra7.getFullYear()}-${pad(tra7.getMonth() + 1)}-${pad(tra7.getDate())}`);
  await expect(form.getByLabel("Si può prenotare")).toBeChecked();
  await form.getByLabel("Iniziative al massimo").fill("2");
  await form.getByRole("button", { name: "Crea la seduta" }).click();
  await expect(calendario.getByTestId("calendario-esito")).toContainText("Seduta creata");
  await expect(calendario.getByTestId("calendario-seduta")).toHaveCount(1);
  await expectNoHorizontalScroll(page);

  // Chi porta il progetto prenota la finestra, con una nota e un allegato.
  // Fuori dal processo: «Altro» → «Porta a un comitato…»; la scheda «Agenda degli organi» non c'è più.
  await page.goto(`/e/${prj.key}`);
  await expect(page.getByRole("tab", { name: "Agenda degli organi" })).toHaveCount(0);
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByTestId("porta-comitato-apri").click();
  const porta = page.getByTestId("porta-comitato");
  await expect(porta).toBeVisible();
  // Un altro organo prenotabile, lasciato da un'altra prova, fa comparire la scelta.
  const organo = porta.getByRole("combobox", { name: "Organo" });
  if (await organo.count()) await scegli(organo, nome);
  const panel = porta.getByTestId("prenota-pannello");
  await panel.getByLabel("Nota per l'organo").fill("Chiediamo il parere sull'architettura a eventi");
  await panel
    .getByTestId("prenota-carica")
    .setInputFiles({ name: "architettura.txt", mimeType: "text/plain", buffer: Buffer.from("schema dei componenti") });
  await expect(panel.getByText("architettura.txt")).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("prenota-1440.png"), fullPage: true });
  await panel.getByRole("button", { name: "Prenota la finestra" }).click();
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
  await page.goto(`/governance/meetings/${meeting}`);
  const sessionBooking = page.getByTestId("prenotazione-seduta");
  await expect(sessionBooking).toContainText(prj.key);
  await expect(sessionBooking).toContainText("Chiediamo il parere sull'architettura a eventi");
  await expect(sessionBooking.getByRole("link", { name: "architettura.txt" })).toBeVisible();

  // Chi presiede promette la data dell'esito (Regia ne propone una) e la scadenza compare sull'elemento.
  const promise = sessionBooking.getByTestId("promessa-esito");
  await expect(promise.getByTestId("promessa-data")).not.toHaveValue("");
  await promise.getByRole("button", { name: "Prometti la data" }).click();
  await expect(page.getByTestId("esito-atteso-seduta")).toContainText(/attese entro (il |l')/);
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("seduta-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1440, height: 900 });

  await page.goto(`/e/${prj.key}?tab=agenda`);
  await expect(page.getByTestId("esito-atteso")).toContainText(/attese entro (il |l')/);

  // La consegna dell'esito chiude la scadenza.
  await page.goto(`/governance/meetings/${meeting}`);
  await page.getByTestId("apri-consegna").click();
  await page
    .getByTestId("consegna-esito")
    .getByLabel("Esito o linee guida")
    .fill("Via libera, con il vincolo dei contratti degli eventi");
  await page.getByTestId("consegna-esito").getByRole("button", { name: "Consegna l'esito" }).click();
  await expect(page.getByTestId("esito-atteso-seduta")).toContainText("Esito consegnato");
  await page.screenshot({ path: test.info().outputPath("seduta-1440.png"), fullPage: true });

  await page.setViewportSize({ width: 375, height: 900 });
  await page.goto(`/e/${prj.key}?tab=agenda`);
  await expect(page.getByTestId("prenotazione")).toContainText("Esito consegnato");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("elemento-375.png"), fullPage: true });
  await admin.req.dispose();
});
