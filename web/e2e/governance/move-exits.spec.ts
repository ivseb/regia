// Pubblicazione di un processo: le richieste ferme in una fase di cui la bozza cambia i passaggi in
// uscita passano alla versione nuova. L'editor lo dice sotto «+ Nuovo passaggio da questa fase»,
// l'anteprima della pubblicazione lo propone e spiega perché.
import { test, expect } from "@playwright/test";
import { call, login, uniq } from "../fixtures";

type Def = { transitions: { from: string[] }[] };

test("uscite cambiate: avviso nell'editor e proposta nell'anteprima", async ({ page }) => {
  await login(page, "admin");
  // Un processo che vale solo per una stima enorme e unica di questa prova (nessun altro test la usa,
  // neanche un tentativo precedente), senza uscita da «Ritirata».
  const name = uniq("Uscite cambiate");
  const key = name.toLowerCase().replaceAll(/[^a-z0-9]+/g, "_");
  const soglia = 1_000_000_000 + Math.floor(Math.random() * 8_000_000_000);
  await call(page.request, "POST", "/api/v1/processes", {
    key,
    name,
    type: "business_request",
    priority: 7,
    applies_when: `estimate_max: >${soglia} estimate_max: <${soglia + 2}`,
    copy_from: "demand_standard",
  });
  const p = await call<{ draft?: Def; current?: Def }>(page.request, "GET", `/api/v1/processes/${key}`);
  const def = (p.draft ?? p.current)!;
  def.transitions = def.transitions.filter((t) => !t.from.includes("Ritirata"));
  await call(page.request, "PUT", `/api/v1/processes/${key}/draft`, { definition: def, notes: "Senza Riprendi" });
  await call(page.request, "POST", `/api/v1/processes/${key}/publish`, {});

  // Una richiesta su questo processo, ritirata.
  const r = await call<{ id: string; key: string }>(page.request, "POST", "/api/v1/demand/requests", {
    title: uniq("Ritirata per errore"),
    estimate_high_cents: (soglia + 1) * 100,
  });
  const el = await call<{ process: { key: string } }>(page.request, "GET", `/api/v1/elements/${r.key}`);
  expect(el.process.key).toBe(key);
  await call(page.request, "POST", `/api/v1/elements/${r.id}/transitions`, { to: "Ritirata" });

  // Nell'editor: senza modifiche nessun avviso; con un passaggio nuovo da Ritirata, l'avviso.
  await page.goto(`/processes/${key}`);
  // Il salvataggio automatico può arrivare prima del clic su «Salva bozza» e spegnere il pulsante: qui si salva a mano.
  await page.getByRole("checkbox", { name: "salvataggio automatico" }).uncheck();
  const nodo = page
    .getByRole("group", { name: "Diagramma delle fasi e dei passaggi" })
    .getByRole("button", { name: /^Ritirata/ });
  await nodo.click();
  const props = page.getByRole("complementary", { name: "Proprietà dell'elemento selezionato" });
  const nuovo = props.getByRole("button", { name: "+ Nuovo passaggio da questa fase" });
  await expect(nuovo).toBeVisible();
  await expect(props.getByTestId("sposta-avviso")).toHaveCount(0);
  await nuovo.click();
  await nodo.click();
  await expect(props.getByTestId("sposta-avviso")).toHaveText(
    "1 richiesta è ferma in Ritirata su una versione precedente: alla pubblicazione passerà alla versione nuova.",
  );

  // Anteprima della pubblicazione: Ritirata passa alla versione nuova, con il perché.
  await page.getByRole("button", { name: "Salva bozza" }).click();
  await expect
    .poll(async () =>
      (await call<{ draft?: Def }>(page.request, "GET", `/api/v1/processes/${key}`)).draft?.transitions.some((t) =>
        t.from.includes("Ritirata"),
      ),
    )
    .toBe(true);
  await page.reload();
  const flow = page.getByRole("region", { name: "Pubblica con una data" });
  await flow.getByRole("button", { name: "Vedi l'anteprima" }).click();
  const riga = flow.getByRole("row").filter({ hasText: "Ritirata" });
  await expect(riga.getByRole("combobox", { name: "Che cosa succede in fase Ritirata" })).toContainText(
    "Passano alla versione nuova",
  );
  await expect(riga).toContainText("Cambiano i passaggi in uscita da questa fase.");
});
