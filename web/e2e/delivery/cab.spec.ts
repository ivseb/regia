// Modelli di change standard e CAB (ondata 3, C7, primo tempo): la pagina Configurazione → Change → Modelli
// standard e l'ordine del giorno di una seduta raggruppato per scopo.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("modelli standard: si crea una bozza, si scrive il resto e si vede che non vale ancora", async ({
  page,
  playwright,
  baseURL,
}) => {
  await login(page, "admin");
  await page.goto("/configurazione/change/modelli");
  await expect(page.getByRole("heading", { name: "Modelli di change standard" }).first()).toBeVisible();
  const nome = uniq("Aggiornamento sicurezza");
  await page.getByTestId("nuovo-modello").click();
  const form = page.getByTestId("form-nuovo-modello");
  await form.getByLabel("Nome del modello").fill(nome);
  await form.getByRole("button", { name: "Crea il modello" }).click();
  const riga = page.getByTestId("elenco-modelli").locator("li", { hasText: nome });
  await expect(riga).toBeVisible();
  await expect(riga).toContainText("Bozza");
  await expect(riga).toContainText("non è approvato");
  // Senza condizione non si può chiedere l'approvazione.
  await expect(riga.getByTestId("chiedi-approvazione")).toBeDisabled();
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("modelli-375.png"), fullPage: true });
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const l = await call<{ items: { title: string; state: string }[] }>(req, "GET", "/api/v1/change-models");
  expect(l.items.find((m) => m.title === nome)?.state).toBe("Bozza");
  await req.dispose();
});

test("seduta del CAB: i punti stanno raggruppati per scopo, con gli esiti dello scopo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const me = (await call(admin.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: uniq("CAB prova"),
    kind: "cab",
    chair_id: me,
    quorum: 1,
    auto_agenda: true,
    sample_size: 1,
    members: [{ member_id: me }],
  });
  const m = await call<{ id: string; key: string }>(admin.req, "POST", "/api/v1/change-models", {
    title: uniq("Modello in seduta"),
    condition: "tipo_intervento: Minor",
  });
  const meeting = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: uniq("CAB del mese"),
    scheduled_at: new Date(Date.now() + 7 * 86_400_000).toISOString(),
    propose: false,
  });
  await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting.id}/items`, {
    element: m.key,
    purpose: "revisione_a_posteriori",
  });
  await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting.id}/status`, { status: "held" });
  await call(admin.req, "PUT", `/api/v1/governance/meetings/${meeting.id}/attendance`, {
    attendance: [{ member_id: me, present: true }],
  });
  await login(page, "admin");
  await page.goto(`/governance/sedute/${meeting.id}`);
  await expect(page.getByTestId("scopo-revisione_a_posteriori")).toContainText("Revisioni a posteriori");
  await expect(page.getByRole("button", { name: "Conferma l'esito" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Non confermato" })).toBeVisible();
  await page.getByRole("button", { name: "Conferma l'esito" }).click();
  await expect(page.getByText("Confermata").first()).toBeVisible();
  await expectNoHorizontalScroll(page);
  await admin.req.dispose();
});
