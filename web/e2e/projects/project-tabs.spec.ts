// Le schede della pagina del progetto non restano tagliate. Con «Approvazioni» il gruppo «Avanzamento» non stava
// in una riga a 1440 px e l'ultimo nome («Storia») si leggeva «S». Come sulla richiesta: da tablet in su ciò che
// non ci sta va a capo; sul telefono la riga scorre e la pagina no.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

type Misura = { testo: string; tagliata: boolean; fuori: boolean };

/** Di ogni nome nella riga delle schede: se il testo è troncato e se esce dalla riga (o dallo schermo); se la riga
 * scorre e su quante righe sta. */
async function misura(page: Page): Promise<{ voci: Misura[]; scorre: boolean; righe: number }> {
  const nav = page.getByTestId("schede-gruppi");
  await expect(nav).toBeVisible();
  return nav.evaluate((el) => {
    const box = el.getBoundingClientRect();
    const limite = Math.min(box.right, window.innerWidth);
    const voci = [...el.querySelectorAll("button")].map((b) => {
      const r = b.getBoundingClientRect();
      return {
        testo: (b.textContent ?? "").trim(),
        tagliata: b.scrollWidth > b.clientWidth + 1,
        fuori: r.right > limite + 1 || r.left < box.left - 1,
      };
    });
    const righe = new Set([...el.querySelectorAll("button")].map((b) => Math.round(b.getBoundingClientRect().top)))
      .size;
    return { voci, scorre: el.scrollWidth > el.clientWidth + 1, righe };
  });
}

test("progetto con un'approvazione in corso: a 1440 px nessuna scheda è tagliata, a 375 px la riga scorre e la pagina no", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Schede intere"),
    template: "waterfall",
  });
  // Il cancello della prima fase chiesto allo sponsor: sul progetto compare «Approvazioni».
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: await memberId(req, "Marta Ferri"),
  });
  const piano = await call<{ phases: { id: string }[] }>(req, "GET", `/api/v1/projects/${p.key}/plan`);
  await call(req, "POST", `/api/v1/plan-phases/${piano.phases[0].id}/gate`);
  await req.dispose();

  await page.setViewportSize({ width: 1440, height: 900 });
  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=approvals`);
  const nav = page.getByTestId("schede-gruppi");
  await expect(nav.getByRole("tab", { name: /^Approvazioni/ })).toHaveAttribute("aria-selected", "true");
  await expect(nav.getByRole("button", { name: "Storia", exact: true })).toBeVisible();
  let m = await misura(page);
  expect(m.voci.map((v) => v.testo)).toContain("Storia");
  expect(
    m.voci.filter((v) => v.tagliata || v.fuori),
    "schede tagliate o fuori dalla riga a 1440 px",
  ).toEqual([]);
  expect(m.scorre, "a 1440 px la riga delle schede non scorre: va a capo").toBe(false);
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("schede-1440.png") });
  // Dove la riga non ci sta (schermo più stretto, o più schede: «Requisiti» quando il progetto nasce da una richiesta)
  // va a capo: più righe, nessuna scheda tagliata, niente da scorrere.
  await page.setViewportSize({ width: 1100, height: 900 });
  await expect
    .poll(async () => (await misura(page)).righe, { message: "a 1100 px le schede vanno a capo" })
    .toBeGreaterThan(1);
  m = await misura(page);
  expect(
    m.voci.filter((v) => v.tagliata || v.fuori),
    "schede tagliate o fuori dalla riga a 1100 px",
  ).toEqual([]);
  expect(m.scorre).toBe(false);
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("schede-1100.png") });
  await page.setViewportSize({ width: 1440, height: 900 });
  // «Storia» si apre e mostra le sue schede, anch'esse intere.
  await nav.getByRole("button", { name: "Storia", exact: true }).click();
  await expect(nav.getByRole("tab", { name: /^Attività/ })).toHaveAttribute("aria-selected", "true");
  m = await misura(page);
  expect(m.voci.filter((v) => v.tagliata || v.fuori)).toEqual([]);

  // Sul telefono la riga scorre (la scheda aperta è in vista, l'ultima si raggiunge), la pagina no.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto(`/e/${p.key}?tab=approvals`);
  const aperta = nav.getByRole("tab", { name: /^Approvazioni/ });
  await expect(aperta).toHaveAttribute("aria-selected", "true");
  await expect(aperta).toBeInViewport({ ratio: 1 });
  m = await misura(page);
  expect(
    m.voci.filter((v) => v.tagliata),
    "nomi troncati a 375 px",
  ).toEqual([]);
  await expectNoHorizontalScroll(page);
  // Le ultime schede arrivano dopo le prime e allungano la riga: si scorre finché l'ultima si vede. Lo scorrimento si ferma al
  // pixel intero, quindi una frazione di pixel può restare fuori senza che manchi niente.
  await expect(async () => {
    await nav.evaluate((el) => (el.scrollLeft = el.scrollWidth));
    await expect(nav.getByRole("button", { name: "Storia", exact: true })).toBeInViewport({
      ratio: 0.99,
      timeout: 500,
    });
  }).toPass({ timeout: 10_000 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("schede-375.png") });
  // Il selettore raggiunge anche una scheda in un gruppo chiuso senza trascinare la barra.
  await page.getByRole("combobox", { name: "Vai alla scheda" }).click();
  await page
    .getByRole("option", { name: /^Attività/ })
    .first()
    .click();
  await expect(page).toHaveURL(/tab=activity/);
  await expect(nav.getByRole("tab", { name: /^Attività/ })).toHaveAttribute("aria-selected", "true");
  await expectNoHorizontalScroll(page);
});
