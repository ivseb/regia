// Verifica per compiti, tema «Rilasci»: il release manager (rilasci@demo.test, ruolo di sistema
// «Release manager») parte da DevSecOps, apre «Rilasci», pianifica un rilascio con applicazione,
// richiesta e data, gli aggiunge a mano due elementi con il motivo e genera la certificazione del
// change, confermando dove la pagina chiede conferma.
import { test, expect } from "@playwright/test";
import {
  apiAs,
  call,
  login,
  mostraTutteDaFare,
  newRequest,
  scegli,
  uniq,
} from "../fixtures";

test("il release manager pianifica un rilascio, aggiunge due elementi e genera la certificazione", async ({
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
  const code = `RP${rnd}`.toUpperCase();
  const appName = `Portale rilasci ${rnd}`;
  await call(admin.req, "POST", "/api/v1/architecture/applications", {
    name: appName,
    code,
  });
  const title = uniq("Portale clienti B2B");
  const r = await newRequest(admin.req, title);
  const s1 = uniq("Login con SPID");
  const s2 = uniq("Esportazione degli ordini");
  const k1 = (
    await call<{ key: string }>(
      admin.req,
      "POST",
      "/api/v1/work/spaces/WEB/items",
      { type: "story", title: s1 },
    )
  ).key;
  const k2 = (
    await call<{ key: string }>(
      admin.req,
      "POST",
      "/api/v1/work/spaces/WEB/items",
      { type: "story", title: s2 },
    )
  ).key;
  await admin.req.dispose();

  await login(page, "rilasci");

  // Dalla voce «Rilasci» di Delivery ai rilasci, e da lì a tutti i rilasci: in testa, chi crea un rilascio e da dove.
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const voce = page
    .getByRole("navigation", { name: "Navigazione principale" })
    .getByRole("link", { name: "Rilasci", exact: true });
  await voce.click();
  await expect(page).toHaveURL(/\/rilasci$/);
  await expect(voce).toHaveAttribute("aria-current", "page");
  await expect(page.getByTestId("apri-pianifica")).toBeVisible();
  await page.getByTestId("tutti-i-rilasci").click();
  await expect(page.getByTestId("chi-crea-rilasci")).toContainText(
    "Dalla pipeline",
  );
  await expect(page.getByTestId("chi-crea-rilasci")).not.toContainText(
    "Non hai il ruolo",
  );

  // Pianifica un rilascio: versione, data, applicazione, richiesta.
  const version = `5.${Date.now() % 100000}.0`;
  await page.getByTestId("apri-pianifica").click();
  const form = page.getByTestId("pianifica-rilascio");
  await form.getByLabel("Nome o versione").fill(version);
  await form.getByLabel("Data prevista").fill("2027-01-15");
  await scegli(
    form.getByRole("combobox", { name: "Applicazione" }),
    new RegExp(code),
    { cerca: appName },
  );
  await scegli(
    form.getByRole("combobox", { name: "Richiesta collegata" }),
    new RegExp(r.key),
    { cerca: title },
  );
  await form.getByTestId("conferma-pianifica").click();

  // La pagina del rilascio pianificato, con il change uguale alla chiave della richiesta.
  await expect(page).toHaveURL(/\/rilasci\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(
    "(pianificato)",
  );
  await expect(page.getByTestId("rilascio-pianificato")).toBeVisible();

  // Due elementi aggiunti a mano, cercati per nome, con il motivo.
  await page.getByTestId("aggiungi-elementi").click();
  const add = page.getByTestId("form-aggiungi-elemento");
  for (const [key, name] of [
    [k1, s1],
    [k2, s2],
  ]) {
    await scegli(
      add.getByRole("combobox", { name: "Elemento" }),
      new RegExp(key),
      { cerca: name },
    );
    await add
      .getByLabel("Perché entra nel rilascio")
      .fill("Il commit non citava la chiave");
    await add.getByTestId("conferma-aggiungi").click();
    await expect(
      page.getByTestId("voce-rilascio").filter({ hasText: key }),
    ).toBeVisible();
  }
  const voci = page.getByTestId("voce-rilascio");
  await expect(voci).toHaveCount(2);
  await expect(voci.first().getByTestId("aggiunto-a-mano")).toContainText(
    "aggiunto a mano da Irene Fabbri",
  );

  // La certificazione del change: il pulsante è attivo per il release manager.
  await page.getByTestId("link-certificazione").click();
  await expect(page).toHaveURL(new RegExp(`/change/${r.key}/certificazione`));
  const main = page.locator("#contenuto");
  await expect(main.getByRole("link", { name: k1 }).first()).toBeVisible();
  await main.getByRole("button", { name: "Genera la certificazione" }).click();
  const conferma = page.getByTestId("conferma-certificazione");
  if (await conferma.isVisible())
    await conferma.getByRole("button", { name: "Genera lo stesso" }).click();
  await expect(
    main.getByText(/Versione 1, generata (il |l').* da Irene Fabbri\./),
  ).toBeVisible();

  // Nell'elenco il rilascio si trova filtrando per change.
  await page.goto(`/rilasci?change=${r.key}`);
  await expect(page.getByTestId("elenco-rilasci")).toContainText(version);
  await test.step("La richiesta misura la riduzione dei tempi e conserva la decisione dello sponsor", async () => {
    await login(page, "admin");
    await page.goto("/e/" + r.key + "?scheda=sintesi#benefici");
    const goal = page.getByTestId("benefici");
    await goal.getByRole("button", { name: "Definisci obiettivo" }).click();
    for (const [name, value] of Object.entries({
      metric: "Durata attesa",
      source: "Registro",
      unit: "giorni",
      baseline: "8",
      target: "3",
      start: "2023-02-01",
    })) {
      await goal.locator(`input[name=${name}]`).fill(value);
    }
    await goal.getByRole("button", { name: "Salva obiettivo" }).click();
    const first = goal.locator("section").first();
    await first.getByLabel("Valore rilevato").fill("2");
    await first.getByLabel("Riscontro e fonte").fill("Campione mensile");
    await first.getByRole("button", { name: "Registra risultato" }).click();
    await expect(first).toContainText("Obiettivo raggiunto");
    await first
      .getByLabel("Decisione dello sponsor")
      .fill("Confermare il processo");
    await first.getByRole("button", { name: "Registra decisione" }).click();
    await expect(first).toContainText("Confermare il processo");
  });
});
