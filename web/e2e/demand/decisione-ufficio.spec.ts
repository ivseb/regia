// Decisione d'ufficio e approvazioni ferme: chi amministra l'organizzazione trova in «Approvazioni
// ferme» le richieste aperte, apre la scheda e decide un passo che non è suo. Serve la motivazione,
// e il passo resta segnato con il suo nome.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

test("l'amministratore trova la richiesta tra le approvazioni ferme e la approva d'ufficio, con motivazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(req, uniq("Urgenza senza sponsor"));
  await req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key);
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();
  const motivo = uniq("Sponsor irraggiungibile, scadenza del bando");

  // Chi non amministra non ha la voce di menu né i pulsanti.
  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=approvazioni`);
  await expect(page.getByTestId("passo-d-ufficio")).toHaveCount(0);

  await login(page, "admin");
  await page.goto("/approvazioni/ferme");
  await expect(page.getByRole("heading", { name: "Approvazioni ferme" })).toBeVisible();
  const row = page.getByRole("row").filter({ hasText: key });
  await expect(row).toContainText("Sponsor · Marta Ferri");
  await expect(row).toContainText("In attesa");
  await row.getByRole("link").click();

  await expect(page.getByTestId("passo-d-ufficio")).toContainText("lo decidi d'ufficio, da amministratore");
  await page.getByRole("button", { name: "Approva d'ufficio", exact: true }).click();
  // «Approva» non decide subito: chiede la motivazione.
  const reason = page.getByLabel("Perché decidi d'ufficio (lo legge chi avrebbe deciso)");
  await expect(reason).toBeVisible();
  await reason.fill(motivo);
  await page.getByRole("button", { name: /^Conferma/ }).click();
  await expect(page.getByTestId("passo-d-ufficio")).toHaveCount(0);
  await expect(page.getByText(motivo)).toBeVisible();

  // Lo sponsor, che avrebbe deciso, riceve l'avviso con la motivazione.
  const spo = await apiAs(playwright, baseURL!, "sponsor");
  const notes = await call<{ items: { text?: string; payload?: { event?: string; reason?: string } }[] }>(
    spo.req,
    "GET",
    "/api/v1/notifications",
  );
  expect(JSON.stringify(notes)).toContain(motivo);
  await spo.req.dispose();

  await page.goto("/approvazioni/ferme");
  await expect(page.getByRole("row").filter({ hasText: key })).toHaveCount(0);
});

test("passaggio riservato a un ruolo: l'amministratore lo vede, lo forza con la motivazione e resta scritto", async ({
  page,
  playwright,
  baseURL,
}) => {
  // L'incidente lo apre il gestore degli incidenti: l'amministratore non ha un ruolo su di esso.
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  const inc = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Responsabile irraggiungibile"),
    description: "Creato dai test end-to-end.",
    detected_at: new Date(Date.now() - 3_600_000).toISOString(),
  });
  await req.dispose();
  const motivo = uniq("Il responsabile non risponde");

  await login(page, "admin");
  await page.goto(`/e/${inc.key}`);
  const forzato = page.getByTestId("passaggio-forzato").first();
  await expect(forzato).toContainText("Lo forzi da amministratore: spetta a");
  await page.getByRole("button", { name: "Classifica", exact: true }).click();
  // Non parte subito: chiede perché.
  const reason = page.getByLabel("Perché forzi «Classifica» (resta nella storia)");
  await expect(reason).toBeVisible();
  await expect(page.getByRole("button", { name: "Conferma", exact: true })).toBeDisabled();
  await reason.fill(motivo);
  await page.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(page.getByRole("button", { name: "Prendi in carico", exact: true })).toBeVisible();

  const admin = await apiAs(playwright, baseURL!, "admin");
  const el = await call<{ element: { state: string }; reserved_transitions: { label: string; override?: boolean }[] }>(
    admin.req,
    "GET",
    `/api/v1/elements/${inc.key}`,
  );
  expect(el.element.state).toBe("Classificato");
  expect(el.reserved_transitions.find((t) => t.label === "Prendi in carico")?.override).toBe(true);
  await admin.req.dispose();
});
