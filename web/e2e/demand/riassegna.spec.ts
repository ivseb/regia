// Riassegnare un passo di approvazione fermo: dalla scheda Approvazioni della richiesta, chi amministra
// l'iter affida il passo dello sponsor a un'altra persona, con la motivazione obbligatoria. Il passo
// mostra da chi a chi è passato, la storia lo racconta e la casella della persona nuova lo riceve.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

/** Richiesta in approvazione da 30 k€: basta lo sponsor (Marta Ferri). */
async function requestInApproval(playwright: Parameters<typeof apiAs>[0], baseURL: string, label: string) {
  const { req } = await apiAs(playwright, baseURL, "richiedente");
  const { id, key } = await newRequest(req, uniq(label));
  await req.dispose();
  const dm = await apiAs(playwright, baseURL, "dm");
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
  await budgetApprovato(playwright, baseURL!, key); // in Approvazione con il budget approvato (N2)
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();
  return { id, key };
}

test("passo fermo dello sponsor: riassegnato con motivazione a un'altra persona, che lo trova da decidere", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { key } = await requestInApproval(playwright, baseURL!, "Sponsor assente");
  const motivo = uniq("Sponsor in congedo");

  // Chi non amministra l'iter non vede il pulsante.
  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=approvazioni`);
  // Anche i due riepiloghi citano lo sponsor all'interno di una frase.
  await expect(page.getByText("Sponsor · Marta Ferri", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Riassegna…" })).toHaveCount(0);

  await login(page, "admin");
  await page.goto(`/e/${key}?scheda=approvazioni`);
  await page.getByRole("button", { name: "Riassegna…" }).click();
  const dialog = page.getByRole("dialog", { name: "Riassegna il passo" });
  await expect(dialog).toContainText("Il passo di «Sponsor · Marta Ferri» è fermo?");
  const confirm = dialog.getByRole("button", { name: "Riassegna", exact: true });
  await expect(confirm).toBeDisabled();
  await scegli(dialog.getByRole("combobox", { name: "A chi lo affidi?" }), "Paolo Riva", { cerca: "Paolo" });
  await expect(confirm).toBeDisabled();
  await dialog.getByLabel("Perché lo riassegni?").fill(motivo);
  await confirm.click();
  await expect(dialog).toHaveCount(0);

  const note = page.getByTestId("passo-riassegnato");
  await expect(note).toContainText("Riassegnato da Sponsor · Marta Ferri a Paolo Riva");
  await expect(note).toContainText(`(Admin Demo): «${motivo}»`);
  // La storia della richiesta racconta la riassegnazione.
  await page.goto(`/e/${key}?scheda=attivita`);
  await page.getByRole("radio", { name: "Storia" }).click();
  await expect(
    page.getByText(`ha riassegnato un passo di approvazione da Sponsor · Marta Ferri a Paolo Riva, motivo «${motivo}»`),
  ).toBeVisible();

  // La casella della persona nuova riceve il passo, quella dello sponsor no.
  const lead = await apiAs(playwright, baseURL!, "lead");
  const mine = await call<{ items: { element_key: string }[] }>(lead.req, "GET", "/api/v1/approvals/inbox");
  expect(mine.items.map((i) => i.element_key)).toContain(key);
  const spo = await apiAs(playwright, baseURL!, "sponsor");
  const theirs = await call<{ items: { element_key: string }[] }>(spo.req, "GET", "/api/v1/approvals/inbox");
  expect(theirs.items.map((i) => i.element_key)).not.toContain(key);
  await lead.req.dispose();
  await spo.req.dispose();
});

test("da telefono: il dialogo sta nello schermo e la motivazione resta obbligatoria", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { key } = await requestInApproval(playwright, baseURL!, "Riassegna da telefono");
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  await page.goto(`/e/${key}?scheda=approvazioni`);
  await page.getByRole("button", { name: "Riassegna…" }).click();
  const dialog = page.getByRole("dialog", { name: "Riassegna il passo" });
  await expect(dialog).toBeVisible();
  await expectNoHorizontalScroll(page);
  await scegli(dialog.getByRole("combobox", { name: "A chi lo affidi?" }), "Anna Moretti", { cerca: "Anna" });
  await expect(dialog.getByRole("button", { name: "Riassegna", exact: true })).toBeDisabled();
  await dialog.getByRole("button", { name: "Annulla" }).click();
  await expect(dialog).toHaveCount(0);
});
