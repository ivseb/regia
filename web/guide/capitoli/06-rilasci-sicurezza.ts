// Capitolo 6, prima parte: una vulnerabilità critica sul servizio dei bonifici istantanei, da «Da decidere» e dal
// Cruscotto fino alla correzione installata, e un'eccezione per quella che non si può correggere.
// I dati li prepara lo script fuori ripresa, via API, come farebbe la pipeline (token locale, mai scritto).
import { expect, request, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { call, PASSWORD } from "../../e2e/fixtures";

const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;

const F: Film = {
  id: "06-rilasci-sicurezza",
  chapter: 6,
  title: {
    en: "Releases and security: from a critical finding to the fix",
    it: "Rilasci e sicurezza: dalla vulnerabilità critica alla correzione",
  },
  intro: {
    en: "The mobile app 3.2.0 adds instant transfers. Their payments API has a critical vulnerability: who takes it on, what it blocks, what to do when there is no fix.",
    it: "L'app mobile 3.2.0 porta i bonifici istantanei. L'API dei pagamenti ha una vulnerabilità critica: chi la prende in carico, che cosa blocca, che fare quando non c'è correzione.",
  },
  points: {
    en: [
      "What needs a decision, and the dashboard of what is running",
      "Take the vulnerability on and assign it",
      "Why it blocks the release",
      "An exception for what cannot be fixed, with approvers",
      "The fix, from the branch to production",
    ],
    it: [
      "Che cosa chiede una decisione, e il cruscotto di ciò che gira",
      "Prendere in carico la vulnerabilità e assegnarla",
      "Perché blocca il rilascio",
      "Un'eccezione per ciò che non si corregge, con chi approva",
      "La correzione, dal ramo alla produzione",
    ],
  },
  next: {
    en: "Next: the release, its certification and the delivery metrics.",
    it: "Poi: il rilascio, la sua certificazione e le metriche di consegna.",
  },
};

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const page = s.page;
  page.setDefaultTimeout(15_000);
  const digits = String(Date.now()).slice(-4);
  const cveCrit = `CVE-2026-4${digits}`;
  const cveHigh = `CVE-2026-5${digits}`;
  const appName = t("Instant payments API", "API pagamenti istantanei");

  // --- Dati, fuori ripresa. I servizi di una ripresa precedente (o dell'altra lingua) si archiviano, così il cruscotto
  // ne conta uno solo; se il nome è già usato, il servizio e il codice dell'applicazione prendono un numero.
  const adminReq = page.request;
  await s.login("admin", "/");
  const conf = await call<{ services: { id: string; name: string }[] }>(adminReq, "GET", "/api/v1/devsecops/config");
  const prima = conf.services.filter((x) => /^(instant-payments-api|api-pagamenti-istantanei)(-\d+)?$/.test(x.name));
  for (const x of prima)
    await call(adminReq, "PATCH", `/api/v1/devsecops/services/${x.id}`, {
      archived: true,
      note: "Ripresa della guida",
    });
  const nome = t("instant-payments-api", "api-pagamenti-istantanei");
  const usati = prima.filter((x) => x.name.startsWith(nome)).length;
  const svc = usati ? `${nome}-${usati + 1}` : nome;
  const code = t("PAYIST-EN", "PAYIST-IT") + (usati ? String(usati + 1) : "");
  await call(adminReq, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${appName};critica;si;personali;Payments;\n`,
  });
  const { token } = await call<{ token: string }>(adminReq, "POST", "/api/v1/me/tokens", {
    name: `Pipeline ${svc}`,
    scopes: ["devsecops.write", "devsecops.gate"],
  });
  const ci = await request.newContext({ baseURL: BASE, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `payments/${svc}`, provider: "github", application: code };
  const send = (path: string, body: object) =>
    call(ci, "POST", `/api/v1/devsecops/${path}`, { format: "regia.devsecops/v1", ...body });
  const critical = {
    vulnerability: {
      id: cveCrit,
      severity: "Critical",
      description: t(
        "jsonwebtoken accepts forged tokens signed with a weak algorithm.",
        "jsonwebtoken accetta token falsificati firmati con un algoritmo debole.",
      ),
      fix: { versions: ["9.0.3"], state: "fixed" },
      knownExploited: [{ cve: cveCrit }],
      epss: [{ cve: cveCrit, epss: 0.82, percentile: 0.98, date: new Date().toISOString().slice(0, 10) }],
    },
    artifact: { name: "jsonwebtoken", version: "9.0.2", type: "npm", purl: "pkg:npm/jsonwebtoken@9.0.2" },
  };
  const high = {
    vulnerability: {
      id: cveHigh,
      severity: "High",
      description: t(
        "Buffer over-read in the TLS library of the base image.",
        "Lettura oltre il buffer nella libreria TLS dell'immagine di base.",
      ),
      fix: { versions: [], state: "not-fixed" },
    },
    artifact: { name: "libssl3", version: "3.0.13", type: "deb", purl: "pkg:deb/debian/libssl3@3.0.13" },
  };
  const fa = (ore: number) => new Date(Date.now() - ore * 3_600_000).toISOString();
  const commit = (c: string) => (c + digits).repeat(8);
  const change = (n: number) => `CHG00${t("5", "6")}${digits}${n}`;
  const checks = [
    ["test", t("Tests", "Prove")],
    ["quality", t("Quality", "Qualità")],
    ["secrets", t("Security", "Sicurezza")],
    ["cves", t("Security", "Sicurezza")],
  ].map(([name, stage]) => ({ name, stage, mode: "block", outcome: "passed" }));
  const giro = (c: string, ref: string, at: string, altro = {}) =>
    send("check-runs", {
      service,
      commit: commit(c),
      ref,
      run_id: `${svc}-${c}-${digits}`,
      verdict: "passed",
      at,
      checks,
      ...altro,
    });
  const scan = (version: string, at: string, matches: object[], altro = {}) =>
    send("vuln-reports", { service, version, scanner: "grype", scanned_at: at, report: { matches }, ...altro });
  const main = (c: string, at: string) => ({
    ref: "main",
    kind: "branch",
    default: true,
    state: "open",
    origin: "person",
    ahead: 0,
    behind: 0,
    commit: commit(c),
    at,
  });
  const FIX = "fix/jsonwebtoken-9.0.3";
  // Dodici giorni fa la 1.4.0 esce pulita; l'analisi di stanotte trova due vulnerabilità pubblicate dopo.
  const uscita = 12 * 24;
  await giro("a", "main", fa(uscita + 1));
  await send("releases", {
    service,
    version: "1.4.0",
    commit: commit("a"),
    environment: "prod",
    at: fa(uscita),
    change_number: change(1),
    requested_by: "Paolo Riva",
    approved_by: "Irene Fabbri",
    approved_at: fa(uscita + 1),
    checks,
  });
  const purl = (x: { artifact: { purl: string } }) => x.artifact.purl;
  await send("sboms", {
    service,
    version: "1.4.0",
    document: {
      bomFormat: "CycloneDX",
      specVersion: "1.5",
      metadata: { component: { type: "application", "bom-ref": svc, name: svc, version: "1.4.0" } },
      components: [critical, high].map((x) => ({
        type: "library",
        "bom-ref": purl(x),
        name: x.artifact.name,
        version: x.artifact.version,
        purl: purl(x),
      })),
      dependencies: [{ ref: svc, dependsOn: [purl(critical), purl(high)] }],
    },
  });
  await scan("1.4.0", fa(uscita), []);
  await scan("1.4.0", fa(2), [critical, high]);
  await send("branches", { service, items: [main("a", fa(uscita + 1))] });
  const gate = await ci.post("/api/v1/devsecops/gate", {
    data: { format: "regia.devsecops/v1", application: code, service: svc, environment: "prod", version: "1.4.0" },
  });
  expect(gate.status(), "il gate blocca").toBe(409);
  const apps = await call<{ items: { code: string; key: string }[] }>(
    adminReq,
    "GET",
    "/api/v1/architecture/applications",
  );
  const appKey = apps.items.find((a) => a.code === code)!.key;

  await s.login("sicurezza", "/devsecops");
  await opening(s, F);

  /** Porta un elemento a metà schermo, così la didascalia non lo copre, e lo mette in evidenza. */
  const mostra = async (l: Locator) => {
    await l.evaluate((e) => e.scrollIntoView({ block: "center", behavior: "smooth" }));
    await s.pause(700);
    await s.spot(l);
  };
  const scheda = (en: string, it: string) =>
    page
      .locator("#contenuto")
      .getByRole("link", { name: t(en, it), exact: true })
      .first();
  const row = (cve: string) => page.locator("li").filter({ has: page.getByRole("button", { name: new RegExp(cve) }) });
  const openRow = (cve: string) =>
    s.click(
      row(cve)
        .getByRole("button", { name: new RegExp(cve) })
        .first(),
    );
  const inProd = page.getByTestId(`stato-${svc}-prod`);

  await s.step(
    {
      en: "Giulia Sala, from security, opens DevSecOps. «To decide» lists only what needs a decision.",
      it: "Giulia Sala, della sicurezza, apre DevSecOps. «Da decidere» elenca solo ciò che chiede una decisione.",
    },
    async () => {
      await mostra(page.getByTestId("decisione").filter({ hasText: svc }).first());
    },
  );
  await s.step(
    {
      en: "The Dashboard shows how everything in production is doing, compared with a week ago.",
      it: "Il Cruscotto dice come sta ciò che gira in produzione, a confronto con una settimana fa.",
    },
    async () => {
      await s.click(scheda("Dashboard", "Cruscotto"));
      await expect(page.getByTestId("andamento-critical")).toBeVisible();
      await s.spot(page.getByTestId("numeri"));
      await s.photo();
    },
  );
  await s.step(
    {
      en: "One click on a number keeps only the services behind it. Here is the payments API.",
      it: "Un clic su un numero lascia solo i servizi che lo fanno salire. Ecco l'API dei pagamenti.",
    },
    async () => {
      await s.click(page.getByTestId("numero-critiche"));
      await mostra(inProd);
    },
  );
  await s.step(
    {
      en: "Its page says what is running. Version 1.4.0 was clean at release: both vulnerabilities came out later.",
      it: "La sua pagina dice che cosa gira. La 1.4.0 era pulita al rilascio: le due vulnerabilità sono uscite dopo.",
    },
    async () => {
      await s.click(inProd.getByRole("link", { name: svc, exact: true }));
      await expect(page.getByTestId("percorso-applicazione")).toBeVisible();
      await s.spot(inProd);
    },
  );
  await s.step(
    {
      en: "Vulnerabilities has one row per thing to do: updating one library closes the critical one.",
      it: "Vulnerabilità ha una riga per ogni cosa da fare: aggiornare una libreria chiude la critica.",
    },
    async () => {
      await s.click(scheda("Vulnerabilities", "Vulnerabilità"));
      await mostra(page.getByTestId("intervento").filter({ hasText: svc }).first());
    },
  );
  await s.step(
    {
      en: "The full list, from the bottom of the page, has them one by one. She looks for the service.",
      it: "L'elenco completo, dal fondo della pagina, le ha una per una. Cerca il servizio.",
    },
    async () => {
      await s.click(
        page
          .getByTestId("vulnerabilita-altro")
          .getByRole("link", { name: t("Full list", "Elenco completo"), exact: true }),
      );
      await s.type(page.getByRole("searchbox", { name: t("Search", "Cerca"), exact: true }), svc);
      await expect(page.locator("#contenuto").getByText("pagamenti-gateway")).toHaveCount(0);
      await expect(row(cveCrit)).toBeVisible();
    },
  );
  await s.step(
    {
      en: "The critical one is used in real attacks. The deadline comes from the organisation's own rules.",
      it: "La critica è usata in attacchi reali. La scadenza viene dalle regole dell'organizzazione.",
    },
    async () => {
      await openRow(cveCrit);
      await mostra(row(cveCrit));
    },
  );

  const detail = row(cveCrit);
  await s.step(
    {
      en: "She takes it on: from now on it is hers, and the history records who and when.",
      it: "La prende in carico: da ora è sua, e la storia registra chi e quando.",
    },
    async () => {
      await s.click(detail.getByRole("button", { name: t("Take on", "Prendi in carico"), exact: true }));
    },
  );
  await s.step(
    {
      en: "Then she assigns it to the Payments team and to Anna Moretti, who will make the upgrade.",
      it: "Poi la assegna al team Payments e ad Anna Moretti, che farà l'aggiornamento.",
    },
    async () => {
      await s.click(detail.getByRole("button", { name: /^(Assign|Assegna)/ }));
      const dlg = page.getByRole("dialog");
      const combos = dlg.getByRole("combobox");
      await s.click(combos.nth(0));
      await s.click(page.getByRole("option", { name: "Payments", exact: true }));
      await s.click(combos.nth(1));
      await s.click(page.getByRole("option", { name: "Anna Moretti", exact: true }));
      await s.click(dlg.getByRole("button", { name: t("Assign", "Assegna"), exact: true }));
      await expect(dlg).toHaveCount(0);
    },
  );

  await s.step(
    {
      en: "Why it blocks: before a release the pipeline asks Regia. A critical with a fix gets a no.",
      it: "Perché blocca: prima di un rilascio la pipeline chiede a Regia. Con una critica correggibile la risposta è no.",
    },
    async () => {
      await page.goto(`/e/${appKey}?scheda=gate`);
      await s.settle();
      await mostra(page.getByText(new RegExp(`${svc} 1\\.4\\.0`)).last());
    },
  );

  // --- Eccezione per quella senza correzione
  await s.step(
    {
      en: "The second one has no fix at all. Waiting is not a plan: it needs a written decision.",
      it: "La seconda non ha nessuna correzione. Aspettare non è un piano: serve una decisione scritta.",
    },
    async () => {
      await page.goto(`/devsecops/vulnerabilita?q=${svc}`);
      await s.settle();
      await openRow(cveHigh);
      await mostra(row(cveHigh));
    },
  );
  await s.step(
    {
      en: "She requests the exception with the reason and an end date: it is never open-ended.",
      it: "Chiede l'eccezione con il motivo e una data di fine: non è mai senza scadenza.",
    },
    async () => {
      await s.click(
        row(cveHigh).getByRole("button", { name: t("Request exception", "Chiedi eccezione"), exact: true }),
      );
      const dlg = page.getByRole("dialog");
      const reason = dlg.getByLabel(t("Reason", "Motivazione"));
      await s.click(reason);
      await reason.fill(
        t(
          `${cveHigh}: no fixed version of the TLS library exists yet. Transfers go through the gateway, which does not expose it.`,
          `${cveHigh}: non esiste ancora una versione corretta della libreria TLS. I bonifici passano dal gateway, che non la espone.`,
        ),
      );
      const until = dlg.getByLabel(t("Valid until", "Valida fino al"));
      await s.click(until);
      await until.fill(new Date(Date.now() + 45 * 86_400_000).toISOString().slice(0, 10));
      await s.click(dlg.getByRole("button", { name: t("Request approval", "Chiedi l'approvazione"), exact: true }));
      await expect(dlg).toHaveCount(0);
    },
  );
  const exc = await call<{ items: { key: string; application_key: string }[] }>(
    adminReq,
    "GET",
    `/api/v1/devsecops/vuln/exceptions?status=pending`,
  );
  const excKey = exc.items.find((e) => e.application_key === appKey)!.key;
  const eccezione = () => page.getByText(excKey, { exact: true }).first().locator("xpath=..");
  await s.step(
    {
      en: "In «Decisions and exceptions» it waits for its approvers: the architect, then the risk manager.",
      it: "In «Decisioni ed eccezioni» aspetta chi deve approvarla: l'architetto, poi la responsabile dei rischi.",
    },
    async () => {
      await s.click(
        page
          .getByTestId("vulnerabilita-viste")
          .getByRole("button", { name: t("Decisions and exceptions", "Decisioni ed eccezioni"), exact: true }),
      );
      await mostra(eccezione());
    },
  );
  await s.step(
    {
      en: "Now as Elena Conti, the architect: the request is in her To do. She approves.",
      it: "Ora come Elena Conti, l'architetto: la richiesta è nei suoi Da fare. Approva.",
    },
    async () => {
      await s.login("arch", "/da-fare");
      const card = page.locator("li, article, section").filter({ hasText: excKey }).last();
      await card.scrollIntoViewIfNeeded();
      await s.click(card.getByRole("button", { name: t("Approve", "Approva"), exact: true }).first());
      await s.type(
        card.getByLabel(/^(Note|Nota)/),
        t(
          "Fine: the gateway does not expose the library. Review at expiry.",
          "Va bene: il gateway non espone la libreria. Da rivedere alla scadenza.",
        ),
      );
      const sendDecision = card.getByRole("button", { name: t("Send", "Invia"), exact: true });
      const decision = s.page.waitForResponse(
        (response) => response.url().endsWith("/decision") && response.request().method() === "POST",
      );
      await s.click(sendDecision);
      if (!(await decision).ok()) throw new Error("Decisione non registrata");
      await sendDecision.waitFor({ state: "hidden" });
    },
  );
  await s.step(
    {
      en: "The risk manager signs next. Once both have, the exception is in force until the end date.",
      it: "Firma poi la responsabile dei rischi. Quando hanno firmato entrambi, l'eccezione vale fino alla data di fine.",
    },
    async () => {
      const fed = await request.newContext({ baseURL: BASE });
      expect(
        (await fed.post("/api/v1/auth/login", { data: { email: "rischi@demo.test", password: PASSWORD } })).ok(),
      ).toBeTruthy();
      const inbox = await call<{ items: { element_key: string; step_id: string }[] }>(
        fed,
        "GET",
        "/api/v1/approvals/inbox",
      );
      const mine = inbox.items.find((i) => i.element_key === appKey);
      expect(mine, "passo della responsabile dei rischi").toBeTruthy();
      await call(fed, "POST", `/api/v1/approvals/steps/${mine!.step_id}/decision`, { decision: "approved" });
      await fed.dispose();
      await s.login("sicurezza", "/devsecops/vulnerabilita?vista=eccezioni");
      await mostra(eccezione());
    },
  );

  // --- La correzione arriva: prima nel suo ramo e in staging, poi in produzione
  await giro("b", FIX, fa(0.3), { target: "main", pull_request: 118 });
  await send("branches", {
    service,
    items: [
      main("a", fa(uscita + 1)),
      {
        ref: FIX,
        kind: "pull_request",
        number: 118,
        title: t("Update jsonwebtoken to 9.0.3", "Aggiorna jsonwebtoken alla 9.0.3"),
        target: "main",
        state: "open",
        origin: "person",
        environment: "staging",
        commit: commit("b"),
        ahead: 2,
        behind: 0,
        at: fa(0.4),
      },
    ],
  });
  await send("releases", {
    service,
    version: "1.4.1-rc.1",
    commit: commit("b"),
    environment: "staging",
    at: fa(0.2),
    checks,
  });
  await scan("1.4.1-rc.1", fa(0.1), [high], { branch: FIX });
  await s.step(
    {
      en: "Anna makes the upgrade in a branch. The application page says the branch closes one, and where it runs.",
      it: "Anna fa l'aggiornamento in un ramo. La pagina dell'applicazione dice che il ramo ne chiude una, e dove gira.",
    },
    async () => {
      await page.goto(`/devsecops/applicazioni/${appKey}`);
      await s.settle();
      await mostra(page.getByTestId(`ramo-${FIX}`));
    },
  );
  await s.step(
    {
      en: "The branch is merged and 1.4.1 goes to production: there, the critical one is gone.",
      it: "Il ramo si unisce e la 1.4.1 va in produzione: lì la critica non c'è più.",
    },
    async () => {
      const ora = new Date().toISOString();
      await giro("c", "main", fa(0.05));
      await send("branches", { service, complete: true, items: [main("c", fa(0.05))] });
      await send("releases", {
        service,
        version: "1.4.1",
        commit: commit("c"),
        environment: "prod",
        at: ora,
        change_number: change(2),
        requested_by: "Paolo Riva",
        approved_by: "Irene Fabbri",
        approved_at: fa(0.02),
        checks,
      });
      await scan("1.4.1", ora, [high]);
      await page.goto(`/devsecops/applicazioni/${appKey}`);
      await s.settle();
      await expect(inProd).toContainText("1.4.1");
      await s.spot(inProd);
    },
  );
  await s.step(
    {
      en: "Nobody had to close it: the new scan no longer finds it, so Regia closed it by itself.",
      it: "Nessuno l'ha dovuta chiudere: la nuova analisi non la trova più, quindi Regia l'ha chiusa da sola.",
    },
    async () => {
      await page.goto("/devsecops/vulnerabilita?vista=elenco");
      await s.settle();
      await s.click(page.getByRole("button", { name: t("Closed and resolved", "Chiuse e risolte"), exact: true }));
      await s.type(page.getByRole("searchbox", { name: t("Search", "Cerca"), exact: true }), cveCrit);
      await expect(row(cveCrit)).toBeVisible();
      await mostra(row(cveCrit));
    },
  );
  await s.step(
    {
      en: "Deadlines and who approves exceptions are this organisation's own: you change them in Configuration.",
      it: "Scadenze e chi approva le eccezioni sono quelle di questa organizzazione: si cambiano in Configurazione.",
    },
    async () => {
      await page.goto("/configurazione/vulnerabilita");
      await s.settle();
      await s.spot(page.getByRole("heading", { level: 1 }));
    },
  );
  await ci.dispose();
});
