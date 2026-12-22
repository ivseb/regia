import { expect } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { film, opening, type Film } from "../study";
import { call, createTenant, login } from "../../e2e/fixtures";
import { decideDiscovery } from "../../e2e/discoveryProcess";

const F: Film = {
  id: "13-discovery",
  chapter: 13,
  title: { it: "Discovery e Vision", en: "Discovery and Vision" },
  intro: {
    it: "Una raccolta di interviste, due iniziative con decisioni indipendenti.",
    en: "One set of interviews, two independent decisions.",
  },
  points: {
    it: ["Proteggi le fonti personali", "Condividi una Vision verificata", "Segui ogni Demand fino al progetto"],
    en: ["Keep personal notes private", "Share a reviewed Vision", "Follow each request through to delivery"],
  },
  next: {
    it: "Il secondo BR resta disponibile per le integrazioni.",
    en: "The second brief remains available for revision.",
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
  let rev = 1;
  const post = async (action: string, data: object) =>
    call(api, "POST", path + "/" + id, { tenant, action, rev, ...data });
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
      "Compare versions across environments. Clarify requirements before estimating.",
      "Confrontare le versioni per ambiente. Chiarire i requisiti prima della stima.",
    ),
    consent: true,
  });
  rev++;
  const note = async (kind: string, title: string, body: string, tasks?: object[]) => {
    const entry = await post("note", {
      kind,
      content: { title, body, tasks, evidence: [source.id + ":1"], confirmed: true },
    });
    rev++;
    return entry.id;
  };
  await note(
    "vision",
    t("Two priorities", "Due priorità"),
    t(
      "Check the risk for each environment and guide business teams in writing their briefs.",
      "Verificare il rischio per ambiente e guidare il business nella scrittura del BR.",
    ),
  );
  const tasks = [
    { title: t("Validate with users", "Verifica con gli utenti"), start: "2027-01-11", end: "2027-01-15" },
  ];
  const a = await note(
    "candidate",
    t("Vulnerabilities", "Vulnerabilità"),
    t("Match findings to deployed versions.", "Confrontare le segnalazioni con le versioni distribuite."),
    tasks,
  );
  const b = await note(
    "candidate",
    t("Guided briefs", "BR guidati"),
    t("Clarify business requirements.", "Chiarire i requisiti del business."),
    tasks,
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
      it: "In Vision trovi la sintesi confermata e il riferimento alla versione del verbale.",
      en: "Vision links the reviewed summary to the version of the minutes used.",
    },
    () => open(t("Vision and initiatives", "Vision e iniziative")),
  );
  await s.step({
    it: "Per una proposta AI devi autorizzare l’invio delle fonti. Puoi lavorare anche a mano, come qui.",
    en: "AI suggestions require consent to send selected sources. You can also work manually, as shown here.",
  });
  await s.step(
    {
      it: "Iniziative mostra due Demand distinti, uno per ciascun BR.",
      en: "Initiatives shows two separate requests, one for each brief.",
    },
    () => s.click(desk.getByRole("button", { name: t("Initiatives", "Iniziative"), exact: true })),
  );
  await expect(desk).toContainText(t("Deferred", "Sospeso"));
  await s.photo();
  await s.step(
    {
      it: "La proposta sospesa conserva il BR. Puoi integrarlo e ripresentare lo stesso Demand.",
      en: "The deferred initiative retains its brief. Revise it and resubmit the same request.",
    },
    () =>
      s.spot(
        desk
          .locator(".ds-branch")
          .filter({ hasText: t("Deferred", "Sospeso") })
          .locator(".ds-status"),
      ),
  );
  await s.step(
    {
      it: "Per la proposta approvata apri il confronto con il piano del progetto.",
      en: "For the approved request, compare your proposal with the project plan.",
    },
    () => s.click(desk.getByRole("button", { name: t("Consolidate in project", "Consolida nel progetto") })),
  );
  await s.step(
    {
      it: "Controlla i work package. Puoi collegarli, crearli o lasciarli fuori dal piano. L’ultima conferma spetta a te.",
      en: "Match, create or skip work packages. Review your selection before confirming.",
    },
    () => s.spot(desk.locator(".ds-branch").getByRole("combobox")),
  );
});
