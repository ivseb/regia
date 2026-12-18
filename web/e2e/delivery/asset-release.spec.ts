// Il rilascio di un asset: il release manager parte dalla scheda dell'asset, sceglie che cosa esce con un solo numero di
// change, vede nel pannello chi è pronto, chi manca e chi resta fuori, e poi sposta la data di tutte insieme.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("più applicazioni di un asset escono con un solo change", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const rnd = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const asset = await call<{ id: string }>(admin.req, "POST", "/api/v1/architecture/assets", { name: uniq("Vendere") });
  const nomi = ["Cassa", "Magazzino", "Listini"].map((n) => `${n} ${rnd}`);
  const codici = ["CS", "MG", "LS"].map((c) => `${c}${rnd}`.toUpperCase());
  for (const [i, name] of nomi.entries()) {
    const a = await call<{ id: string }>(admin.req, "POST", "/api/v1/architecture/applications", {
      name,
      code: codici[i],
    });
    await admin.req.post(`/api/v1/architecture/assets/${asset.id}/components`, {
      data: { application_id: a.id, relation: "composed_of" },
      headers: { Origin: baseURL! },
    });
  }
  const assets = await call<{ items: { id: string; key: string }[] }>(admin.req, "GET", "/api/v1/architecture/assets");
  const key = assets.items.find((a) => a.id === asset.id)!.key;
  const push = (i: number, version: string) =>
    call(admin.req, "POST", "/api/v1/devsecops/releases", {
      format: "regia.devsecops/v1",
      service: { name: `svc-${codici[i]!.toLowerCase()}`, application: codici[i] },
      version,
      at: new Date().toISOString(),
    });
  await push(0, "2.0.0");
  const change = `CHG-${rnd}`.toUpperCase();

  await login(page, "rilasci");
  await page.goto(`/e/${key}?scheda=produzione`);
  await page.getByTestId("vai-pianifica").click();
  const form = page.getByTestId("pianifica-rilascio");
  // È già spuntata solo quella con una versione pronta.
  const cassa = form.getByRole("checkbox", { name: `Esce: ${nomi[0]}` });
  const magazzino = form.getByRole("checkbox", { name: `Esce: ${nomi[1]}` });
  await expect(cassa).toBeChecked();
  await expect(magazzino).not.toBeChecked();
  await expect(form.getByLabel(`Versione di ${nomi[0]}`)).toHaveValue("2.0.0");
  await magazzino.check();
  await expect(form.getByTestId("conto-asset")).toContainText(`Manca la versione di ${nomi[1]}`);
  await form.getByLabel(`Versione di ${nomi[1]}`).fill("3.1.0");
  await expect(form.getByTestId("conto-asset")).toContainText("Escono 2 componenti, uno resta fuori.");
  await expect(form.getByTestId("conferma-asset")).toBeDisabled(); // manca il change
  // Un change di un altro sistema: si passa dalla scelta fra i change di Regia al numero.
  await form.getByRole("button", { name: "Il change è in un altro sistema? Scrivi il suo numero" }).click();
  await form.getByLabel("Numero del change nell'altro sistema").fill(change);
  await form.getByLabel("Data prevista").fill("2027-02-10");
  await form.getByTestId("conferma-asset").click();

  // Nel pannello è un rilascio solo, aperto: uno pronto, uno atteso, uno fuori di proposito.
  await expect(page).toHaveURL(/\/releases\?rilascio=/);
  const rilascio = page.getByTestId("rilascio").filter({ hasText: change });
  await expect(rilascio).toHaveCount(1);
  await expect(rilascio).toContainText("pronti 1 su 2");
  await expect(rilascio.getByTestId("atteso")).toContainText(nomi[1]!);
  await expect(rilascio.getByTestId("restano-fuori")).toContainText(nomi[2]!);

  // La data si sposta una volta sola per tutte.
  await rilascio.getByTestId("modifica-rilascio").click();
  await expect(form.getByRole("checkbox", { name: `Esce: ${nomi[0]}` })).toBeDisabled(); // già arrivata
  await form.getByLabel("Data prevista").fill("2027-02-17");
  await form.getByTestId("conferma-asset").click();
  await expect(rilascio).toContainText("Previsto per il 17 febbraio");

  // La pipeline manda l'altra versione, senza dire il change: non manca più.
  await push(1, "3.1.0");
  await page.reload();
  await expect(rilascio).toContainText("2 componenti");
  await expect(rilascio.getByTestId("atteso")).toHaveCount(0);
  await admin.req.dispose();
});
