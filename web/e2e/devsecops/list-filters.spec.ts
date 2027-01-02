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

test("Vulnerabilità: un elenco vuoto per l'origine scelta dice quante ce ne sono altrove e le apre", async ({
  page,
}) => {
  await login(page, "admin", "esempio");
  await page.route(/\/api\/v1\/devsecops\/vuln\/items\?/, (route) => {
    const narrowed = new URL(route.request().url()).searchParams.get("origin") === "internal";
    const count = narrowed ? 0 : 7;
    return route.fulfill({ json: { items: [], total: count, distinct: count } });
  });
  await page.goto("/devsecops/vulnerabilities?view=list&source=internal");
  const empty = page.getByTestId("vulnerabilita-vuote");
  await expect(empty).toContainText("7");
  await empty.getByRole("button", { name: "Guarda tutte le origini e tutti gli ambienti" }).click();
  await expect(page).toHaveURL(/source=all/);
  await expect(empty).toHaveCount(0);
});

test("Eccezioni e dichiarazioni: uno stato senza righe non dice che non ce ne sono mai state", async ({ page }) => {
  await login(page, "admin", "esempio");
  await json(page, /\/api\/v1\/devsecops\/vuln\/exceptions\?/, { items: [], page: { total: 0 } });
  await json(page, /\/api\/v1\/devsecops\/vuln\/statements\?/, { items: [], page: { total: 0 } });
  await page.goto("/devsecops/vulnerabilities?view=exceptions");
  // Le dichiarazioni partono da quelle in vigore.
  await expect(page.getByText("Nessuna dichiarazione in questo stato.")).toBeVisible();
  await scegli(page.getByRole("combobox", { name: /Stato delle eccezioni/ }), { value: "rejected" });
  await expect(page.getByText("Nessuna eccezione in questo stato.")).toBeVisible();
});

test("Eccezioni: il rischio da collegare si trova anche oltre i cento più recenti", async ({ page }) => {
  await login(page, "admin", "esempio");
  await json(page, /\/api\/v1\/devsecops\/vuln\/exceptions\?/, {
    items: [
      {
        id: "e1",
        key: "EV-1",
        application_id: "a1",
        application_key: "ARC-1",
        application: "Magazzino",
        reason: "In attesa del fornitore",
        compensating: "",
        until: "2027-03-01",
        days_left: 58,
        status: "pending",
        risk_score: 0,
        risk_key: null,
        risk_title: null,
        findings: 1,
        worst: "high",
        requested_by: "Admin Demo",
        requested_at: "2026-12-30T10:00:00Z",
        decided_at: null,
        waiting: [],
      },
    ],
    page: { total: 1 },
  });
  await page.route(/\/api\/v1\/devsecops\/vuln\/risks/, (route) => {
    const text = new URL(route.request().url()).searchParams.get("q");
    const recent = Array.from({ length: 100 }, (_, i) => ({
      id: `r${i}`,
      key: `RIS-${900 - i}`,
      name: `Recente ${i}`,
    }));
    const old = [{ id: "old", key: "RIS-3", name: "Credenziali senza secondo fattore" }];
    return route.fulfill({ json: { items: text === "credenziali" ? old : text ? [] : recent } });
  });
  await page.goto("/devsecops/vulnerabilities?view=exceptions");
  await page.getByRole("button", { name: "collega", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("searchbox", { name: "Cerca un rischio per chiave o titolo" }).fill("credenziali");
  const menu = dialog.getByRole("combobox", { name: "Rischio del registro" });
  await scegli(menu, { value: "RIS-3" });
  await expect(menu).toContainText("RIS-3");
  // La scelta resta anche cercando altro.
  await dialog.getByRole("searchbox", { name: "Cerca un rischio per chiave o titolo" }).fill("zzz");
  await expect(dialog.getByText("Nessun rischio con questo testo.")).toBeVisible();
  await expect(menu).toContainText("RIS-3");
});

test("Rilasci: se l'indirizzo cambia, i campi seguono l'elenco e non tengono il testo di prima", async ({ page }) => {
  await login(page, "admin", "esempio");
  await page.goto("/releases?list=true&change=CHG-1");
  const change = page.getByRole("region", { name: "Elenco dei rilasci" }).getByLabel("Change o richiesta");
  await expect(change).toHaveValue("CHG-1");
  // Come un collegamento premuto da un'altra parte della pagina: l'elenco resta aperto, cambia solo l'indirizzo.
  await page.evaluate(() => window.history.pushState({}, "", "/releases?list=true"));
  await expect(change).toHaveValue("");
  await page.goBack();
  await expect(change).toHaveValue("CHG-1");
});

test("Cruscotto: un'origine senza installazioni dice che è il filtro, non che manca il collegamento", async ({
  page,
}) => {
  await login(page, "admin", "esempio");
  await page.route(/\/api\/v1\/devsecops\/dashboard\?/, async (route) => {
    const body = (await (await route.fetch()).json()) as object;
    const narrowed = route.request().url().includes("origin=third_party");
    await route.fulfill({ json: narrowed ? { ...body, installs: [] } : body });
  });
  await page.goto("/devsecops/dashboard");
  const panel = page.getByTestId("pannello-cruscotto");
  await expect(panel.getByTestId("numeri")).toBeVisible();
  await scegli(panel.getByTestId("filtro-origine").getByRole("combobox"), { value: "third_party" });
  await expect(panel.getByText("Nessuna installazione con questi filtri.")).toBeVisible();
  await expect(panel.getByRole("link", { name: /Come si collega/ })).toHaveCount(0);
});
