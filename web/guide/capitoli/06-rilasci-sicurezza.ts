// Capitolo 6, prima parte: una vulnerabilità critica sul servizio dei bonifici istantanei, dalla
// scansione della pipeline alla correzione, e un'eccezione per quella che non si può correggere.
// I dati li prepara lo script fuori ripresa, via API, come farebbe la pipeline (token locale, mai scritto).
import { expect, request } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { call, PASSWORD } from "../../e2e/fixtures";

const BASE = process.env.E2E_URL || `http://e2e.localhost:${process.env.E2E_PORT || 8149}`;

const F: Film = {
  id: "06-rilasci-sicurezza",
  chapter: 6,
  title: { en: "Releases and security: from a critical finding to the fix", it: "Rilasci e sicurezza: dalla vulnerabilità critica alla correzione" },
  intro: {
    en: "The mobile app 3.2.0 adds instant transfers. Its payments API has a critical vulnerability: who takes it on, what it blocks, what to do when there is no fix.",
    it: "L'app mobile 3.2.0 porta i bonifici istantanei. L'API dei pagamenti ha una vulnerabilità critica: chi la prende in carico, che cosa blocca, che fare quando non c'è correzione.",
  },
  points: {
    en: ["The pipeline reports; Regia turns it into work with a deadline", "Take it on and assign it to a team", "Why it blocks the release", "An exception for what cannot be fixed, with approvers", "The fix arrives and the vulnerability closes"],
    it: ["La pipeline segnala, Regia la trasforma in lavoro con una scadenza", "Prenderla in carico e assegnarla a un team", "Perché blocca il rilascio", "Un'eccezione per ciò che non si corregge, con chi approva", "Arriva la correzione e la vulnerabilità si chiude"],
  },
  next: { en: "Next: the release, pipeline adherence and delivery metrics.", it: "Poi: il rilascio, l'aderenza delle pipeline e le metriche di consegna." },
};

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const page = s.page;
  page.setDefaultTimeout(15_000);
  const digits = String(Date.now()).slice(-4);
  const cveCrit = `CVE-2026-4${digits}`;
  const cveHigh = `CVE-2026-5${digits}`;
  const appName = t("Instant payments API", "API pagamenti istantanei");
  const code = t("PAYIST-EN", "PAYIST-IT");

  // --- Dati, fuori ripresa. Il nome del servizio è quello vero; se esiste già (ripresa precedente) si aggiunge un numero.
  const adminReq = page.request;
  await s.login("admin", "/");
  const svc = t("instant-payments-api", "api-pagamenti-istantanei");
  await call(adminReq, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${appName};critica;si;personali;Payments;\n`,
  });
  const { token } = await call<{ token: string }>(adminReq, "POST", "/api/v1/me/tokens", { name: `Pipeline ${svc}`, scopes: ["devsecops.write", "devsecops.gate"] });
  const ci = await request.newContext({ baseURL: BASE, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `payments/${svc}`, application: code };
  const send = (path: string, body: object) => call(ci, "POST", `/api/v1/devsecops/${path}`, { format: "regia.devsecops/v1", ...body });
  const critical = {
    vulnerability: {
      id: cveCrit, severity: "Critical", description: t("jsonwebtoken accepts forged tokens signed with a weak algorithm.", "jsonwebtoken accetta token falsificati firmati con un algoritmo debole."),
      fix: { versions: ["9.0.3"], state: "fixed" }, knownExploited: [{ cve: cveCrit }], epss: [{ cve: cveCrit, epss: 0.82, percentile: 0.98, date: new Date().toISOString().slice(0, 10) }],
    },
    artifact: { name: "jsonwebtoken", version: "9.0.2", type: "npm", purl: "pkg:npm/jsonwebtoken@9.0.2" },
  };
  const high = {
    vulnerability: { id: cveHigh, severity: "High", description: t("Buffer over-read in the TLS library of the base image.", "Lettura oltre il buffer nella libreria TLS dell'immagine di base."), fix: { versions: [], state: "not-fixed" } },
    artifact: { name: "libssl3", version: "3.0.13", type: "deb", purl: "pkg:deb/debian/libssl3@3.0.13" },
  };
  const at = new Date().toISOString();
  await send("releases", { service, version: "1.4.0", environment: "prod", at });
  await send("vuln-reports", { service, version: "1.4.0", scanner: "grype", scanned_at: at, report: { matches: [critical, high] } });
  const gate = await ci.post("/api/v1/devsecops/gate", { data: { format: "regia.devsecops/v1", application: code, service: svc, environment: "prod", version: "1.4.0" } });
  expect(gate.status(), "il gate blocca").toBe(409);
  const apps = await call<{ items: { code: string; key: string }[] }>(adminReq, "GET", "/api/v1/architecture/applications");
  const appKey = apps.items.find((a) => a.code === code)!.key;
  // Un giro precedente può aver lasciato eccezioni su questa applicazione: si ritirano, per ripartire puliti.
  const olds = await call<{ items: { id: string; application_key: string; status: string }[] }>(adminReq, "GET", "/api/v1/devsecops/vuln/exceptions");
  for (const e of olds.items.filter((x) => x.application_key === appKey && (x.status === "pending" || x.status === "approved"))) {
    await call(adminReq, "POST", `/api/v1/devsecops/vuln/exceptions/${e.id}/revoke`, { comment: "" });
  }

  await s.login("sicurezza", "/devsecops/vulnerabilita");
  await opening(s, F);

  const row = (cve: string) => page.locator("li").filter({ has: page.getByRole("button", { name: new RegExp(cve) }) });
  const openRow = (cve: string) => s.click(row(cve).getByRole("button", { name: new RegExp(cve) }).first());

  await s.step({ en: "Giulia Sala, from security, opens Vulnerabilities. The pipeline has just scanned the payments API.", it: "Giulia Sala, della sicurezza, apre Vulnerabilità. La pipeline ha appena analizzato l'API dei pagamenti." }, async () => {
    await s.spot(page.getByRole("heading", { level: 1 }));
  });
  await s.step({ en: "She looks for the service: Regia received two findings from the scan, nobody typed them in.", it: "Cerca il servizio: Regia ha ricevuto dalla scansione due ritrovamenti, nessuno li ha digitati." }, async () => {
    await s.type(page.getByLabel(t("Search", "Cerca"), { exact: true }), svc);
    await expect(row(cveCrit)).toBeVisible();
  });
  await s.step({ en: "The dashboard counts what is open, due soon and exploited for real, with the deadline each one has.", it: "Il cruscotto conta ciò che è aperto, in scadenza e sfruttato davvero, con la scadenza di ciascuna." }, async () => {
    await s.scroll(-600);
    await s.spot(page.getByRole("region", { name: t("At a glance", "In sintesi") }));
  });
  await s.step({ en: "The critical one has a fix, 9.0.3, and is exploited in real attacks. The deadline comes from the SLA policy.", it: "La critica ha una correzione, la 9.0.3, ed è sfruttata in attacchi reali. La scadenza viene dalla politica di SLA." }, async () => {
    await openRow(cveCrit);
    await s.spot(row(cveCrit));
  });

  const detail = row(cveCrit);
  await s.step({ en: "She takes it on: from now on it is hers, and the history records who and when.", it: "La prende in carico: da ora è sua, e la storia registra chi e quando." }, async () => {
    await s.click(detail.getByRole("button", { name: t("Take on", "Prendi in carico"), exact: true }));
  });
  await s.step({ en: "Then she assigns it to the Payments team and to Anna Moretti, who will make the upgrade.", it: "Poi la assegna al team Payments e ad Anna Moretti, che farà l'aggiornamento." }, async () => {
    await s.click(detail.getByRole("button", { name: /^(Assign|Assegna)/ }));
    const dlg = page.getByRole("dialog");
    const combos = dlg.getByRole("combobox");
    await s.click(combos.nth(0));
    await s.click(page.getByRole("option", { name: "Payments", exact: true }));
    await s.click(combos.nth(1));
    await s.click(page.getByRole("option", { name: "Anna Moretti", exact: true }));
    await s.click(dlg.getByRole("button", { name: t("Assign", "Assegna"), exact: true }));
    await expect(dlg).toHaveCount(0);
  });

  await s.step({ en: "Why it blocks: the production gate refuses a critical with a fix. The pipeline asked and was told no.", it: "Perché blocca: il gate della produzione rifiuta una critica con correzione. La pipeline ha chiesto e le è stato detto di no." }, async () => {
    await page.goto(`/e/${appKey}?scheda=gate`);
    await s.settle();
    const reason = page.getByText(new RegExp(`${svc} 1\\.4\\.0`)).last();
    await reason.scrollIntoViewIfNeeded();
    await s.spot(reason);
  });

  // --- Eccezione per quella senza correzione
  await s.step({ en: "The second finding has no fix at all. Waiting is not a plan: it needs a documented exception.", it: "La seconda non ha nessuna correzione. Aspettare non è un piano: serve un'eccezione documentata." }, async () => {
    await page.goto(`/devsecops/vulnerabilita?q=${svc}`);
    await s.settle();
    await openRow(cveHigh);
    await s.spot(row(cveHigh));
  });
  await s.step({ en: "She requests the exception with the reason and an end date: it is never open-ended.", it: "Chiede l'eccezione con il motivo e una data di fine: non è mai senza scadenza." }, async () => {
    await s.click(row(cveHigh).getByRole("button", { name: t("Request exception", "Chiedi eccezione"), exact: true }));
    const dlg = page.getByRole("dialog");
    const reason = dlg.getByLabel(t("Reason", "Motivazione"));
    await s.click(reason);
    await reason.fill(t(`${cveHigh}: no fixed version of the TLS library exists yet. Transfers go through the gateway, which does not expose it.`, `${cveHigh}: non esiste ancora una versione corretta della libreria TLS. I bonifici passano dal gateway, che non la espone.`));
    const until = dlg.getByLabel(t("Valid until", "Valida fino al"));
    await s.click(until);
    await until.fill(new Date(Date.now() + 45 * 86_400_000).toISOString().slice(0, 10));
    await s.click(dlg.getByRole("button", { name: t("Request approval", "Chiedi l'approvazione"), exact: true }));
    await expect(dlg).toHaveCount(0);
  });
  const exc = await call<{ items: { key: string; waiting: string[] }[] }>(adminReq, "GET", `/api/v1/devsecops/vuln/exceptions?status=pending`);
  const excKey = exc.items.find((e) => (e as any).application_key === appKey)?.key ?? exc.items[0].key;
  await s.step({ en: "In Decisions the request waits for its approvers: here, the architect first and then the risk manager.", it: "In Decisioni la richiesta aspetta chi deve approvarla: qui prima l'architetto, poi la responsabile dei rischi." }, async () => {
    await s.click(page.getByRole("tab", { name: t("Decisions", "Decisioni"), exact: true }));
    const r = page.getByText(excKey, { exact: true }).first().locator("xpath=..");
    await r.scrollIntoViewIfNeeded();
    await s.spot(r);
  });
  await s.step({ en: "Now as Elena Conti, the architect: the request is in her To do. She approves.", it: "Ora come Elena Conti, l'architetto: la richiesta è nei suoi Da fare. Approva." }, async () => {
    await s.login("arch", "/da-fare");
    const card = page.locator("li, article, section").filter({ hasText: excKey }).last();
    await card.scrollIntoViewIfNeeded();
    await s.click(card.getByRole("button", { name: t("Approve", "Approva"), exact: true }).first());
    await s.type(card.getByLabel(/^(Note|Nota)/), t("Fine: the gateway does not expose the library. Review at expiry.", "Va bene: il gateway non espone la libreria. Da rivedere alla scadenza."));
    await s.click(card.getByRole("button", { name: t("Send", "Invia"), exact: true }));
  });
  await s.step({ en: "The risk manager signs next. Once both have, the exception is in force until the end date.", it: "Firma poi la responsabile dei rischi. Quando hanno firmato entrambi, l'eccezione è in vigore fino alla data di fine." }, async () => {
    const fed = { req: await request.newContext({ baseURL: BASE }) };
    expect((await fed.req.post("/api/v1/auth/login", { data: { email: "rischi@demo.test", password: PASSWORD } })).ok()).toBeTruthy();
    const inbox = await call<{ items: { element_key: string; step_id: string }[] }>(fed.req, "GET", "/api/v1/approvals/inbox");
    const mine = inbox.items.find((i) => i.element_key === appKey);
    expect(mine, "passo della responsabile dei rischi").toBeTruthy();
    await call(fed.req, "POST", `/api/v1/approvals/steps/${mine!.step_id}/decision`, { decision: "approved" });
    await fed.req.dispose();
    await s.login("sicurezza", `/devsecops/vulnerabilita?q=${svc}&vista=eccezioni`);
    const r = page.getByText(excKey, { exact: true }).first().locator("xpath=..");
    await r.scrollIntoViewIfNeeded();
    await s.spot(r);
  });

  // --- La correzione arriva
  await s.step({ en: "Anna ships the upgrade. The pipeline reports the new version and a new scan, without the critical.", it: "Anna rilascia l'aggiornamento. La pipeline manda la nuova versione e una nuova scansione, senza la critica." }, async () => {
    await send("releases", { service, version: "1.4.1", environment: "prod", at: new Date().toISOString() });
    await send("vuln-reports", { service, version: "1.4.1", scanner: "grype", scanned_at: new Date().toISOString(), report: { matches: [high] } });
    await page.goto(`/devsecops/vulnerabilita?q=${svc}`);
    await s.settle();
  });
  await s.step({ en: "The critical is no longer in the list to fix: Regia closed it by itself, because the scan no longer finds it.", it: "La critica non è più tra quelle da correggere: Regia l'ha chiusa da sola, perché la scansione non la trova più." }, async () => {
    await s.click(page.getByRole("button", { name: t("Closed and resolved", "Chiuse e risolte"), exact: true }));
    const search = page.getByLabel(t("Search", "Cerca"), { exact: true });
    await s.click(search);
    await search.fill(cveCrit);
    await expect(row(cveCrit)).toBeVisible();
    await s.scroll(250);
    await s.spot(row(cveCrit));
  });
  await s.step({ en: "Deadlines and who approves exceptions are this organisation's own: you change them in Configuration.", it: "Scadenze e chi approva le eccezioni sono quelle di questa organizzazione: si cambiano in Configurazione." }, async () => {
    await page.goto("/configurazione/vulnerabilita");
    await s.settle();
    await s.spot(page.getByRole("heading", { level: 1 }));
  });
  await ci.dispose();
});
