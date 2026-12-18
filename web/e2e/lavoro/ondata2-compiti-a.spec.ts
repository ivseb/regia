// Verifica per compiti, seconda ondata (gruppo A): chi parte dalla schermata dove arriva trova il passo
// successivo. Il risk owner va dal pannello «Campi» e dal passaggio bloccato al modulo «Valuta e tratta»;
// chi segnala un rischio sa chi lo prende in carico; il segretario legge prima del clic che la decisione
// non sposta la richiesta, trova il suo organo in «Nuova seduta» e inizia fuori data solo sapendolo; il DPO
// vede la notifica al Garante anche nella vista di crisi, segnala una violazione o sa a chi chiederla e non
// legge note interne; la compliance collega un controllo dal requisito; l'auditor ha una briciola leggibile.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, newRequest, scegli, uniq, valoreScelto } from "../fixtures";

const daysAgo = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString();

test("risk owner: dal pannello Campi e dal passaggio bloccato al modulo «Valuta e tratta»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rischi = await apiAs(playwright, baseURL!, "rischi");
  const titolo = uniq("Furto di portatili in trasferta");
  const r = await call<{ key: string }>(rischi.req, "POST", "/api/v1/risks", {
    title: titolo,
    owner_id: rischi.me.active_tenant!.member_id,
  });
  await rischi.req.dispose();
  await login(page, "rischi");
  await page.goto(`/e/${r.key}`);
  // Il pannello Campi non dice «Nessun campo»: dice dove sono i dati del rischio e ci porta.
  const altrove = page.getByTestId("campi-altrove");
  await expect(altrove).toContainText("Valuta e tratta");
  await expect(page.getByText("Nessun campo per questo tipo.")).toHaveCount(0);
  // «Valuta» senza probabilità e impatto è bloccato; il rimedio apre il modulo, non «Compila il campo».
  await expect(page.getByRole("button", { name: "Valuta", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Compila il campo" })).toHaveCount(0);
  await page.getByRole("button", { name: "Apri «Valuta e tratta»" }).first().click();
  await expect(page).toHaveURL(/scheda=dettagli/);
  const prob = page.getByRole("combobox", { name: "Probabilità inerente" });
  await expect(prob).toBeVisible();
  await scegli(prob, /^3 · /);
  await scegli(page.getByRole("combobox", { name: "Impatto inerente" }), /^4 · /);
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(prob).toHaveCount(0);
  // Il passo successivo è scritto: scegliere il trattamento, con il pulsante che apre il modulo.
  const prossimo = page.getByTestId("rischio-prossimo-passo");
  await expect(prossimo).toContainText("Scegli il trattamento");
  await page.getByRole("button", { name: "Valuta", exact: true }).click();
  // «Valutato» chiede conferma (con nota facoltativa) prima di passare.
  await page.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(page.getByRole("button", { name: "Avvia il trattamento" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Compila il campo" })).toHaveCount(0);
  await prossimo.getByRole("button", { name: "Valuta e tratta" }).click();
  await expect(page.getByRole("combobox", { name: "Probabilità inerente" })).toBeVisible();
});

test("chi segnala un rischio sa chi lo prende in carico", async ({ page }) => {
  await login(page, "dev");
  await page.goto("/rischi?tab=rischi&segnala=true");
  const titolo = uniq("Chiavette USB non cifrate");
  await page.getByRole("textbox", { name: "Rischio", exact: true }).fill(titolo);
  await page.getByRole("button", { name: "Segnala il rischio" }).click();
  const fatto = page.getByTestId("rischio-segnalato");
  await expect(fatto).toContainText(/Hai segnalato il rischio RIS-\d+/);
  await expect(fatto).toContainText("Risk management");
  await fatto.getByRole("link", { name: /^Apri RIS-\d+$/ }).click();
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
});

test("segretario: il suo organo in «Nuova seduta», l'inizio fuori data chiesto, la decisione che non sposta la richiesta", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const pmo = await apiAs(playwright, baseURL!, "pmo");
  const pmoId = pmo.me.active_tenant!.member_id;
  const adminId = admin.me.active_tenant!.member_id;
  type Body = { id: string; secretary_id: string | null; chair_id: string | null };
  // Un organo di prova con il PMO segretario e membro, e una richiesta senza approvazioni aperte.
  const body = await call<{ id: string; name: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: uniq("Tavolo di prova"),
    kind: "steering",
    chair_id: adminId,
    secretary_id: pmoId,
    members: [{ member_id: pmoId }],
  });
  const req = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(req.req, uniq("Richiesta per la seduta"));
  await req.req.dispose();
  const titolo = uniq("Seduta anticipata");
  const meeting = await call<{ id: string }>(pmo.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: titolo,
    scheduled_at: new Date(Date.now() + 5 * 86_400_000).toISOString(),
    propose: false,
  });
  await call(pmo.req, "POST", `/api/v1/governance/meetings/${meeting.id}/items`, { element: key });

  await login(page, "pmo");
  // «Nuova seduta» propone l'organo di cui è segretario, non il primo dell'elenco.
  await page.goto("/governance");
  await page.getByRole("button", { name: "Nuova seduta" }).click();
  const scelto = await valoreScelto(page.getByRole("combobox", { name: "Organo" }));
  const organo = (await call<{ items: Body[] }>(pmo.req, "GET", "/api/v1/governance/bodies")).items.find(
    (b) => b.id === scelto,
  );
  expect(
    organo && (organo.secretary_id === pmoId || organo.chair_id === pmoId),
    `organo proposto: ${scelto}`,
  ).toBeTruthy();

  // Iniziare la seduta cinque giorni prima lo dice e chiede «Inizia lo stesso»; il segretario risulta presente.
  await page.goto(`/governance/sedute/${meeting.id}`);
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
  await page.getByRole("button", { name: "Inizia la seduta" }).click();
  const conferma = page.getByRole("group", { name: "Inizia la seduta" });
  await expect(conferma.getByTestId("seduta-fuori-data")).toContainText("non oggi");
  await expect(conferma).toContainText("Risulterai presente");
  await conferma.getByRole("button", { name: "Inizia lo stesso" }).click();
  await expect(conferma).toHaveCount(0);
  const presenze = page.getByRole("listitem").filter({ hasText: "Davide Costa" });
  await expect(presenze.getByText("presente", { exact: true })).toBeVisible();

  // Prima del clic: la decisione resta agli atti e non sposta la richiesta, con il link alla richiesta.
  const punto = page.getByRole("listitem").filter({ has: page.getByText(key, { exact: true }) });
  const nota = punto.getByTestId("decisione-non-sposta");
  await expect(nota).toContainText("non sposta la richiesta");
  await expect(nota).toContainText("non c'è un'approvazione aperta");
  await expect(nota.getByRole("link", { name: `Apri ${key}` })).toBeVisible();
  await admin.req.dispose();
  await pmo.req.dispose();
});

test("DPO: notifica al Garante nella vista di crisi, chi apre le violazioni, nessuna nota interna", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const titolo = uniq("Email ai clienti sbagliati");
  const b = await call<{ key: string; status: string }>(admin.req, "POST", "/api/v1/privacy/breaches", {
    title: titolo,
    detected_at: daysAgo(5),
    note: "indirizzi email",
  });
  expect(b.status).toBe("overdue");
  await admin.req.dispose();

  await login(page, "dpo");
  // La vista di crisi conta anche la notifica al Garante, scaduta, e porta alla Vista DPO.
  await page.goto(`/crisi/${b.key}`);
  const gdpr = page.getByTestId("crisi-gdpr");
  await expect(gdpr).toContainText("Notifica al Garante");
  await expect(gdpr).toContainText("72 ore è passato");
  await expect(page.getByText("Nessuna notifica normativa da inviare")).toHaveCount(0);
  await gdpr.getByRole("link", { name: "Apri la Vista DPO" }).click();
  await expect(page).toHaveURL(/\/privacy\?scheda=violazioni/);
  // Il DPO non apre incidenti: la scheda dice chi li apre, per nome.
  await expect(page.getByTestId("violazione-chi-apre")).toContainText("Stefano Longo");
  await expect(page.getByRole("button", { name: "Segnala una violazione" })).toHaveCount(0);
  await expect(page.getByText(titolo)).toBeVisible();
  // Riferimenti alla norma, nessun «da verificare».
  await expect(page.getByText("Riferimento: art. 33 GDPR")).toBeVisible();
  for (const scheda of ["violazioni", "panoramica", "trattamenti", "dpia"]) {
    await page.goto(`/privacy?scheda=${scheda}`);
    await expect(page.getByRole("heading", { name: "Privacy e protezione dei dati" })).toBeVisible();
    await expect(page.getByText(/da verificare/)).toHaveCount(0);
  }
});

test("chi tiene la privacy e apre incidenti registra la violazione dalla Vista DPO", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/privacy?scheda=violazioni");
  await page.getByRole("button", { name: "Segnala una violazione" }).click();
  const form = page.getByRole("form", { name: "Segnala una violazione" });
  const titolo = uniq("Fascicoli dei dipendenti in una cartella condivisa");
  await form.getByLabel("Cosa succede").fill(titolo);
  await form.getByLabel("Dati personali coinvolti").fill("dati anagrafici e buste paga");
  await form.getByRole("button", { name: "Registra la violazione" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Violazione registrata sull'incidente" })).toBeVisible();
  await expect(page.getByRole("link", { name: titolo })).toBeVisible();
});

test("compliance: dal requisito senza controlli si collega un controllo esistente", async ({
  page,
  playwright,
  baseURL,
}) => {
  const conf = await apiAs(playwright, baseURL!, "conformita");
  // Un requisito valutabile senza controlli, come «Art. 5» di DORA (dal fondo dell'elenco, il meno usato dagli altri test).
  type Cov = { items: { id: string; ref: string; assessable: boolean; controls: number }[] };
  let fw = "";
  let req: Cov["items"][number] | undefined;
  for (const k of ["dora", "nis2", "gdpr", "iso27001"]) {
    const cov = await call<Cov>(conf.req, "GET", `/api/v1/grc/frameworks/${k}/coverage`);
    req = [...(cov.items ?? [])].reverse().find((i) => i.assessable && i.controls === 0);
    if (req) {
      fw = k;
      break;
    }
  }
  expect(req, "un requisito senza controlli").toBeTruthy();
  const titolo = uniq("Riesame degli accessi privilegiati");
  const c = await call<{ key: string }>(conf.req, "POST", "/api/v1/grc/controls", { title: titolo });
  try {
    await login(page, "conformita");
    await page.goto(`/conformita?tab=normative&normativa=${fw}&requisito=${req!.id}`);
    const box = page.getByTestId("requisito-controlli");
    await expect(box).toContainText("Nessun controllo collegato.");
    await box.getByRole("button", { name: "Collega un controllo esistente" }).click();
    const form = box.getByRole("form", { name: "Collega un controllo esistente" });
    await scegli(form.getByRole("combobox", { name: "Scegli un controllo" }), titolo, { cerca: titolo });
    await form.getByRole("button", { name: "Collega", exact: true }).click();
    await expect(page.getByRole("link", { name: c.key, exact: true })).toBeVisible();
    await expect(box).not.toContainText("Nessun controllo collegato.");
  } finally {
    await call(conf.req, "PUT", `/api/v1/grc/controls/${c.key}/requirements`, { items: [] });
    await conf.req.dispose();
  }
});

test("auditor: la briciola dello spazio dell'auditor è leggibile", async ({ page }) => {
  await login(page, "revisore");
  await page.goto("/audit-spazio");
  await expect(page.getByText("rischi e conformità / spazio dell'auditor")).toBeVisible();
  await expect(page.getByText("/audit-spazio", { exact: true })).toHaveCount(0);
});
