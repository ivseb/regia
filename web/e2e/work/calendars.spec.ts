// Calendari (docs/calendario-aziendale.md): l'amministratore crea un calendario con il santo patrono e
// una chiusura, vede l'anteprima del mese con i giorni non lavorativi, lo assegna a una persona e lo
// salva; chi non può modificare lo vede in sola lettura; il telefono non scorre in orizzontale.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

/** Un giorno feriale tra il 10 e il 13 del mese dopo (mai festivo), come AAAA-MM-GG. */
function giornoFeriale(): string {
  const oggi = new Date();
  for (let g = 10; g <= 13; g++) {
    const d = new Date(Date.UTC(oggi.getFullYear(), oggi.getMonth() + 1, g));
    if (d.getUTCDay() >= 1 && d.getUTCDay() <= 5) return d.toISOString().slice(0, 10);
  }
  throw new Error("nessun giorno feriale");
}

test("creo un calendario con patrono e chiusura, lo vedo nell'anteprima e lo assegno", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const nome = uniq("Sede di prova");
  const patrono = giornoFeriale();
  const chiusura = new Date(patrono);
  chiusura.setUTCDate(chiusura.getUTCDate() + 1);
  const giorno = Number(patrono.slice(8));
  try {
    await login(page, "admin");
    await page.goto("/configurazione/calendari");
    await expect(page.getByRole("heading", { name: "Calendari", level: 1 })).toBeVisible();
    // Il predefinito c'è sempre: Italia, lunedì-venerdì.
    const elenco = page.getByTestId("calendari-elenco");
    await expect(elenco.getByTestId("calendario-voce").first()).toContainText("Predefinito");

    // Nuovo calendario con il santo patrono (ogni anno) e una chiusura il giorno dopo.
    await page.getByTestId("calendario-nuovo").click();
    await page.getByTestId("calendario-nome").fill(nome);
    await page.getByTestId("calendario-aggiungi-patron").click();
    const righe = page.getByTestId("calendario-giorno-speciale");
    await righe.nth(0).getByLabel("Nome del giorno speciale 1").fill("Santo patrono di prova");
    await righe.nth(0).getByLabel("Dal").fill(patrono);
    await page.getByTestId("calendario-aggiungi-closure").click();
    await righe.nth(1).getByLabel("Nome del giorno speciale 2").fill("Chiusura di prova");
    await righe.nth(1).getByLabel("Dal").fill(chiusura.toISOString().slice(0, 10));

    // Anteprima: nel mese dopo il patrono e la chiusura non sono lavorativi.
    await page.getByRole("button", { name: "Mese successivo" }).click();
    const anteprima = page.getByTestId("calendario-anteprima");
    const cella = (n: number) => anteprima.getByRole("gridcell", { name: new RegExp(`^${n}: `) });
    await expect(cella(giorno)).toHaveAttribute("data-kind", "patron");
    await expect(cella(giorno)).toHaveAttribute("data-workday", "0");
    await expect(cella(giorno + 1)).toHaveAttribute("data-kind", "closure");
    await expect(anteprima.getByTestId("anteprima-speciali")).toContainText("Santo patrono di prova");

    // Una persona (Paolo Riva) lavora con questo calendario.
    // (scelta multipla: l'elenco resta aperto, si chiude con Esc)
    await page.getByRole("combobox", { name: "Persone" }).click();
    await page.getByRole("combobox", { name: /^Cerca/ }).fill("Paolo");
    await page.getByRole("option", { name: "Paolo Riva" }).click();
    await page.keyboard.press("Escape");

    // «Cosa cambia» elenca le novità; senza nome non si salva.
    await expect(page.getByTestId("bozza-differenze")).toContainText("Santo patrono di prova");
    await page.getByRole("button", { name: "Crea il calendario" }).click();

    // Salvato: lo trovo nell'elenco con un destinatario, e l'API lo conferma.
    await expect(elenco.getByTestId("calendario-voce").filter({ hasText: nome })).toContainText("1 destinatario");
    const dopo = await call<{
      items: { id: string; name: string; days: { kind: string; yearly: boolean }[]; links: { kind: string }[] }[];
    }>(adm.req, "GET", "/api/v1/calendars");
    const mio = dopo.items.find((c) => c.name === nome);
    expect(mio?.days.map((d) => d.kind).sort()).toEqual(["closure", "patron"]);
    expect(mio?.days.find((d) => d.kind === "patron")?.yearly).toBe(true);
    expect(mio?.links).toEqual([expect.objectContaining({ kind: "member" })]);

    // Ogni salvataggio è nel registro di audit, con prima e dopo.
    const audit = await call<{ items: { action: string; payload: { after?: { name: string } } }[] }>(
      adm.req,
      "GET",
      "/api/v1/audit?action=calendar.create&limit=20",
    );
    expect(audit.items.some((a) => a.payload.after?.name === nome)).toBe(true);

    // Telefono: niente scorrimento orizzontale.
    await page.setViewportSize({ width: 375, height: 812 });
    await page.reload();
    await expect(page.getByTestId("calendari-pagina")).toBeVisible();
    await page.getByTestId("calendario-voce").filter({ hasText: nome }).click();
    await expect(page.getByTestId("calendario-editor")).toBeVisible();
    await expectNoHorizontalScroll(page);
  } finally {
    const l = await call<{ items: { id: string; name: string }[] }>(adm.req, "GET", "/api/v1/calendars");
    const mio = l.items.find((c) => c.name === nome);
    if (mio) await call(adm.req, "DELETE", `/api/v1/calendars/${mio.id}`);
  }
});

test("chi non può modificare vede i calendari in sola lettura", async ({ page }) => {
  await login(page, "lead");
  await page.goto("/configurazione/calendari");
  await expect(page.getByTestId("calendari-sola-lettura")).toBeVisible();
  await expect(page.getByTestId("calendario-nuovo")).toHaveCount(0);
  await expect(page.getByTestId("calendario-nome")).toBeDisabled();
  // L'anteprima funziona anche in sola lettura.
  await expect(page.getByTestId("calendario-anteprima").getByRole("gridcell").first()).toBeVisible();
});
