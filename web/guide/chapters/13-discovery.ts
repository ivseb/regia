import { expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { film, opening, type Film } from "../study";
import { call, createTenant, login } from "../../e2e/fixtures";
import { decideDiscovery } from "../../e2e/discoveryProcess";

const F: Film = {
  id: "13-discovery",
  chapter: 13,
  title: { it: "Discovery", en: "Discovery" },
  intro: {
    it: "Una raccolta di incontri, un documento, due richieste con decisioni indipendenti.",
    en: "One set of meetings, one document, two independent decisions.",
  },
  points: {
    it: ["Tieni ciò che serve dalle call", "Scrivi il documento con le fonti", "Segui ogni Demand fino al progetto"],
    en: [
      "Keep what matters from your calls",
      "Write the document with its sources",
      "Follow each request through to delivery",
    ],
  },
  next: {
    it: "La seconda bozza resta disponibile per le integrazioni.",
    en: "The second draft remains available for revision.",
  },
};
film(F, async (s) => {
  const page = s.page,
    api = page.request;
  if (
    !["localhost", "e2e.localhost", "127.0.0.1"].includes(
      new URL(process.env.E2E_URL || "http://e2e.localhost").hostname,
    )
  )
    throw Error("Usa il laboratorio locale.");
  const t = (en: string, it: string) => s.t(en, it);
  const slug = "ds-film-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, t("Insurance lab", "Assicurazioni · Pilota"), slug);
  const me = (await login(page, "admin", slug)).active_tenant!;
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Demo" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  const path = "/api/v1/discovery",
    tenant = me.tenant_id;
  const { id } = await call(api, "POST", path, {
    action: "create",
    tenant,
    title: t("Regia pilot", "Pilota Regia"),
    text: t(
      "Reduce rework on requests and speed up vulnerability reviews.",
      "Ridurre le rilavorazioni delle richieste e i tempi di verifica delle vulnerabilità.",
    ),
  });
  const post = async (action: string, data: object) => {
    const { space } = await call(api, "GET", path + "/" + id);
    return call(api, "POST", path + "/" + id, { tenant, action, rev: space.rev, ...data });
  };
  const personal = t("Interview notes", "Appunti di intervista"),
    shared = t("Meeting minutes", "Verbale della riunione");
  await post("source", {
    kind: "note",
    title: personal,
    text: t("Ask about exceptions.", "Chiarire le eccezioni."),
    private: true,
  });
  const source = await post("source", {
    kind: "minutes",
    title: shared,
    text: t(
      "Claims: The same finding arrives twice every month.\nClaims: I think nobody checks the version in production.",
      "Sinistri: La stessa segnalazione arriva due volte ogni mese.\nSinistri: Secondo me nessuno controlla la versione in produzione.",
    ),
    consent: true,
  });
  const draft = async (title: string, known: string, need: string) => {
    const topic = await post("topic", {
      notebook: { topic: { title, known, state: "clear", cites: [source.id + ":1"] } },
    });
    const { id: needed } = await post("need", { notebook: { need: { topic_id: topic.id, text: need } } });
    const tasks = [
      { title: t("Validate with users", "Verifica con gli utenti"), start: "2027-01-11", end: "2027-01-15" },
    ];
    const content = { title: need, body: known, requirements: [need], needs: [needed], tasks, confirmed: true };
    const entry = await post("note", { kind: "candidate", content });
    return entry.id;
  };
  const a = await draft(
    t("Vulnerabilities", "Vulnerabilità"),
    t(
      "Findings arrive twice and versions are unclear.",
      "Le segnalazioni arrivano due volte e le versioni non sono chiare.",
    ),
    t("Match findings to deployed versions", "Confrontare le segnalazioni con le versioni distribuite"),
  );
  const b = await draft(
    t("Requests", "Richieste"),
    t("Business teams get stuck on the form.", "Il business si blocca sul modulo."),
    t("Guided questions instead of the form", "Una guida a domande al posto del modulo"),
  );
  await post("publish", { selected: [a, b], private: true, consent: true });
  const { links } = await call(api, "GET", path + "/" + id);
  const key = (entry: string) => links.find((l: { id: string }) => l.id === entry).demand;
  await decideDiscovery(api, me.member_id, key(a), key(b));
  await page.goto("/discovery?id=" + id);
  const desk = page.getByTestId("discovery");
  await expect(desk.getByRole("heading", { level: 1 })).toBeVisible();
  const open = (name: string) => s.click(desk.locator(".ds-tabs").getByRole("button", { name }));
  await opening(s, F);
  await s.step({
    it: "In Adesso trovi le novità del gruppo. La Discovery è accessibile solo su invito.",
    en: "Now shows the latest updates from the group. Access to this Discovery is by invitation.",
  });
  await s.step(
    {
      it: "In Incontri e materiale distingui i tuoi appunti dal verbale condiviso con il gruppo.",
      en: "Meetings and material separates your personal notes from shared meeting minutes.",
    },
    () => open(t("Meetings and material", "Incontri e materiale")),
  );
  await s.step(
    {
      it: "Apri il verbale e verifica le parole usate durante la riunione.",
      en: "Open the minutes to check what participants actually said.",
    },
    () => s.click(desk.getByRole("button", { name: new RegExp(shared) })),
  );
  await s.step(
    {
      it: "Se vuoi, l’AI lo legge e propone fatti, opinioni e piste. Prima chiede il consenso.",
      en: "If you wish, AI reads it and suggests facts, opinions and leads. It asks for consent first.",
    },
    async () => {
      await s.click(desk.getByRole("button", { name: t("Read it and tell me", "Leggi e dimmi") }));
      await s.click(desk.getByRole("button", { name: t("That’s fine, go ahead", "Va bene, procedi") }));
      await expect(desk.getByTestId("discovery-finding").first()).toBeVisible();
    },
  );
  const finding = desk.getByTestId("discovery-finding").first();
  await s.step(
    {
      it: "Ogni proposta mostra la frase da cui viene. Decidi tu che cosa tenere.",
      en: "Each suggestion shows the sentence it comes from. You decide what to keep.",
    },
    () => s.click(finding.getByRole("button", { name: t("That’s right", "Giusto") })),
  );
  await s.step(
    {
      it: "Il documento raccoglie quello che avete capito e dice da quale fonte viene.",
      en: "The document gathers what you know and says which source it comes from.",
    },
    () => open(t("Document", "Documento")),
  );
  await s.step(
    {
      it: "Sotto ogni parte trovi che cosa serve. Da qui si preparano le richieste.",
      en: "Each part lists what is needed. Requests are prepared from here.",
    },
    () => s.spot(desk.getByTestId("discovery-need").first()),
  );
  const requests = desk.getByTestId("discovery-requests");
  await s.step(
    {
      it: "In fondo ci sono le due richieste nate da qui, ciascuna con il suo stato.",
      en: "At the end you find the two requests created from here, each with its own status.",
    },
    () => s.spot(requests),
  );
  await s.photo();
  const back = () => s.click(desk.getByRole("button", { name: t("Back to the document", "Torna al documento") }));
  await s.step(
    {
      it: "La richiesta sospesa conserva il testo. Puoi integrarlo e aggiornare la stessa richiesta.",
      en: "The deferred request keeps its text. Revise it and update the same request.",
    },
    () => s.click(requests.getByRole("button", { name: new RegExp(t("Guided questions", "Una guida a domande")) })),
  );
  await expect(desk).toContainText(t("Deferred", "Sospeso"));
  await s.step(
    {
      it: "Per la richiesta approvata apri il confronto con il piano del progetto.",
      en: "For the approved request, compare your draft with the project plan.",
    },
    async () => {
      await back();
      await s.click(
        requests.getByRole("button", { name: new RegExp(t("Match findings", "Confrontare le segnalazioni")) }),
      );
      await s.click(desk.getByRole("button", { name: t("Consolidate in project", "Consolida nel progetto") }));
    },
  );
  await s.step(
    {
      it: "Controlla i work package. Puoi collegarli, crearli o lasciarli fuori dal piano. L’ultima conferma spetta a te.",
      en: "Match, create or skip work packages. Review your selection before confirming.",
    },
    () => s.spot(desk.getByRole("combobox").first()),
  );
});
