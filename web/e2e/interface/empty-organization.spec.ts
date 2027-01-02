// Un'organizzazione appena nata: le pagine dicono come cominciare e non mostrano filtri, contatori a zero o
// tabelle con la sola intestazione.
import { expect, test, type Page } from "@playwright/test";
import { createTenant, login, networkStalled, uniq } from "../fixtures";

type Control = Parameters<Page["getByRole"]>[0];
const ABSENT: [path: string, present: string | RegExp, absent: [Control, string | RegExp][]][] = [
  [
    "/projects",
    "Nessun progetto",
    [
      ["checkbox", "Solo gialli e rossi"],
      ["searchbox", /Cerca per chiave/],
    ],
  ],
  [
    "/dashboard",
    "Ancora nessuna richiesta",
    [
      ["combobox", "Motivazione principale"],
      ["heading", "Richieste per fase"],
    ],
  ],
  ["/control-room", "Nessuna richiesta in graduatoria.", [["button", /^Simula/]]],
  ["/roadmap", "Nessuna richiesta da mostrare.", [["button", "Trimestri"]]],
  ["/monitoring", /niente da guardare oggi/, [["heading", "Progetti fuori tolleranza"]]],
  ["/risks", /Nessun incidente aperto/, [["region", "Heatmap"]]],
  [
    "/risks?tab=risks",
    "Nessun rischio aperto",
    [
      ["combobox", "Trattamento"],
      ["link", "Esporta CSV"],
    ],
  ],
  ["/risks?tab=incidents", "Nessun incidente aperto.", [["checkbox", "solo gravi o significativi"]]],
  ["/deadlines", "Nessuna scadenza", [["search", /./]]],
  ["/approvals", /nessuna approvazione ti aspetta/, [["table", /.*/]]],
  ["/approvals/stalled", "Nessuna approvazione aperta negli iter che amministri.", [["table", /.*/]]],
  ["/devsecops/posture", "Registra un'applicazione", [["combobox", "Applicazioni"]]],
  ["/devsecops/reach", "Registra un'applicazione", [["combobox", "Applicazioni"]]],
  ["/devsecops/vulnerabilities", /Nessuna vulnerabilità aperta/, [["combobox", "Origine"]]],
  ["/devsecops/metrics", /Le metriche non sono ancora state calcolate/, [["combobox", "Confronta per"]]],
  ["/portal/programs", "Ancora nessuna richiesta o progetto.", [["checkbox", /Solo quelli che seguo/]]],
];

test("organizzazione vuota: niente filtri, contatori o tabelle senza dati", async ({ page }) => {
  test.setTimeout(240_000);
  await login(page, "admin");
  const slug = uniq("vuota")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-");
  await createTenant(page.request, slug, slug);
  await login(page, "admin", slug);
  for (const [path, present, absent] of ABSENT) {
    await page.goto(path);
    const main = page.getByRole("main");
    await expect.soft(main.getByText(present).first(), `${path}: che cosa si legge`).toBeVisible();
    await networkStalled(page, 2000);
    for (const [role, name] of absent)
      await expect.soft(main.getByRole(role, { name }), `${path}: ${role} ${name}`).toHaveCount(0);
  }
});
