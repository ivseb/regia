// Autore dal portale (esito dell'ondata 6 §5): la referente di business, con il solo ruolo «Richiedente», è
// l'autrice dei requisiti di business secondo il piano documentale. Li trova nella casa del portale, li scrive con
// l'editor a blocchi, li manda in revisione; respinti, rivede la nota e li rimanda; approvati, il documento del
// piano è a posto. Le regole (solo la sua pagina, blocco, versioni, chi non è autore) le prova
// internal/itest/piano_documentale_autore_test.go. Schermate a 1440 e 375 px.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, mostraTuttoPortale, uniq } from "../fixtures";

async function foto(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1440, 1000, "1440"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
}

type Item = { row_key: string; page_key: string; status: string };

test("la referente di business scrive i requisiti di business dal portale e li manda in revisione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const sfx = Math.random().toString(36).slice(2, 7);
  const campo = `taglia_${sfx}`;
  const nome = `Requisiti di business ${sfx}`;
  await call(req, "POST", "/api/v1/fields", {
    key: campo,
    name: "Taglia",
    data_type: "enum",
    options: [{ name: "Piccola" }, { name: "Grande" }],
  });
  await call(req, "PUT", `/api/v1/fields/${campo}/types/project`, {});
  // Una riga in più nel piano, con le impostazioni di adesso (lo spazio solo se manca).
  const attuale = await call<{ rows: Record<string, unknown>[]; settings: { space_key?: string; gate_mode?: string } }>(
    req,
    "GET",
    "/api/v1/projects/document-plan",
  );
  const settings = { ...attuale.settings };
  if (!settings.space_key) {
    settings.space_key = "R" + sfx.toUpperCase();
    await call(req, "POST", "/api/v1/kb/spaces", { key: settings.space_key, name: uniq("Documenti dei progetti") });
  }
  const riga = {
    key: `reqbiz_${sfx}`,
    name: nome,
    condition: `${campo}: Grande`,
    phase: "",
    author_role: "business_owner",
    reviewer_role: "project_manager",
    approver_role: "sponsor",
    template: "",
    source: "Procedura di prova",
  };
  await call(req, "PUT", "/api/v1/projects/document-plan", { rows: [...attuale.rows, riga], settings });

  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Disdetta online"),
    template: "agile",
    no_phases: true,
  });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/business_owner`, {
    reason: "prova",
    member_id: await memberId(req, "Luca Neri"),
  });
  const dm = await apiAs(playwright, baseURL!, "dm");
  const sponsor = await apiAs(playwright, baseURL!, "sponsor");
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/project_manager`, {
    reason: "prova",
    member_id: dm.me.active_tenant!.member_id,
  });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: sponsor.me.active_tenant!.member_id,
  });
  const el = await call<{ element: { id: string; version: number } }>(req, "GET", `/api/v1/elements/${p.key}`);
  await call(req, "PATCH", `/api/v1/elements/${el.element.id}`, {
    version: el.element.version,
    fields: { [campo]: "Grande" },
  });
  const items = async () =>
    (await call<{ items: Item[] }>(req, "GET", `/api/v1/projects/${p.key}/document-plan`)).items.find(
      (i) => i.row_key === riga.key,
    )!;
  const docKey = (await items()).page_key;
  expect(docKey).toBeTruthy();

  // --- Dal portale: la referente trova il documento e lo scrive --------------------------------------
  await login(page, "richiedente");
  const me = await call<{ active_tenant: { permissions: string[] } }>(page.request, "GET", "/api/v1/me");
  expect(me.active_tenant.permissions).not.toContain("element.read");
  await page.goto("/portale");
  await mostraTuttoPortale(page);
  const lista = page.getByTestId("portale-documenti");
  await expect(lista).toContainText(nome);
  await expect(lista).toContainText(p.key);
  await foto(page, "portale-casa");
  await lista.getByRole("link", { name: `Apri il documento ${nome}` }).click();
  await expect(page).toHaveURL(new RegExp(`/portale/documenti/${docKey}$`));
  const doc = page.getByTestId("portale-documento");
  await expect(doc.getByRole("heading", { level: 1 })).toHaveText(nome);
  await expect(doc.getByTestId("stato-documento")).toHaveText("Da scrivere");
  await expect(doc.getByTestId("manda-in-revisione")).toBeDisabled(); // prima si scrive
  await foto(page, "documento-da-scrivere");

  await doc.getByRole("button", { name: "Scrivi il documento" }).click();
  const ed = page.getByTestId("editor-documento");
  const primo = ed.getByRole("textbox", { name: "Paragrafo" }).last();
  await primo.click();
  await page.keyboard.press("End");
  await page.keyboard.type(" La disdetta si fa online in tre passi, con la ricevuta via mail.");
  await ed.getByLabel("Nota della versione (facoltativa)").fill("Prima stesura");
  await foto(page, "documento-editor");
  await ed.getByTestId("salva-documento").click();
  await expect(ed).toHaveCount(0);
  await expect(doc.getByTestId("testo-documento")).toContainText("tre passi");
  await expect(doc.getByTestId("testo-documento")).not.toContainText("## "); // il testo si legge impaginato, non in markdown
  await doc.getByLabel("Messaggio per chi lo approva (facoltativo)").fill("Pronti per la revisione");
  await doc.getByTestId("manda-in-revisione").click();
  await expect(doc.getByTestId("documento-inviato")).toBeVisible();
  await expect(doc.getByTestId("stato-documento")).toHaveText("In revisione");
  await expect(doc.getByRole("button", { name: "Modifica" })).toHaveCount(0);
  await foto(page, "documento-in-revisione");
  expect((await items()).status).toBe("delivered");

  // --- Il PM rivede, lo sponsor respinge con una nota: torna alla referente --------------------------------
  const passo = async (who: typeof dm) => {
    const inbox = await call<{ items: { element_key: string; step_id: string }[] }>(
      who.req,
      "GET",
      "/api/v1/approvals/inbox",
    );
    return inbox.items.find((i) => i.element_key === docKey)?.step_id;
  };
  await expect.poll(() => passo(dm)).toBeTruthy();
  await call(dm.req, "POST", `/api/v1/approvals/steps/${await passo(dm)}/decision`, { decision: "approved" });
  await expect.poll(() => passo(sponsor)).toBeTruthy();
  await call(sponsor.req, "POST", `/api/v1/approvals/steps/${await passo(sponsor)}/decision`, {
    decision: "rejected",
    comment: "Manca il caso del cliente moroso",
  });
  await page.reload();
  await expect(doc.getByTestId("stato-documento")).toHaveText("Da scrivere");
  await expect(doc.getByTestId("nota-respinto")).toContainText("cliente moroso");
  await foto(page, "documento-respinto");

  await doc.getByRole("button", { name: "Modifica" }).click();
  const secondo = ed.getByRole("textbox", { name: "Paragrafo" }).last();
  await secondo.click();
  await page.keyboard.press("End");
  await page.keyboard.type(" Cliente moroso: prima l'avviso.");
  await ed.getByTestId("salva-documento").click();
  await expect(doc.getByTestId("testo-documento")).toContainText("Cliente moroso");
  await doc.getByTestId("manda-in-revisione").click();
  await expect(doc.getByTestId("stato-documento")).toHaveText("In revisione");
  await expect.poll(() => passo(dm)).toBeTruthy();
  await call(dm.req, "POST", `/api/v1/approvals/steps/${await passo(dm)}/decision`, { decision: "approved" });
  await expect.poll(() => passo(sponsor)).toBeTruthy();
  await call(sponsor.req, "POST", `/api/v1/approvals/steps/${await passo(sponsor)}/decision`, { decision: "approved" });
  await expect.poll(async () => (await items()).status).toBe("accepted");
  await page.reload();
  await expect(doc.getByTestId("stato-documento")).toHaveText("Approvato");
  await foto(page, "documento-approvato");

  // Approvato, lo riapre per una nuova versione: quella approvata resta in vigore e la nuova si manda in revisione.
  await doc.getByRole("button", { name: "Modifica" }).click();
  await ed.getByRole("textbox", { name: "Paragrafo" }).last().click();
  await page.keyboard.press("End");
  await page.keyboard.type(" Rivisto a fine trimestre.");
  await ed.getByTestId("salva-documento").click();
  await expect(doc.getByTestId("stato-documento")).toHaveText("Nuova versione in bozza");
  await expect(doc.getByTestId("situazione-documento")).toContainText("resta in vigore la versione");
  await expect(doc.getByTestId("manda-in-revisione")).toBeEnabled();
  expect((await items()).status).toBe("accepted");

  // Il link del cancello porta alla Knowledge: per lei apre il documento nel portale.
  await page.goto(`/documenti/${docKey}`);
  await expect(page).toHaveURL(new RegExp(`/portale/documenti/${docKey}$`));
  await req.dispose();
  await dm.req.dispose();
  await sponsor.req.dispose();
});
