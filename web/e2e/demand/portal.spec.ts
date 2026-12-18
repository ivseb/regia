// Il richiedente crea una richiesta dal portale e la vede tra le sue.
import { test, expect } from "@playwright/test";
import { call, compilaUnita, login, scegli, uniq } from "../fixtures";

test("richiedente: nuova richiesta dal portale, invio e conferma", async ({ page }) => {
  await login(page, "richiedente");
  // Si parte senza bozze: con una bozza aperta il portale chiederebbe prima se riprenderla.
  const portal = await call(page.request, "GET", "/api/v1/portal");
  // Un altro test del richiedente, in parallelo, può averla già cancellata: il 404 va bene.
  for (const d of portal.drafts) {
    const r = await page.request.delete(`/api/v1/portal/drafts/${d.id}`);
    expect([200, 204, 404], `DELETE bozza ${d.id}: ${r.status()}`).toContain(r.status());
  }
  await page.goto("/richieste");
  // Il richiedente vede solo il portale: le pagine interne lo riportano lì.
  await expect(page).toHaveURL(/\/portale$/);
  await expect(page.getByRole("heading", { name: /^Ciao / })).toBeVisible();

  await page
    .getByRole("region", { name: "Di cosa hai bisogno?" })
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { name: "Nuova richiesta", exact: true }) })
    .getByRole("link", { name: "Inizia" })
    .click();
  await expect(page.getByRole("heading", { name: "Nuova richiesta", level: 1 })).toBeVisible();
  const title = uniq("Archivio digitale dei verbali");
  const next = page.getByRole("button", { name: "Avanti" });
  await expect(next).toBeDisabled();
  await page.getByRole("textbox", { name: /In una riga, cosa ti serve/ }).fill(title);
  await page
    .getByRole("textbox", { name: /Raccontaci il bisogno/ })
    .fill("Oggi i verbali sono su carta e si perdono tra gli uffici.");
  await next.click();
  await expect(page.getByRole("heading", { name: "Tempi e contesto", level: 2 })).toBeVisible();
  // L'unità può essere già compilata dal profilo. Controlliamo esplicitamente
  // entrambe le condizioni, anche se il profilo cambia durante gli altri test.
  const unita = page.getByRole("combobox", { name: /Per quale unità/ });
  await expect(unita).toBeVisible();
  if (await unita.getAttribute("data-value")) {
    await expect(next).toBeEnabled();
    await scegli(unita, { value: "" });
  }
  await expect(next).toBeDisabled();
  await compilaUnita(page);
  await next.click();
  // «Altri dettagli» c'è solo se il tipo ha campi in più da chiedere nel portale: altri test, sugli
  // stessi dati demo e in parallelo, cambiano i campi, quindi il passo può mancare.
  const altri = page.getByRole("heading", { name: "Altri dettagli", level: 2 });
  const controlla = page.getByRole("heading", { name: "Controlla e invia", level: 2 });
  await expect(altri.or(controlla)).toBeVisible();
  if (await altri.isVisible()) await next.click();
  await expect(controlla).toBeVisible();
  await expect(page.getByText(title)).toBeVisible();
  await page.getByRole("button", { name: /^Invia/ }).click();
  // Descrizione o unità mancanti: prima dell'invio il portale chiede conferma.
  await page
    .getByRole("button", { name: "Invia lo stesso" })
    .click({ timeout: 2000 })
    .catch(() => undefined);

  // Conferma: chiave assegnata, fase "Inviata" e la richiesta è tra "Le mie richieste".
  await expect(page).toHaveURL(/\/portale\/richieste\/DEM-\d+/);
  const key = /DEM-\d+/.exec(page.url())![0];
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
  await expect(page.getByText("Inviata").first()).toBeVisible();
  await page
    .getByRole("link", { name: /portale richieste/ })
    .first()
    .click();
  await expect(
    page.getByRole("region", { name: "Le mie richieste" }).getByRole("link", { name: new RegExp(`${key} ${title}`) }),
  ).toBeVisible();
});

test("portale: due «Avanti» rapidi con la rete lenta non riportano indietro e non doppiano la bozza", async ({
  page,
}) => {
  await login(page, "richiedente");
  // Con una bozza aperta (i dati demo ne hanno una) la voce del catalogo offre «Riprendi la bozza»
  // al posto di «Inizia»: si parte senza bozze, come nel test qui sopra.
  const portal = await call(page.request, "GET", "/api/v1/portal");
  for (const d of portal.drafts) {
    const r = await page.request.delete(`/api/v1/portal/drafts/${d.id}`);
    expect([200, 204, 404], `DELETE bozza ${d.id}: ${r.status()}`).toContain(r.status());
  }
  await page.goto("/portale");
  await page
    .getByRole("region", { name: "Di cosa hai bisogno?" })
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { name: "Nuova richiesta", exact: true }) })
    .getByRole("link", { name: "Inizia" })
    .click();
  await expect(page.getByRole("heading", { name: "Nuova richiesta", level: 1 })).toBeVisible();
  // Se un altro test ha appena aperto una bozza della stessa voce, il portale chiede: si inizia una richiesta nuova.
  const cosa = page.getByRole("heading", { name: "Cosa ti serve", level: 2 });
  const nuova = page.getByRole("button", { name: "Inizia una richiesta nuova" });
  await expect(cosa.or(nuova)).toBeVisible();
  if (await nuova.isVisible()) await nuova.click();
  await expect(cosa).toBeVisible();
  // La creazione della bozza tarda: intanto si va avanti di un altro passo.
  await page.route("**/api/v1/portal/drafts", async (r) => {
    if (r.request().method() === "POST") await new Promise((ok) => setTimeout(ok, 1500));
    await r.continue();
  });
  const title = uniq("Bozza veloce");
  await page.getByRole("textbox", { name: /In una riga, cosa ti serve/ }).fill(title);
  const next = page.getByRole("button", { name: "Avanti" });
  // La descrizione è obbligatoria all'invio nelle organizzazioni nuove: senza, «Avanti» resta spento.
  await expect(next).toBeDisabled();
  await page.getByRole("textbox", { name: /Raccontaci il bisogno/ }).fill("Un bisogno scritto dal test.");
  await next.click();
  await expect(page.getByRole("heading", { name: "Tempi e contesto", level: 2 })).toBeVisible();
  await compilaUnita(page);
  await next.click();
  const avanti = page
    .getByRole("heading", { name: "Altri dettagli", level: 2 })
    .or(page.getByRole("heading", { name: "Controlla e invia", level: 2 }));
  await expect(avanti).toBeVisible();
  // Finito il salvataggio lento il modulo resta dov'è, con il titolo scritto.
  await expect
    .poll(
      async () =>
        (await call(page.request, "GET", "/api/v1/portal")).drafts.filter((d: { title: string }) => d.title === title)
          .length,
      { timeout: 10_000 },
    )
    .toBe(1);
  await page.waitForTimeout(500);
  await expect(avanti).toBeVisible();
  await expect(page.getByRole("heading", { name: "Tempi e contesto", level: 2 })).toHaveCount(0);
  const mine = (await call(page.request, "GET", "/api/v1/portal")).drafts.filter(
    (d: { title: string }) => d.title === title,
  );
  for (const d of mine) await page.request.delete(`/api/v1/portal/drafts/${d.id}`);
});
