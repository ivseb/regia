// Fasi del piano e cancelli di approvazione (verifica di usabilità B3 e F3): «+ Fase», menu «Gestisci» di
// ogni fase (rinomina, sposta, cancello, elimina), «Chiedi l'approvazione del cancello» con chi decide,
// e il cancello spento che annulla l'approvazione aperta. Nel Piano e nella Panoramica.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

type Phase = {
  id: string;
  name: string;
  ordinal: number;
  gate_enabled: boolean;
  gate_status: string;
  gate_request_id: string | null;
};
const fasi = async (req: APIRequestContext, key: string) =>
  (await call<{ phases: Phase[] }>(req, "GET", `/api/v1/projects/${key}/plan`)).phases.sort(
    (a, b) => a.ordinal - b.ordinal,
  );

test("Piano: aggiungi, rinomina, sposta ed elimina una fase", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Fasi a mano"),
    template: "mixed",
  });
  const prima = (await fasi(req, p.key)).map((f) => f.name);
  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=piano`);

  const panel = page.getByRole("region", { name: "Fasi e cancelli" });
  await expect(panel).toBeVisible();
  const nome = uniq("Pilota");
  await panel.getByRole("button", { name: "+ Fase" }).click();
  const add = panel.getByRole("group", { name: "Nuova fase" });
  await add.getByRole("textbox", { name: "Nome della fase" }).fill(nome);
  await add.getByRole("checkbox", { name: "Serve un'approvazione per passare alla fase successiva" }).check();
  await add.getByRole("button", { name: "Aggiungi la fase" }).click();
  await expect.poll(async () => (await fasi(req, p.key)).map((f) => f.name)).toEqual([...prima, nome]);
  const riga = panel.getByRole("listitem", { name: nome });
  await expect(riga).toContainText("serve un'approvazione, non ancora chiesta");
  // Il progetto da zero non ha sponsor: la riga lo dice invece di lasciare un pulsante che fallisce in silenzio.
  await expect(riga).toContainText("sponsor del progetto, che non è ancora indicato");

  // Rinomina e sposta in testa dal menu «Gestisci».
  await riga.getByRole("button", { name: `Modifica la fase ${nome}` }).click();
  const menu = page.getByRole("dialog", { name: `Fase «${nome}»` });
  const nuovo = `${nome} bis`;
  await menu.getByRole("textbox", { name: "Nome della fase" }).fill(nuovo);
  await menu.getByRole("button", { name: "Salva il nome" }).click();
  await expect.poll(async () => (await fasi(req, p.key)).at(-1)!.name).toBe(nuovo);
  const menu2 = page.getByRole("dialog", { name: `Fase «${nuovo}»` });
  for (let i = 0; i < prima.length; i++) {
    await menu2.getByRole("button", { name: /Sposta prima/ }).click();
    await expect
      .poll(async () => (await fasi(req, p.key)).findIndex((f) => f.name === nuovo))
      .toBe(prima.length - 1 - i);
  }
  await expect(menu2.getByRole("button", { name: /Sposta prima/ })).toBeDisabled();
  // Il Gantt segue: la prima fase è quella spostata.
  await expect(page.getByRole("button", { name: /^Modifica la fase / }).first()).toHaveAccessibleName(
    `Modifica la fase ${nuovo}`,
  );

  // Elimina: chiede conferma e dice che le voci restano nel piano.
  await expect(menu2).toContainText("Le voci della fase restano nel piano, senza fase.");
  await menu2.getByRole("button", { name: "Elimina la fase" }).click();
  await menu2.getByRole("button", { name: "Sì, elimina" }).click();
  await expect.poll(async () => (await fasi(req, p.key)).map((f) => f.name)).toEqual(prima);
  await req.dispose();
});

test("Cancello: si chiede, dice chi decide e spegnendolo l'approvazione si annulla", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Un progetto nato da una richiesta approvata: lo sponsor (Marta Ferri) viene dalla richiesta.
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Cancelli di fase");
  const { id, key } = await newRequest(ric.req, title);
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" },
  });
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 1_000_000,
    estimate_high_cents: 2_000_000,
  });
  await budgetApprovato(playwright, baseURL!, key); // la richiesta si approva dopo il budget (N2)
  await advance(dm.req, id, "Prioritizzazione", "Approvazione");
  await dm.req.dispose();
  const sp = await apiAs(playwright, baseURL!, "sponsor");
  const inbox = async () =>
    (await call<{ items: { step_id: string; element_key: string }[] }>(sp.req, "GET", "/api/v1/approvals/inbox")).items;
  const step = (await inbox()).find((i) => i.element_key === key)!;
  await call(sp.req, "POST", `/api/v1/approvals/steps/${step.step_id}/decision`, { decision: "approved" });
  const { req } = await apiAs(playwright, baseURL!, "admin");
  let pk = (await call<{ project: { key: string } | null }>(req, "GET", `/api/v1/demand/requests/${key}/project`))
    .project?.key;
  if (!pk) pk = (await call<{ key: string }>(req, "POST", `/api/v1/demand/requests/${key}/project`)).key;
  let fs = await fasi(req, pk);
  if (fs.length === 0) {
    await call(req, "POST", `/api/v1/projects/${pk}/phases`, { name: "Analisi" });
    fs = await fasi(req, pk);
  }
  const fase = fs[0];

  await login(page, "admin");
  await page.goto(`/e/${pk}?scheda=piano`);
  const panel = page.getByRole("region", { name: "Fasi e cancelli" });
  const riga = panel.getByRole("listitem", { name: fase.name });
  await expect(riga).toContainText("Si passa alla fase successiva senza approvazione.");
  await riga.getByRole("button", { name: `Modifica la fase ${fase.name}` }).click();
  const menu = page.getByRole("dialog", { name: `Fase «${fase.name}»` });
  await menu.getByRole("checkbox", { name: "Serve un'approvazione per passare alla fase successiva" }).check();
  await expect(riga).toContainText("Di norma decide lo sponsor del progetto: Marta Ferri.");
  await menu.getByRole("button", { name: "Chiudi" }).click();

  await riga.getByRole("button", { name: "Chiedi l'approvazione del cancello" }).click();
  await expect(riga).toContainText("In approvazione: decide Marta Ferri.");
  await expect.poll(async () => (await inbox()).some((i) => i.element_key === pk)).toBe(true);

  // La Panoramica mostra il cancello in attesa nel semaforo; le fasi con i cancelli e chi decide stanno nel Piano.
  await page.goto(`/e/${pk}?scheda=panoramica`);
  await expect(page.getByTestId("semaforo-cancelli")).toContainText(
    `Cancello «${fase.name}» in attesa di approvazione`,
  );
  await expect(page.getByTestId("semaforo-cancelli")).toContainText("decide Marta Ferri");
  await page.goto(`/e/${pk}?scheda=piano`);
  const blocco = page.getByRole("region", { name: "Fasi e cancelli" });
  await expect(blocco.getByRole("listitem", { name: fase.name })).toContainText("In approvazione: decide Marta Ferri.");
  await expect(blocco.getByRole("button", { name: "+ Fase" })).toBeVisible();

  // Spegnere il cancello chiede conferma e annulla l'approvazione: lo sponsor non la trova più.
  await blocco.getByRole("button", { name: `Modifica la fase ${fase.name}` }).click();
  const m2 = page.getByRole("dialog", { name: `Fase «${fase.name}»` });
  page.once("dialog", (d) => d.accept());
  await m2.getByRole("checkbox", { name: "Serve un'approvazione per passare alla fase successiva" }).uncheck();
  await expect(blocco.getByRole("listitem", { name: fase.name })).toContainText(
    "Si passa alla fase successiva senza approvazione.",
  );
  await expect.poll(async () => (await inbox()).some((i) => i.element_key === pk)).toBe(false);
  await sp.req.dispose();
  await req.dispose();
});

test("Esc chiude la fase dal Gantt e dal pannello, ripristina il focus e scarta la bozza", async ({ page }) => {
  await login(page, "admin");
  const p = await call<{ key: string }>(page.request, "POST", "/api/v1/projects", {
    title: uniq("Tastiera"),
    template: "mixed",
  });
  await page.goto(`/progetti/${p.key}/piano`);
  const panel = page.getByRole("region", { name: "Fasi e cancelli" });
  const first = panel.getByRole("button", { name: /^Modifica la fase / }).first();
  await expect(first).toBeVisible();
  const gantt = page
    .getByRole("button", { name: /^Modifica la fase / })
    .filter({ hasText: "⋯" })
    .first();
  for (const trigger of [gantt, first]) {
    const dialog = page.getByRole("dialog", { name: /^Fase «/ });
    await trigger.click();
    await expect(dialog).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(trigger).toBeFocused();
    await page.keyboard.press("Enter");
    const field = dialog.getByRole("textbox", { name: "Nome della fase" });
    const initial = await field.inputValue();
    await field.fill(uniq("Bozza da scartare"));
    await field.press("Escape");
    await expect(trigger).toBeFocused();
    await trigger.click();
    await expect(field).toHaveValue(initial);
    await dialog.getByRole("button", { name: "Chiudi", exact: true }).click();
    await expect(trigger).toBeFocused();
  }
});
