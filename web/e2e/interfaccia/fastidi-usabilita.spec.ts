// Fastidi di usabilità (terzo giro). Portale: la richiesta rimandata è in evidenza in home («Tornata da te»),
// il motivo resta in vista mentre la si modifica, l'ultimo passo «Controlla e invia» la invia davvero e dopo
// l'invio non resta «Modifiche salvate». Telefono a 375 px: chi arriva per decidere vede il titolo e i
// pulsanti della decisione, e «+ Crea» non li copre.
import { test, expect } from "@playwright/test";
import {
  advance,
  apiAs,
  call,
  expectNoHorizontalScroll,
  login,
  mostraTuttoPortale,
  newRequest,
  uniq,
} from "../fixtures";
import { budgetApprovato } from "../budget";

test("portale: tornata da te in evidenza, motivo in vista e «Salva e invia» all'ultimo passo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Registro delle firme");
  const { id, key } = await newRequest(ric.req, title);
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  const motivo = "Indica quante firme servono al mese.";
  await call(dm.req, "POST", `/api/v1/elements/${id}/transitions`, { to: "Bozza", comment: motivo });
  await dm.req.dispose();

  await login(page, "richiedente");
  await page.goto("/portale");
  await mostraTuttoPortale(page);
  // In evidenza, non tra le altre richieste.
  const tornate = page.getByTestId("portale-tornate");
  await expect(tornate).toContainText("Tornata da te: completala");
  await expect(tornate).toContainText(title);
  await expect(page.getByRole("region", { name: "Le mie richieste" }).getByText(title)).toHaveCount(0);
  await tornate.getByRole("link", { name: `Completa «${title}»` }).click();
  await expect(page).toHaveURL(new RegExp(`/portale/richieste/${key}`));

  // Mentre si modifica, il motivo del rinvio resta in vista.
  await page.getByRole("button", { name: "Modifica la richiesta" }).click();
  await expect(page.getByRole("heading", { name: "Modifica la richiesta", level: 1 })).toBeVisible();
  await expect(page.getByRole("region", { name: "Perché è tornata da te" })).toContainText(motivo);
  const bisogno = page.getByRole("textbox", { name: /Raccontaci il bisogno/ });
  await bisogno.fill("Richiesta creata dai test end-to-end. Circa 300 firme al mese.");
  const controlla = page.getByRole("heading", { name: "Controlla e invia", level: 2 });
  const next = page.getByRole("button", { name: "Avanti" });
  for (let i = 0; i < 6 && !(await controlla.isVisible()); i++) await next.click();
  await expect(page.getByRole("region", { name: "Perché è tornata da te" })).toContainText(motivo);
  // «Controlla e invia» invia davvero; si può anche solo salvare.
  await expect(page.getByRole("button", { name: "Salva le modifiche" })).toBeVisible();
  // La domanda del rimando ha una risposta obbligatoria: senza, «Salva e invia» resta spento (C13).
  await expect(page.getByRole("button", { name: "Salva e invia" })).toBeDisabled();
  await page
    .getByTestId("portale-risposta-rimando-modulo")
    .getByRole("textbox")
    .fill("Servono circa 300 firme al mese.");
  await page.getByRole("button", { name: "Salva e invia" }).click();
  // Descrizione o unità mancanti: prima dell'invio il portale chiede conferma.
  await page
    .getByRole("button", { name: "Invia lo stesso" })
    .click({ timeout: 2000 })
    .catch(() => undefined);

  await expect(page.getByRole("status").filter({ hasText: "Richiesta inviata" })).toBeVisible();
  await expect(page.getByText("Modifiche salvate")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Modifica la richiesta" })).toHaveCount(0);
  const adm = await apiAs(playwright, baseURL!, "admin");
  await expect.poll(async () => (await call(adm.req, "GET", `/api/v1/elements/${id}`)).element.state).toBe("Inviata");
  await adm.req.dispose();

  // Inviata, esce da «Tornate da te».
  await page.goto("/portale");
  await mostraTuttoPortale(page);
  await expect(page.getByRole("region", { name: "Le mie richieste" }).getByText(title)).toBeVisible();
  await expect(page.getByTestId("portale-tornate")).toHaveCount(0);
});

test.describe("telefono (375 px)", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("chi arriva per decidere vede il titolo e i pulsanti, e «+ Crea» non li copre", async ({
    page,
    playwright,
    baseURL,
  }) => {
    const { req } = await apiAs(playwright, baseURL!, "richiedente");
    const title = uniq("Archivio dei verbali");
    const { id, key } = await newRequest(req, title);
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

    await login(page, "sponsor");
    await page.goto(`/e/${key}?scheda=approvazioni`);
    const approva = page.getByRole("button", { name: "Approva", exact: true });
    await expect(approva).toBeVisible();
    // Le parti sopra la decisione si caricano dopo: si aspetta che la pagina si assesti.
    await page.waitForTimeout(1800);
    await expect(page.getByRole("heading", { name: title, level: 1 })).toBeInViewport();
    await expect(approva).toBeInViewport();
    // Nella scheda «+ Crea» non c'è: copriva i pulsanti della decisione.
    await expect(page.getByRole("button", { name: "+ Crea" })).toHaveCount(0);
    await expectNoHorizontalScroll(page);

    // Altrove resta, in basso dove arriva il pollice.
    await page.goto("/richieste");
    await expect(page.getByRole("button", { name: "+ Crea" })).toBeVisible();
  });
});
