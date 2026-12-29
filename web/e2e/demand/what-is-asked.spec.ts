// «Cosa si chiede»: la scheda della richiesta mostra descrizione e campi di testo Markdown come un documento
// impaginato, con i dati principali in una riga; si modifica sul posto; i campi di testo non si ripetono nel pannello
// «Campi». Il progetto nato dalla richiesta la riporta nella Panoramica («La richiesta del business»), in sola lettura.
// Schermate a 1440 e 375 px.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

type Detail = { element: { version: number }; approvals: { steps: { id: string; can_decide: boolean }[] }[] };

async function photo(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1440, 1000, "1440"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1400, height: 900 });
}

test("cosa si chiede: documento impaginato, modifica sul posto, campo non doppio e riquadro nel progetto", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = (await apiAs(playwright, baseURL!, "admin")).req;
  const sfx = uniq("x").split(" ")[1];
  const obiettivi = { key: `obiettivi_${sfx}`, name: `Obiettivi ${sfx}` };
  const requisiti = { key: `requisiti_${sfx}`, name: `Requisiti ${sfx}` };
  for (const f of [obiettivi, requisiti]) {
    await call(admin, "POST", "/api/v1/fields", {
      key: f.key,
      name: f.name,
      data_type: "text",
      settings: { markdown: true },
    });
    await call(admin, "PUT", `/api/v1/fields/${f.key}/types/business_request`, {});
  }
  try {
    const titolo = uniq("Archivio unico delle delibere");
    const { id, key } = await newRequest(admin, titolo, {
      extra: {
        description:
          "## Contesto\n\nOggi le delibere stanno in **tre cartelle** diverse.\n\n- una per anno\n- una per ufficio",
      },
      fields: { [obiettivi.key]: "### Risultati attesi\n\nUn solo posto dove cercare." },
    });

    await login(page, "admin");
    await page.goto(`/e/${key}?tab=summary`);
    const box = page.getByTestId("cosa-si-chiede");
    await expect(page.getByRole("heading", { name: "Cosa si chiede", level: 3 })).toBeVisible();
    // Sezioni nell'ordine: descrizione, poi i campi; il testo è impaginato (titoli ed elenchi veri, niente «##»).
    await expect(box.getByRole("heading", { name: "Perché serve", level: 4 })).toBeVisible();
    await expect(box.getByRole("heading", { name: obiettivi.name, level: 4 })).toBeVisible();
    await expect(box.getByRole("heading", { name: "Contesto" })).toBeVisible();
    await expect(box.getByRole("heading", { name: "Risultati attesi" })).toBeVisible();
    await expect(box.getByRole("listitem")).toHaveCount(2);
    await expect(box.getByTestId("cosa-testo")).not.toContainText("##");
    await expect(box.getByTestId("cosa-testo")).toContainText("tre cartelle");
    // Di lato i dati principali: ciò che manca si vede.
    const facts = page.getByTestId("cosa-fatti");
    await expect(facts.locator('[data-fact="sponsor"]')).toContainText("Marta Ferri");
    await expect(facts.locator('[data-fact="unit"]')).not.toContainText("Da indicare");
    await expect(facts.locator('[data-fact="desired"]')).toContainText("Da indicare");
    // Il campo vuoto invita a scrivere, senza un titolo sopra il niente.
    await expect(box.getByTestId("cosa-vuoti")).toContainText(requisiti.name);

    // Modifica sul posto: una sezione vuota si compila…
    await box.getByRole("button", { name: `Aggiungi «${requisiti.name}»` }).click();
    await box
      .getByRole("textbox", { name: requisiti.name })
      .fill("- Accesso con le credenziali dell'ente\n- Ricerca per numero di delibera");
    await box.getByRole("button", { name: "Salva" }).click();
    await expect(box.getByText("Ricerca per numero di delibera")).toBeVisible();
    await expect(box.getByRole("listitem")).toHaveCount(4);
    // …e una piena si cambia.
    await box.getByRole("button", { name: `Modifica «${obiettivi.name}»` }).click();
    await box.getByRole("textbox", { name: obiettivi.name }).fill("Un solo posto dove cercare, per tutti gli uffici.");
    await box.getByRole("button", { name: "Salva" }).click();
    await expect(box.getByText("per tutti gli uffici")).toBeVisible();
    await expect
      .poll(
        async () =>
          (await call<{ element: { fields: Record<string, unknown> } }>(admin, "GET", `/api/v1/elements/${key}`))
            .element.fields[obiettivi.key],
      )
      .toBe("Un solo posto dove cercare, per tutti gli uffici.");

    // Il pannello «Campi» non ripete i campi che stanno nel riquadro.
    await expect(page.locator("aside").getByText(obiettivi.name)).toHaveCount(0);
    await expect(page.locator("aside").getByText(requisiti.name)).toHaveCount(0);
    await photo(page, "richiesta");

    // Nelle altre schede il riquadro non c'è, e il pannello continua a non ripetere i testi: si leggono in un posto solo.
    await page.goto(`/e/${key}?tab=activity`);
    await expect(page.getByTestId("cosa-si-chiede")).toHaveCount(0);
    await expect(page.locator("aside").getByText(obiettivi.name, { exact: true })).toHaveCount(0);

    // Il progetto nato dalla richiesta riporta cosa si chiede, in sola lettura.
    // Il progetto nasce dopo l'approvazione: la richiesta fa il suo percorso (via API), poi si crea il progetto.
    const dm = await apiAs(playwright, baseURL!, "dm");
    await advance(dm.req, id, "Triage", "Valutazione");
    await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
      estimate_low_cents: 2_000_000,
      estimate_high_cents: 3_000_000,
    });
    await advance(dm.req, id, "Prioritizzazione");
    await budgetApprovato(playwright, baseURL!, key);
    const el = await call<Detail>(dm.req, "GET", `/api/v1/elements/${id}`);
    await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
      version: el.element.version,
      fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
    });
    await advance(dm.req, id, "Approvazione");
    const deciders: APIRequestContext[] = [];
    for (const who of ["sponsor", "pmo", "admin"]) deciders.push((await apiAs(playwright, baseURL!, who)).req);
    for (let round = 0; round < 4; round++) {
      for (const u of deciders) {
        const d = await call<Detail>(u, "GET", `/api/v1/elements/${id}`);
        for (const st of d.approvals[0]?.steps ?? [])
          if (st.can_decide)
            await call(u, "POST", `/api/v1/approvals/steps/${st.id}/decision`, { decision: "approved" });
      }
    }
    let pj = (await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects")).items.find(
      (p) => p.title === titolo,
    );
    if (!pj) {
      await call(admin, "POST", `/api/v1/demand/requests/${key}/project`, {});
      pj = (await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects")).items.find(
        (p) => p.title === titolo,
      );
    }
    expect(pj, "progetto della richiesta").toBeTruthy();
    // Il progetto riporta cosa si chiede, in sola lettura.
    await page.goto(`/e/${pj!.key}`);
    const riq = page.getByTestId("richiesta-del-business-riquadro");
    await expect(riq.getByRole("heading", { name: "La richiesta del business", level: 3 })).toBeVisible();
    await expect(riq.getByRole("link", { name: new RegExp(titolo) })).toBeVisible();
    await expect(riq).toContainText("Fase:");
    // La descrizione è la stessa del progetto nato dalla richiesta: sta in testa alla scheda e nel riquadro non si ripete.
    await expect(riq.getByRole("heading", { name: "Contesto" })).toHaveCount(0);
    await expect(page.getByText("tre cartelle").first()).toBeVisible();
    await expect(riq).toContainText("per tutti gli uffici");
    await expect(riq.getByRole("button", { name: /Modifica|Aggiungi/ })).toHaveCount(0);
    await photo(page, "progetto");
  } finally {
    for (const f of [obiettivi, requisiti]) await admin.delete(`/api/v1/fields/${f.key}/types/business_request`);
    await admin.dispose();
  }
});
