// Portare avanti un rilascio pianificato (docs/releases.md): il release manager (rilasci@demo.test) apre un change,
// pianifica il rilascio dalla scheda con il change già scritto e l'applicazione proposta, ne sposta la data sul
// posto e, senza una pipeline, lo registra a mano con il motivo. Il rilascio resta «dichiarato a mano» nella
// pagina, nell'elenco e nella certificazione. In staging il gate della demo è in avviso: lascia passare.
// Le regole (gate rosso, permessi, audit) le prova internal/itest/devsecops_planned_release_advance_test.go.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("il release manager pianifica dal change, sposta la data e registra a mano il rilascio", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const rnd = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const code = `GS${rnd}`.toUpperCase();
  const appName = `Gestione sinistri ${rnd}`;
  await call(admin.req, "POST", "/api/v1/architecture/applications", { name: appName, code });
  const chg = await call<{ key: string; number: string }>(admin.req, "POST", "/api/v1/changes", {
    title: uniq("Nuovo calcolo della franchigia"),
    class: "Normale",
    applications: [code],
  });
  await admin.req.dispose();

  await login(page, "rilasci");

  // La scheda del change: nessun rilascio ancora, e «Pianifica il rilascio» con l'applicazione del change proposta.
  await page.goto(`/e/${chg.key}`);
  const blocco = page.getByTestId("change-rilasci-pianificati");
  await expect(blocco).toBeVisible();
  await expect(blocco).not.toContainText("Nessun");
  await expect(blocco.getByTestId("change-certification-link")).toHaveCount(0);
  await blocco.getByTestId("pianifica-dal-change").click();
  const form = page.getByTestId("form-pianifica-dal-change");
  await expect(form).toContainText(`Il change ${chg.number} è già scritto`);
  await expect(form.getByRole("combobox", { name: "Applicazione" })).toContainText(appName);
  await form.getByLabel("Nome o versione").fill("MyRelease");
  await form.getByLabel("Data prevista").fill("2026-12-17");
  await page.setViewportSize({ width: 1440, height: 900 });
  await form.getByRole("combobox", { name: "Applicazione" }).click();
  await expect(page.getByRole("option").first()).toBeVisible();
  await page.screenshot({ path: "test-results/rilascio-pianificato/dal-change-tendina-1440.png" });
  await page.keyboard.press("Escape");
  await scegli(form.getByRole("combobox", { name: "Ambiente" }), "staging");
  await form.getByTestId("conferma-pianifica-dal-change").click();

  // La pagina del rilascio pianificato: il prossimo passo dice chi porta avanti il change.
  await expect(page).toHaveURL(/\/releases\/[0-9a-f-]{36}$/);
  const passo = page.getByTestId("prossimo-passo");
  await expect(passo).toBeVisible();
  await expect(page.getByTestId("prossimo-passo-testo")).toHaveAttribute("data-passo", "authorize");
  await expect(page.getByTestId("prossimo-passo-testo")).toContainText(
    `Il change ${chg.number} non è ancora autorizzato`,
  );
  await expect(passo.getByTestId("apri-change")).toBeVisible();

  // Modifica sul posto: la data.
  await passo.getByTestId("modifica-pianificato").click();
  const mod = page.getByTestId("form-modifica-pianificato");
  await mod.getByTestId("modifica-data").fill("2026-12-19");
  await mod.getByTestId("salva-pianificato").click();
  await expect(mod).toHaveCount(0);
  await expect(page.getByTestId("rilascio-pianificato")).toContainText("19/12/2026");

  // Registrazione a mano: motivo obbligatorio, poi il rilascio arriva ed è «dichiarato a mano».
  await passo.getByTestId("apri-registra").click();
  const reg = page.getByTestId("form-registra-a-mano");
  await expect(reg.getByTestId("conferma-registra")).toBeDisabled();
  await reg.getByTestId("registra-motivo").fill("Installata dal fornitore: l'applicazione non ha una pipeline");
  await page.screenshot({ path: "test-results/rilascio-pianificato/registra.png", fullPage: true });
  await reg.getByTestId("conferma-registra").click();

  await expect(page.getByTestId("etichetta-a-mano")).toBeVisible();
  const origin = page.getByTestId("provenienza-rilascio");
  await expect(origin.getByTestId("dichiarato-a-mano")).toContainText(/Dichiarato a mano da Irene Fabbri (il |l')/);
  await expect(origin.getByTestId("dichiarato-a-mano")).toContainText("Installata dal fornitore");
  await expect(page.getByTestId("prossimo-passo-testo")).toHaveAttribute("data-passo", "certify");
  await expect(page.getByTestId("note-markdown")).toContainText("Dichiarato a mano da Irene Fabbri");
  await page.screenshot({ path: "test-results/rilascio-pianificato/dichiarato.png", fullPage: true });
  const rilascio = page.url();

  // Nell'elenco dei rilasci e nella scheda del change.
  await page.goto(`/releases?change=${chg.number}`);
  await expect(page.getByTestId("riga-a-mano")).toContainText("Dichiarato a mano da Irene Fabbri");
  await page.goto(`/e/${chg.key}`);
  await expect(page.getByTestId("change-rilascio-a-mano")).toContainText("Dichiarato a mano da Irene Fabbri");
  await expect(page.getByTestId("change-certification-link")).toBeVisible();

  // Nella certificazione del change.
  await page.goto(`/change/${chg.number}/certification`);
  await expect(page.locator("#contenuto").getByTestId("certificazione-a-mano").first()).toContainText(
    "Dichiarato a mano da Irene Fabbri",
  );

  // A 375 px la pagina del rilascio non scorre in orizzontale.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto(rilascio);
  await expect(page.getByTestId("prossimo-passo")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/rilascio-pianificato/dichiarato-375.png", fullPage: true });

  // A 375 px anche il modulo della scheda del change, con la tendina dell'applicazione aperta.
  await page.goto(`/e/${chg.key}`);
  await page.getByTestId("pianifica-dal-change").click();
  await page.getByTestId("form-pianifica-dal-change").getByRole("combobox", { name: "Applicazione" }).click();
  await expect(page.getByRole("option").first()).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/rilascio-pianificato/dal-change-tendina-375.png" });
});
