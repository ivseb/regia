// Progetti e fornitori: chi decide sui SAL, annullare
// un'accettazione, invitare il contatto del fornitore, scadenza del progetto, cose che
// non tornano e «Collega una richiesta». Dati via API come amministratore; date lontane.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, openSection, call, login, uniq, wholeCompany } from "../fixtures";

type Item = { id: string; key: string; title: string };

async function supplierWP(req: APIRequestContext) {
  const p = await call<{ id: string; key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Commessa rettifiche"),
    template: "contract",
    no_phases: true,
  });
  const wp = await call<Item>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Sviluppo esterno",
    delivery_mode: "supplier",
    estimate_effort_days: 10,
    start: "2032-03-01",
    end: "2032-03-26",
  });
  await call(req, "PUT", `/api/v1/plan-items/${wp.id}/supplier`, {
    contract_ref: "Ordine 32/1",
    contract_amount_cents: 1000000,
  });
  return { p, wp };
}

test("SAL accettato per errore: si annulla con il motivo, torna respinto e non conta più", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { wp } = await supplierWP(req);
  await call(req, "POST", `/api/v1/plan-items/${wp.id}/claims`, { percent: 40, accept: true });

  await login(page, "admin");
  await page.goto(`/e/${wp.key}?tab=details`);
  const sal = page.getByTestId("sal-1");
  await expect(sal).toHaveAttribute("data-status", "accepted");
  await sal.getByRole("button", { name: "Annulla l'accettazione" }).click();
  const form = sal.getByTestId("annulla-accettazione");
  await expect(form).toContainText("non conta più");
  await expect(form.getByRole("button", { name: "Conferma l'annullamento" })).toBeDisabled();
  await form.getByLabel("Perché va annullata").fill("Percentuale sbagliata");
  await form.getByRole("button", { name: "Conferma l'annullamento" }).click();
  await expect(sal).toHaveAttribute("data-status", "rejected");
  await expect(sal.getByTestId("accettazione-annullata")).toContainText("Percentuale sbagliata");
  const sv = await call<{ progress: number }>(req, "GET", `/api/v1/plan-items/${wp.id}/supplier`);
  expect(sv.progress).toBe(0);
  // Il form del SAL torna: se ne dichiara uno nuovo.
  await expect(page.getByTestId("sal-form")).toBeVisible();
  await req.dispose();
});

test("il PM invita il contatto del fornitore dal pannello: entra con il solo ruolo sul work package", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { wp } = await supplierWP(req);
  await login(page, "admin");
  await page.goto(`/e/${wp.key}?tab=details`);
  const box = page.getByTestId("fornitore-contatto");
  await box.getByRole("button", { name: "Invita il contatto del fornitore" }).click();
  const form = box.getByTestId("invita-contatto");
  await expect(form).toContainText("solo ruolo di contatto");
  const email = `${uniq("fornitore").replace(/\s+/g, "-")}@esterno.test`;
  await form.getByLabel("Nome e cognome").fill("Giada Esterna");
  await form.getByLabel("Email").fill(email);
  await form.getByRole("button", { name: "Invita", exact: true }).click();
  await expect(box.getByTestId("invito-esito")).toBeVisible();
  await expect(box.getByTestId("contatto-invitato")).toContainText("Giada Esterna");
  const sv = await call<{ contacts: { name: string; invited: boolean }[] }>(
    req,
    "GET",
    `/api/v1/plan-items/${wp.id}/supplier`,
  );
  expect(sv.contacts).toEqual([expect.objectContaining({ name: "Giada Esterna", invited: true })]);
  await req.dispose();
});

test("chi pianifica ma non è PM né PMO non decide sui SAL e il pannello dice chi decide", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const arch = await apiAs(playwright, baseURL!, "arch");
  const { p, wp } = await supplierWP(req);
  // L'architetto (element.write) è sponsor del progetto: pianifica, ma i SAL li decide il PM.
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: arch.me.active_tenant!.member_id,
  });
  await call(req, "POST", `/api/v1/plan-items/${wp.id}/claims`, { percent: 20 });
  await login(page, "arch");
  await page.goto(`/e/${wp.key}?tab=details`);
  const sal = page.getByTestId("sal-1");
  await expect(sal).toHaveAttribute("data-status", "submitted");
  await expect(sal).toContainText("Accetta o respinge il PM o il PMO del progetto.");
  await expect(sal.getByRole("button", { name: "Accetta", exact: true })).toHaveCount(0);
  await expect(page.getByText("Accetta subito")).toHaveCount(0);
  await arch.req.dispose();
  await req.dispose();
});

test("un progetto nato da zero chiede la scadenza; la Panoramica la mostra, la cambia e dice cosa non torna", async ({
  page,
  playwright,
  baseURL,
}) => {
  await login(page, "admin");
  await page.goto("/projects/new");
  const title = uniq("Adeguamento normativo");
  await page.getByLabel("Titolo").fill(title);
  await expect(page.getByText("Entro quando deve essere finito")).toBeVisible();
  await page.getByLabel("Scadenza del progetto").fill("2032-03-31");
  await wholeCompany(page);
  await page.getByRole("button", { name: "Crea il progetto" }).click();
  await expect(page).toHaveURL(/\/e\/PRJ-\d+/);
  const key = /\/e\/(PRJ-\d+)/.exec(page.url())![1];

  // Un work package in corso con il progetto in pianificazione, oltre la scadenza.
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const wp = await call<Item>(req, "POST", `/api/v1/projects/${key}/items`, {
    kind: "work_package",
    title: "Analisi",
    delivery_mode: "waterfall",
    start: "2032-03-01",
    end: "2032-04-30",
  });
  await call(req, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "In corso" });
  await page.goto(`/e/${key}?tab=overview`);
  await openSection(page, "Altri dettagli");
  const box = page.getByTestId("panoramica-scadenza");
  await expect(box).toContainText(/31\/0?3\/2032/);
  await expect(box).toContainText("del progetto");
  await expect(page.getByTestId("semaforo")).toContainText("La previsione supera la scadenza");
  const coh = page.getByTestId("panoramica-coerenza");
  await expect(coh).toContainText("ancora in pianificazione");
  await expect(coh.getByRole("link", { name: new RegExp(wp.key) })).toBeVisible();

  // La scadenza si sposta dalla Panoramica e il margine torna positivo.
  await box.getByLabel("Scadenza del progetto").fill("2032-06-30");
  await box.getByRole("button", { name: "Salva la scadenza" }).click();
  await expect(box).toContainText(/30\/0?6\/2032/);
  await expect(page.getByTestId("semaforo")).not.toContainText("La previsione supera la scadenza");

  // Il progetto è nato da zero: il riquadro delle richieste c'è solo se chi pianifica ne ha una da collegare. Le altre
  // prove creano richieste intanto: si riprova finché elenco e pagina dicono la stessa cosa.
  await expect(async () => {
    const { items } = await call<{ items: unknown[] }>(req, "GET", `/api/v1/projects/${key}/request-candidates`);
    await page.goto(`/e/${key}?tab=overview`);
    await openSection(page, "Altri dettagli");
    await expect(page.getByTestId("panoramica-scadenza")).toBeVisible();
    const reqs = page.getByTestId("panoramica-richieste");
    if (items.length === 0) await expect(reqs).toHaveCount(0, { timeout: 3000 });
    else await expect(reqs.getByRole("combobox", { name: "Collega una richiesta" })).toBeVisible({ timeout: 3000 });
  }).toPass({ timeout: 30_000 });
  await req.dispose();
});
