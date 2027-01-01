import { ProgramEntry } from "../programs/ProgramEntry";
import { GuidedEntry } from "../guided/GuidedEntry";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CampagnaFascia } from "../campaigns/CampaignBanner";
import { Markdown } from "../../components/markdown";
import { type EntryView } from "../../api/portalCatalogApi";
import { reportApi, type MyRequest, type PortalDraft } from "../../api/reportApi";
import { createsRequests, writesWholeOrg } from "../../lib/orgReach";
import { useMe } from "../../shell";
import { ErrorNote, SectionTitle, ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ToDecideHome } from "./PortalDecisions";
import { WaitingForMeHome } from "./PortalProjectSteps";
import { DocumentsToWrite } from "./PortalDocuments";
import { QuestionsHome, useQuestionsForMe } from "./PortalQuestions";
import { PortalHeader } from "./PortalHeader";
import { Catalog } from "./PortalCatalog";
import { MyRequests } from "./PortalRequests";

export function PortalHome() {
  const t = useT();
  const me = useMe().data;
  // Il server apre il portale a chi modifica in tutta l'organizzazione o ha portal.submit: gli altri possono dover
  // decidere su richieste altrui («Da decidere» usa la posta delle approvazioni, aperta a tutti), e se ne aprono
  // nella società o in una loro unità lo fanno da «Nuova richiesta».
  const org = me?.active_tenant?.org_permissions ?? me?.active_tenant?.permissions;
  const canSubmit = !org || writesWholeOrg(me) || org.includes("portal.submit");
  const elsewhere = createsRequests(me);
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: canSubmit });
  const p = portal.data;
  const returned = p?.requests.filter(waitsForMe) ?? [];
  const drafts = p?.requests.filter(isDraftRequest) ?? [];
  const requests = p?.requests.filter((r) => !waitsForMe(r) && !isDraftRequest(r)) ?? [];
  const draftCount = (p?.drafts.length ?? 0) + drafts.length;
  const asked = useQuestionsForMe().data?.reduce((n, i) => n + i.questions.length, 0) ?? 0;
  const first = me?.display_name.split(/\s+/)[0] ?? "";
  return (
    <>
      <PortalHeader
        path={t("work.portal.path")}
        title={first ? t("work.portal.hello", { name: first }) : t("work.portal.title")}
      >
        {p?.welcome ? (
          <div className="max-w-2xl text-[15px] leading-relaxed">
            <Markdown text={p.welcome} />
          </div>
        ) : (
          <p className="m-0 max-w-2xl text-[15px] text-muted">{t("work.portal.intro")}</p>
        )}
      </PortalHeader>
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7">
        <ErrorNote error={portal.error} />
        {p && (
          <nav className="ux-jumps" aria-label={t("work.portal.path")}>
            {asked > 0 && (
              <a href="#domande-portale">
                {t("portal.home.questions")} <span>{asked}</span>
              </a>
            )}
            {returned.length > 0 && (
              <a href="#risposte-portale">
                {t("work.portal.returnedTitle")} <span>{returned.length}</span>
              </a>
            )}
            {p.entries.length > 0 && (
              <a href="#catalogo-portale">
                {t("ux.new")} <span aria-hidden="true">↓</span>
              </a>
            )}
            {requests.length > 0 && (
              <a href="#richieste-portale">
                {t("work.portal.myRequests")} <span>{requests.length}</span>
              </a>
            )}
            {draftCount > 0 && (
              <a href="#bozze-portale">
                {t("work.portal.drafts")} <span>{draftCount}</span>
              </a>
            )}
          </nav>
        )}
        {canSubmit && p?.entries.some((x) => x.type === "business_request") && <GuidedEntry portalEntry="" />}
        {canSubmit && <CampagnaFascia />}
        {!canSubmit && (
          <section
            className="flex max-w-[70ch] flex-col gap-1"
            aria-label={t("shell.tweaks.portale.viewOnly.title")}
            data-testid="portale-solo-lettura"
          >
            <h2 className="m-0 text-[17px] font-bold">
              {t(elsewhere ? "shell.tweaks.portale.elsewhere.title" : "shell.tweaks.portale.viewOnly.title")}
            </h2>
            <p className="m-0 text-muted">
              {t(elsewhere ? "shell.tweaks.portale.elsewhere.testo" : "shell.tweaks.portale.viewOnly.testo")}
            </p>
            {elsewhere && (
              <Link to="/requests/new" className="btn btn-primary mt-2 self-start no-underline">
                {t("todo.ruolo.requester.link")}
              </Link>
            )}
          </section>
        )}
        {/* Le approvazioni che aspettano la sua decisione (è sponsor): prima di tutto. */}
        <ToDecideHome />
        <WaitingForMeHome />
        {/* Le domande affidate a lei su una richiesta, sua o di altri: risponde da qui. */}
        <QuestionsHome />
        <ProgramEntry />
        {/* I documenti del piano di cui è autrice (per esempio i requisiti di business): li scrive da qui. */}
        <DocumentsToWrite />
        {/* Le richieste rimandate a chi le ha aperte vengono prima di tutto: aspettano lui. */}
        {returned.length > 0 && <Returned items={returned} />}
        {p && <Catalog portal={p} />}
        {p && draftCount > 0 && <Drafts drafts={p.drafts} requests={drafts} entries={p.entries} />}
        {p && <MyRequests items={requests} />}
      </div>
    </>
  );
}

/** Aspetta chi l'ha aperta: rimandata indietro, oppure con una domanda senza risposta. */
const waitsForMe = (r: MyRequest) => !!r.returned || !!r.asked;
/** La richiesta già creata ma ancora nella prima fase (bozza): sta con le bozze, non tra le richieste. */
const isDraftRequest = (r: MyRequest) => r.category === "todo" && r.step === 1 && !waitsForMe(r) && !r.role;

function Drafts({ drafts, requests, entries }: { drafts: PortalDraft[]; requests: MyRequest[]; entries: EntryView[] }) {
  const t = useT();
  const qc = useQueryClient();
  const remove = useMutation({
    mutationFn: reportApi.deleteDraft,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["portal"] }),
  });
  return (
    <section
      id="bozze-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-2"
      aria-label={t("work.portal.drafts")}
    >
      <SectionTitle
        aside={<span className="font-mono text-[11.5px] text-muted tabular">{drafts.length + requests.length}</span>}
      >
        {t("work.portal.draftsToFinish")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {drafts.map((d) => (
          <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="min-w-0 font-semibold break-words">{d.title || t("work.portal.untitled")}</span>
              <span className="text-[12px] text-muted">
                {entries.find((x) => x.key === d.entry)?.label ?? d.type} ·{" "}
                {t("work.portal.saved", { when: ago(d.updated_at) })}
              </span>
            </span>
            <Link to="/portal/new" search={{ kind: d.entry, draft: d.id }} className="btn no-underline">
              {t("work.portal.resume")}
            </Link>
            <button
              className="touch-44 text-[12px] text-muted underline hover:text-danger"
              onClick={() => window.confirm(t("work.portal.confirmDelete")) && remove.mutate(d.id)}
            >
              {t("work.portal.delete")}
            </button>
          </li>
        ))}
        {/* La richiesta già creata e ancora da inviare (per esempio ripresa dopo un ritiro): è una bozza anche lei. */}
        {requests.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="min-w-0 font-semibold break-words">{r.title}</span>
              <span className="text-[12px] text-muted">
                {t("portal.home.draftRequest", { key: r.key })} ·{" "}
                {t("work.portal.updated", { when: ago(r.updated_at) })}
              </span>
            </span>
            <Link to="/portal/requests/$key" params={{ key: r.key }} className="btn no-underline">
              {t("work.portal.resume")}
            </Link>
          </li>
        ))}
      </ul>
      <ErrorNote error={remove.error} />
    </section>
  );
}

/** «Tornata da te»: le richieste che il demand management ha rimandato, in evidenza e con l'azione. */
function Returned({ items }: { items: MyRequest[] }) {
  const t = useT();
  return (
    <section
      id="risposte-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-2"
      aria-label={t("work.portal.returnedTitle")}
      data-testid="portale-tornate"
    >
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
        {t("work.portal.returnedTitle")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col gap-2 p-0">
        {items.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-3 border-l-[3px] border-flag bg-sel/40 px-3 py-2.5">
            <span className="flex min-w-0 flex-1 basis-60 flex-col gap-0.5">
              <span className="text-[12px] font-semibold text-flag">
                {r.asked && !r.returned ? t("portal.home.askedTag") : t("work.portal.returnedTag")}
              </span>
              <span className="flex items-baseline gap-2">
                <span className="shrink-0 font-mono text-[12px] text-accent">{r.key}</span>
                <span className="min-w-0 text-[15px] font-semibold break-words">{r.title}</span>
              </span>
              <span className="text-[12px] text-muted">
                {t("work.portal.updated", { when: ago(r.updated_at) })}
                {r.comments > 0 && ` · ${t("work.portal.comments", { count: r.comments })}`}
              </span>
            </span>
            <Link
              to="/portal/requests/$key"
              params={{ key: r.key }}
              className="btn btn-primary touch-44 no-underline"
              aria-label={
                r.asked && !r.returned
                  ? t("portal.home.answerNamed", { title: r.title })
                  : t("work.portal.returnedOpenNamed", { title: r.title })
              }
            >
              {r.asked && !r.returned ? t("portal.home.answer") : t("work.portal.returnedOpen")}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
