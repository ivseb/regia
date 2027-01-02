// Filtri e ordinamenti degli elenchi di DevSecOps: si condividono con l'indirizzo, restano tornando indietro, contano
// tutto e, quando non trovano niente, dicono che è il filtro. Le risposte del server sono sintetiche dove servono
// elenchi lunghi o vuoti.
import { expect, test, type Page } from "@playwright/test";
import { login, scegli } from "../fixtures";

const json = (page: Page, url: string | RegExp, body: unknown) => page.route(url, (r) => r.fulfill({ json: body }));

test("Vulnerabilità: applicazione, gravità e ordine restano nell'indirizzo; «Azzera i filtri» non cambia l'origine", async ({
  page,
}) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/vulnerabilities?view=list&source=internal&severity=high&sort=age");
  const filters = page.getByRole("region", { name: "Filtri" });
  await expect(filters).toBeVisible();
  await page.reload();
  await expect(page).toHaveURL(/severity=high/);
  await expect(page).toHaveURL(/sort=age/);
  await page.goto("/devsecops/vulnerabilities?view=list&source=internal&q=zzz-nessuna-vulnerabilita");
  const empty = page.getByTestId("vulnerabilita-vuote");
  await expect(empty).toContainText("Nessuna vulnerabilità con questi filtri.");
  await filters.getByRole("button", { name: "Azzera i filtri" }).click();
  await expect(page).not.toHaveURL(/zzz-nessuna/);
  await expect(page).toHaveURL(/source=internal/);
});

test("Eccezioni: si filtrano anche le rinnovate", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/vulnerabilities?view=exceptions");
  const asked = page.waitForRequest((r) => r.url().includes("/vuln/exceptions?") && r.url().includes("status=renewed"));
  await scegli(page.getByRole("combobox", { name: /Stato delle eccezioni/ }), { value: "renewed" });
  await asked;
});

test("Interventi: un tipo senza righe dice che è il filtro", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.route("**/api/v1/devsecops/interventions*", async (route) => {
    const body = (await (await route.fetch()).json()) as { items: { kind: string }[] };
    await route.fulfill({ json: { ...body, items: body.items.filter((i) => i.kind !== "secret") } });
  });
  await page.goto("/devsecops/vulnerabilities?category=secret");
  await expect(page.getByTestId("interventi-riepilogo")).toContainText(
    "Nessuna vulnerabilità aperta con questi filtri.",
  );
});

test("Da decidere: «Esposizioni da gestire» apre proprio quelle contate", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops");
  const counter = page.getByTestId("presidio").getByRole("link", { name: /Esposizioni da gestire/ });
  // Finché il server non risponde al posto del numero c'è un trattino.
  await expect(counter.locator("b")).toHaveText(/^\d/);
  const count = await counter.locator("b").innerText();
  await counter.click();
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilities\?exposure=open/);
  const block = page.getByTestId("exposure");
  await expect(block.getByRole("button", { name: /Esposizioni da gestire/ })).toHaveAttribute("aria-expanded", "true");
  await expect(block.getByRole("button", { name: /Esposizioni da gestire/ })).toContainText(count);
  await expect(page.getByTestId("exposure-list")).toBeVisible();
});

test("Ambienti: la ricerca trova anche le applicazioni senza problemi", async ({ page }) => {
  await login(page, "admin", "esempio");
  const cell = (critical: number) => ({
    version: "1.0.0",
    at: "2026-12-01T10:00:00Z",
    analyzed: true,
    critical,
    high: 0,
    kev: 0,
  });
  const app = (n: number, critical: number) => ({
    id: `a${n}`,
    ref: `ARC-${n}`,
    title: critical ? `Con problemi ${n}` : `Tranquilla ${n}`,
    team_id: null,
    team: null,
    services: [{ id: `s${n}`, name: `servizio-${n}`, cells: { prod: cell(critical) }, published: null }],
  });
  await json(page, /\/api\/v1\/devsecops\/env-matrix/, {
    envs: [{ name: "prod", production: true }],
    apps: [...Array.from({ length: 30 }, (_, i) => app(i + 1, 1)), app(99, 0)],
    has_branches: false,
    no_data: [],
    temporary: [],
  });
  await page.goto("/devsecops/environments");
  await expect(page.getByTestId("mostra-quiete")).toBeVisible();
  const search = page.getByTestId("matrice-ambienti").getByRole("searchbox");
  await search.fill("Tranquilla 99");
  await expect(page.getByTestId("matrice-ambienti")).toContainText("Tranquilla 99");
  await search.fill("zzz");
  await expect(page.getByTestId("matrice-ambienti")).toContainText("Nessun risultato");
});

test("Indirizzi ed esposizione: i filtri restano tornando indietro", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/devsecops/environments?view=installations");
  const list = page.getByTestId("elenco-installazioni");
  await scegli(list.getByRole("combobox", { name: "Esposizione" }).first(), { value: "none" });
  await expect(page).toHaveURL(/exposure=none/);
  await list.getByRole("searchbox").fill("zzz-nessuna");
  await expect(page).toHaveURL(/q=zzz-nessuna/);
  await page.goto("/devsecops");
  await page.goBack();
  await expect(list.getByRole("searchbox")).toHaveValue("zzz-nessuna");
});

test("Rilasci: il numero è quello di tutti, e uscire dal campo Change non cambia pagina", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.route(/\/api\/v1\/devsecops\/releases\?/, async (route) => {
    const body = (await (await route.fetch()).json()) as object;
    await route.fulfill({ json: { ...body, total: 200, truncated: true } });
  });
  await page.goto("/releases?list=true&page=2");
  const list = page.getByRole("region", { name: "Elenco dei rilasci" });
  await expect(list).toContainText("200 rilasci");
  await list.getByLabel("Change o richiesta").focus();
  await list.getByLabel("Change o richiesta").blur();
  await expect(page).toHaveURL(/page=2/);
});

test("Collegamenti: un filtro che nasconde tutto non invita a rileggere i repository", async ({ page }) => {
  await login(page, "admin", "esempio");
  const repo = (id: string, status: string) => ({
    id,
    full_name: `prova/${id}`,
    html_url: "https://gitea.invalid/prova",
    description: "",
    status,
    role: "service",
    service_name: id,
    application: null,
    suggestion: null,
    archived: false,
    missing: false,
    last_error: null,
    last_synced_at: null,
  });
  const at = "2026-12-01T10:00:00Z";
  await json(page, /\/api\/v1\/devsecops\/gitea\/integrations$/, {
    items: [
      {
        id: "i1",
        name: "Prova",
        active: true,
        config: { base_url: "https://gitea.invalid" },
        has_token: true,
        has_webhook_secret: false,
        webhook_path: "",
        profile_name: null,
        profile_version: null,
        repos: { total: 2, confirmed: 0, suggested: 2, ignored: 0 },
        sync: {
          next_run_at: null,
          running: false,
          last_started_at: null,
          last_finished_at: null,
          last_status: null,
          last_error: null,
          rate_limit: null,
        },
        created_at: at,
        updated_at: at,
      },
    ],
    allow_private: true,
    dev: true,
    storing: true,
  });
  await json(page, /\/gitea\/integrations\/i1\/repositories$/, {
    items: [repo("alfa", "suggested"), repo("beta", "suggested")],
  });
  await page.goto("/settings/integrations/gitea?tab=repository&integration=i1");
  await page.getByRole("button", { name: "scegli tutte le proposte" }).click();
  await expect(page.getByRole("button", { name: "Conferma le proposte scelte (2)" })).toBeVisible();
  await page.getByRole("searchbox").first().fill("alfa");
  await expect(page.getByRole("button", { name: "Conferma le proposte scelte (1)" })).toBeVisible();
  await scegli(page.getByRole("combobox", { name: "Filtro" }), { value: "ignored" });
  await expect(page.getByText("Nessun risultato con questi filtri.")).toBeVisible();
  await expect(page.getByText("Usa «Scopri i repository»")).toHaveCount(0);
});

test("Test di sicurezza: tipo e stato nell'indirizzo, e la frase dice che è il filtro", async ({ page }) => {
  await login(page, "admin", "esempio");
  await json(page, /\/api\/v1\/security-tests\?.*stage=cancelled/, { items: [] });
  await page.goto("/security/test?kind=audit&stage=cancelled");
  await expect(page.getByText("Nessun test con questi filtri.")).toBeVisible();
});
