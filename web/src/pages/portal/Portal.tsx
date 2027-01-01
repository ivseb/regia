import { ProgramEntry } from "../programs/ProgramEntry";
import { useDrivers } from "../../components/drivers";
import { GuidedEntry } from "../guided/GuidedEntry";
import { BriefEntry, appendBrief, appendBriefText } from "../brief/BriefEntry";
// Portale del richiedente (docs/development/demand.md §14).
// Semplice e accogliente ma sobrio: un catalogo di voci (carte con ricerca), ognuna con il suo modulo a passi e la
// bozza salvata sul server; le mie richieste con la fase spiegata in parole semplici, il prossimo passo, chi la
// segue, i commenti e gli allegati per i chiarimenti. Il modulo di ogni voce si disegna in Configurazione → Portale.
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { SimilarBox } from "./SimilarBox";
import { CampagnaFascia } from "../campaigns/CampaignBanner";
import { ApiError, api } from "../../api";
import { defaultsOf, payloadOf } from "../../components/fields";
import { Markdown } from "../../components/markdown";
import type { EntryView } from "../../api/portalCatalogApi";
import {
  reportApi,
  type MyRequest,
  type Portal,
  type PortalDraft,
  type PortalDraftFile,
  type PortalRequest,
} from "../../api/reportApi";
import { createsRequests, writesWholeOrg } from "../../lib/orgReach";
import { useMe } from "../../shell";
import { ErrorNote, SectionTitle, ago, date, Loading } from "../../components/ui";
import { Attachments, Comments } from "../collab/Collaboration";
import {
  CatalogIcon,
  EMPTY,
  FirstStep,
  ReviewStep,
  missingForSend,
  requiredForSend,
  stepOfMissing,
  StepBody,
  entryFacts,
  formOf,
  portalEntry,
  stepIncomplete,
  useMissingInStep,
  usePortalPhase,
  useStepTitle,
  type Form,
} from "./PortalForm";
import { SponsorField } from "./PortalSponsor";
import { DraftFiles } from "./PortalAttachments";
import { CampaignDecision } from "../../components/CampaignDecision";
import { useT } from "../../i18n/react";
import { currentPhase } from "../projects/currentStage";
import { portalPriority } from "./portalPriority";
import { ToDecideHome, ToDecideRequest, useToDecide } from "./PortalDecisions";
import { ProjectStepsBox, WaitingForMeHome } from "./PortalProjectSteps";
import { PortalSendbackDecision } from "./PortalSendbackDecision";
import { MoneyAsks } from "../budget/MoneyAsks";
import { PortalProjectView } from "./PortalProjectView";
import { DocumentsToWrite } from "./PortalDocuments";
import { CorrectionBox, DocsToDo, FromRegia, QuestionHistory, ReturnReply } from "./PortalClarifications";
import { OpenQuestions, QuestionsHome, QuestionsOnly, useQuestionsForMe } from "./PortalQuestions";

function PortalHeader({ path, title, children }: { path: string; title: string; children?: ReactNode }) {
  return (
    <header className="flex flex-col gap-2 px-4 pt-6 pb-4 md:px-7">
      <span className="font-mono text-[11.5px] text-muted">{path}</span>
      <h1 className="m-0 text-[30px] leading-[1.08] font-bold tracking-[-0.02em] md:text-[34px]">{title}</h1>
      {children}
    </header>
  );
}

/** Avanzamento a segmenti, come lo stage-gate: la fase in parole, senza numeri. */
function Steps({ step, steps, phase }: { step: number; steps: number; phase: string }) {
  return (
    <span className="flex flex-col gap-1" aria-label={phase}>
      <span className="flex gap-0.5" aria-hidden="true">
        {Array.from({ length: steps }, (_, i) => (
          <span
            key={i}
            className={`h-[5px] w-3 ${step === 0 ? "bg-hair" : i < step - 1 ? "bg-fg" : i === step - 1 ? "bg-accent" : "bg-hair"}`}
          />
        ))}
      </span>
      <span className="text-[12px]">
        <span className={step === 0 ? "font-semibold text-flag" : "font-semibold"}>{phase}</span>
      </span>
    </span>
  );
}

// ---------------------------------------------------------------------
// Home del portale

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

/** La ricerca nel catalogo serve da questo numero di voci in su: con poche voci basta guardarle. */
export const CATALOG_SEARCH_FROM = 6;

/** Il catalogo: una carta per voce (nome, descrizione, icona, categoria), con la ricerca quando le voci sono molte. */
function Catalog({ portal }: { portal: Portal }) {
  const t = useT();
  const [search, setSearch] = useState("");
  const needle = search.trim().toLowerCase();
  const shown = portal.entries.filter(
    (e) => !needle || `${e.label} ${e.description} ${e.category}`.toLowerCase().includes(needle),
  );
  const groups = [...new Set(shown.map((e) => e.category))];
  if (portal.entries.length === 0) return <p className="m-0 text-muted">{t("work.portal.noTypes")}</p>;
  return (
    <section
      id="catalogo-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-4"
      aria-label={t("portal.home.choose")}
    >
      <SectionTitle>{t("portal.home.choose")}</SectionTitle>
      {portal.entries.length >= CATALOG_SEARCH_FROM && (
        <input
          type="search"
          className="field max-w-md"
          aria-label={t("work.catalogo.search")}
          placeholder={t("work.catalogo.searchPlaceholder")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      )}
      {shown.length === 0 && (
        <p role="status" className="m-0 text-muted">
          {t("work.catalogo.noMatch", { text: search.trim() })}
        </p>
      )}
      {groups.map((cat) => (
        <div key={cat} className="flex flex-col gap-2">
          {groups.length > 1 && <h3 className="label m-0 text-muted">{cat || t("work.catalogo.other")}</h3>}
          <ul className="m-0 grid list-none grid-cols-1 gap-3 p-0 sm:grid-cols-2">
            {shown
              .filter((e) => e.category === cat)
              .map((e) => (
                <EntryCard key={e.key} entry={e} />
              ))}
          </ul>
        </div>
      ))}
    </section>
  );
}

function EntryCard({ entry }: { entry: EntryView }) {
  const t = useT();
  return (
    <li className="ux-panel flex flex-col gap-3">
      <div className="flex items-start gap-3">
        <span className="mt-0.5 text-accent">
          <CatalogIcon name={entry.icon} />
        </span>
        <div className="flex min-w-0 flex-col gap-0.5">
          <h4 className="m-0 text-[16px] font-semibold">{entry.label}</h4>
          {entry.description && (
            <div className="text-[13.5px] text-muted">
              <Markdown text={entry.description} />
            </div>
          )}
        </div>
      </div>
      {/* Un solo pulsante: se c'è una bozza di questa voce, «Inizia» chiede se riprenderla (e le bozze stanno in «Bozze da completare»). */}
      <Link
        to="/portal/new"
        search={{ kind: entry.key }}
        aria-label={t("work.catalogo.startNamed", { name: entry.label })}
        className="btn btn-primary self-start no-underline"
      >
        {t("work.portal.start")}
      </Link>
    </li>
  );
}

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

/** Conclusa, respinta o ritirata: non aspetta più nessuno, sta dietro «Mostra le chiuse». */
const isClosedRequest = (r: MyRequest) => r.category === "done" || r.category === "cancelled";

/** Le richieste aperte in vista nella casa del portale; le altre dietro «Mostra tutte (N)». */
const REQUESTS_IN_VIEW = 5;

function MyRequests({ items }: { items: MyRequest[] }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const [showClosed, setShowClosed] = useState(false);
  const [showAll, setShowAll] = useState(false);
  // Quelle che aspettano il richiedente stanno già in «Tornata da te»; qui le aperte, le più recenti prima.
  const open = items.filter((r) => !isClosedRequest(r)).sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  const visible = showAll ? open : open.slice(0, REQUESTS_IN_VIEW);
  const closed = items.filter(isClosedRequest);
  const row = (r: MyRequest) => (
    <li key={r.id}>
      <Link
        to="/portal/requests/$key"
        params={{ key: r.key }}
        className="grid grid-cols-1 gap-1 border-b border-hair py-1.5 text-fg no-underline hover:bg-sel/60 sm:grid-cols-[minmax(0,1fr)_200px] sm:gap-4"
      >
        <span className="flex min-w-0 flex-col">
          <span className="flex items-baseline gap-2">
            <span className="shrink-0 font-mono text-[12px] text-accent">{r.key}</span>
            <span className="min-w-0 text-[15px] font-semibold break-words">{r.title}</span>
          </span>
          {/* Una riga sola in piccolo: ruolo, aggiornamento, commenti e l'inizio della descrizione (il testo intero è nella pagina della richiesta). */}
          <span className="flex min-w-0 items-baseline gap-1.5 text-[12px] text-muted" title={r.text}>
            <span className="shrink-0">
              {r.role && <span className="font-semibold text-fg">{t("portal.home.myRole", { role: r.role })} · </span>}
              {t("work.portal.updated", { when: ago(r.updated_at) })}
              {r.comments > 0 && ` · ${t("work.portal.comments", { count: r.comments })}`}
            </span>
            {r.text && <span className="min-w-0 truncate">· {r.text}</span>}
          </span>
        </span>
        <Steps step={r.step} steps={r.steps} phase={phaseName(r.phase)} />
      </Link>
    </li>
  );
  return (
    <section
      id="richieste-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-2"
      aria-label={t("work.portal.myRequests")}
    >
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>}>
        {t("work.portal.myRequests")}
      </SectionTitle>
      {items.length === 0 ? (
        <p className="m-0 text-muted">{t("work.portal.noneSent")}</p>
      ) : (
        <>
          {open.length > 0 ? (
            <ul className="m-0 flex list-none flex-col p-0">{visible.map(row)}</ul>
          ) : (
            <p className="m-0 text-muted">{t("portal.home.noneOpen")}</p>
          )}
          {open.length > REQUESTS_IN_VIEW && (
            <button
              type="button"
              className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
              aria-expanded={showAll}
              onClick={() => setShowAll(!showAll)}
            >
              {showAll ? t("portal.home.showFewer") : t("portal.home.showAll", { count: open.length })}
            </button>
          )}
          {closed.length > 0 && (
            <>
              <button
                type="button"
                className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
                aria-expanded={showClosed}
                onClick={() => setShowClosed(!showClosed)}
              >
                {showClosed ? t("portal.home.hideClosed") : t("portal.home.showClosed", { count: closed.length })}
              </button>
              {showClosed && (
                <ul className="m-0 flex list-none flex-col p-0" data-testid="portale-chiuse">
                  {closed.map(row)}
                </ul>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Nuova richiesta a passi, con la bozza salvata sul server

export function PortalNew({ type, draftId }: { type?: string; draftId?: string }) {
  const t = useT();
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal });
  const [opened, setOpened] = useState<string>();
  if (portal.error)
    return (
      <div className="p-6">
        <ErrorNote error={portal.error} />
      </div>
    );
  // Una bozza appena nata altrove può mancare dall'elenco in memoria: si aspetta quello nuovo, invece di aprire un
  // modulo vuoto. Una volta aperto, il modulo non si smonta più per un aggiornamento dell'elenco.
  const late =
    !!draftId && opened !== draftId && portal.isFetching && !portal.data?.drafts.some((d) => d.id === draftId);
  if (!portal.data || late) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  if (draftId && opened !== draftId) setOpened(draftId);
  const asked = portal.data.drafts.find((d) => d.id === draftId);
  const found = portal.data.entries.find((x) => x.key === (asked?.entry ?? type)) ?? portal.data.entries[0];
  if (!found) return <p className="px-4 py-6 text-muted md:px-7">{t("work.portal.noTypesAvailable")}</p>;
  // La chiave viene dall'indirizzo, non dai dati: il primo salvataggio crea la bozza e ricarica il portale, e il
  // modulo non deve ripartire da capo (riportando indietro chi è già andato avanti, o svuotandosi).
  return <PortalStart key={draftId ?? found.key} entry={found} portal={portal.data} draftId={draftId} asked={asked} />;
}

/**
 * Con una bozza aperta della stessa voce si chiede prima se riprenderla o iniziarne una nuova: «Nuova richiesta» non
 * deve riaprire (e far sovrascrivere) un bisogno diverso. La domanda si decide all'arrivo sulla voce: la bozza nuova,
 * appena salvata dal modulo, non la fa ricomparire.
 */
function PortalStart({
  entry: found,
  portal,
  draftId,
  asked,
}: {
  entry: EntryView;
  portal: Portal;
  draftId?: string;
  asked?: PortalDraft;
}) {
  // L'elenco iniziale può essere già superato (invio o eliminazione in un'altra
  // scheda). Una bozza nata durante la compilazione non deve mai smontare il modulo.
  const [initial, setInitial] = useState(
    () => new Set(draftId ? [] : portal.drafts.filter((d) => d.entry === found.key).map((d) => d.id)),
  );
  // Nel portale non si chiedono i campi obbligatori solo per le fasi interne (es. il piano di rilascio).
  const entry = portalEntry(found);
  const open = portal.drafts.filter((d) => d.entry === entry.key && initial.has(d.id));
  if (open.length > 0) return <ResumeOrNew entry={entry} drafts={open} onNew={() => setInitial(new Set())} />;
  return <Wizard entry={entry} portal={portal} draft={asked} />;
}

/** «Riprendi «…»» oppure «Inizia una richiesta nuova»: la bozza aperta resta com'è finché non la si riprende. */
function ResumeOrNew({ entry, drafts, onNew }: { entry: EntryView; drafts: PortalDraft[]; onNew: () => void }) {
  const t = useT();
  return (
    <>
      <PortalHeader path={`${t("work.portal.path")} / ${entry.label.toLowerCase()}`} title={entry.label}>
        {entry.description && (
          <div className="max-w-2xl text-muted">
            <Markdown text={entry.description} />
          </div>
        )}
      </PortalHeader>
      <section
        className="flex max-w-3xl flex-col gap-4 px-4 pb-12 md:px-7"
        aria-label={t("portal.progress.chooseTitle", { count: drafts.length })}
        data-testid="riprendi-o-nuova"
      >
        <h2 className="m-0 text-[20px] font-bold">{t("portal.progress.chooseTitle", { count: drafts.length })}</h2>
        <p className="m-0 max-w-2xl text-muted">{t("portal.progress.chooseIntro")}</p>
        <ul className="m-0 flex list-none flex-col p-0">
          {drafts.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="min-w-0 font-semibold break-words">{d.title || t("work.portal.untitled")}</span>
                <span className="text-[12px] text-muted">{t("work.portal.saved", { when: ago(d.updated_at) })}</span>
              </span>
              {/* Il titolo è già accanto: sul pulsante basta «Riprendi», che sul telefono non esce dallo schermo. */}
              <Link
                to="/portal/new"
                search={{ kind: d.entry, draft: d.id }}
                aria-label={t("portal.progress.resumeNamed", { title: d.title || t("work.portal.untitled") })}
                className="btn no-underline"
              >
                {t("portal.progress.resume")}
              </Link>
            </li>
          ))}
        </ul>
        <button type="button" className="btn btn-primary self-start" onClick={onNew}>
          {t("portal.progress.startNew")}
        </button>
        <Link to="/portal" className="touch-44 self-start text-[12px] text-muted underline">
          {t("work.portal.backToPortal")}
        </Link>
      </section>
    </>
  );
}

/** La richiesta in bozza da modificare: chiave, versione e cosa fare dopo il salvataggio (o l'annullamento). */
type EditTarget = {
  key: string;
  id: string;
  version: number;
  /** Perché è tornata da te: resta in vista mentre la si modifica. */
  returned?: PortalRequest["returned"];
  /** Già inviata e non ancora presa in carico: si corregge, non si reinvia. */
  sent?: boolean;
  /** Il passaggio che la invia di nuovo («Invia»): l'ultimo passo «Controlla e invia» lo offre davvero. */
  send?: { to: string; label: string };
  onDone: (saved: boolean, sent?: boolean) => void;
};

function Wizard({
  entry,
  portal,
  draft: draftNow,
  edit,
}: {
  entry: EntryView;
  portal: Portal;
  draft?: Pick<PortalDraft, "title" | "data"> & Partial<PortalDraft>;
  edit?: EditTarget;
}) {
  const t = useT();
  const drivers = useDrivers();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const stepTitle = useStepTitle();
  // La bozza di partenza: quella che arriva dopo (creata dal primo salvataggio) non cambia il modulo né l'avviso.
  const [draft] = useState(draftNow);
  const init = useMemo(() => formOf(draft), [draft]);
  // L'unità della persona (appartenenza alle unità organizzative) è già scelta; la bozza vince se l'ha cambiata.
  const fromProfile =
    !edit && !init.f.requesting_unit_id && !!portal.my_unit && portal.units.some((u) => u.key === portal.my_unit);
  const [f, setF] = useState<Form>(fromProfile ? { ...init.f, requesting_unit_id: portal.my_unit } : (init.f ?? EMPTY));
  const [custom, setCustom] = useState<Record<string, unknown>>(() => ({
    ...defaultsOf(entry.fields),
    ...init.custom,
  }));
  const std = new Set(entry.steps.flatMap((s) => s.fields.filter((x) => x.std).map((x) => x.key)));
  const steps = [
    { key: "cosa", label: t("work.portal.stepWhat") },
    ...entry.steps.map((s, i) => ({ key: `passo-${i}`, label: stepTitle(s, i) })),
    { key: "invio", label: t("work.portal.stepReview") },
  ];
  const [step, setStep] = useState(Math.min(draft?.step ?? 0, steps.length - 1));
  const [saved, setSaved] = useState<string | null>(draft?.updated_at ?? null);
  // Gli allegati caricati nel modulo (restano con la bozza; solo per la richiesta nuova: quella inviata ha i suoi sotto la pagina).
  const [files, setFiles] = useState<PortalDraftFile[]>(draft?.files ?? []);
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => headingRef.current?.focus(), [step]);

  const facts = entryFacts(entry, f, custom, drivers);
  const body = (s: number) => {
    const data: Record<string, unknown> = {
      description: f.description,
      fields: payloadOf(entry.fields, custom, facts),
    };
    if (std.has("requesting_unit_id") && f.requesting_unit_id) data.requesting_unit_id = f.requesting_unit_id;
    if (std.has("driver") && f.driver) data.driver = f.driver;
    if (std.has("is_mandatory")) data.is_mandatory = f.is_mandatory;
    if (std.has("regulatory_deadline") && f.is_mandatory && f.regulatory_deadline)
      data.regulatory_deadline = f.regulatory_deadline;
    if (std.has("desired_date") && f.desired_date) data.desired_date = f.desired_date;
    if (entry.sponsor === "requester" && f.sponsor_id) {
      data.sponsor_id = f.sponsor_id;
      data.sponsor_name = f.sponsor_name;
    }
    return { entry: entry.key, type: entry.type, title: f.title, data, step: s };
  };
  // I salvataggi vanno in fila: il secondo «Avanti» non deve creare un'altra bozza mentre la prima nasce.
  const idRef = useRef<string | null>(draft?.id ?? null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const persist = (b: ReturnType<typeof body>) => {
    const run = queue.current
      .catch(() => undefined)
      .then(async () => {
        let d: PortalDraft;
        try {
          d = await reportApi.saveDraft(idRef.current, b);
        } catch (e) {
          // Bozza cancellata altrove (un'altra scheda): i dati sono qui, se ne apre una nuova.
          if (!(e instanceof ApiError && e.status === 404 && idRef.current)) throw e;
          d = await reportApi.saveDraft(null, b);
        }
        idRef.current = d.id;
        return d;
      });
    queue.current = run;
    return run;
  };
  const ensureDraft = async () => (await persist(body(step))).id;
  const save = useMutation({
    mutationFn: (s: number) => persist(body(s)),
    onSuccess: (d) => {
      setSaved(d.updated_at);
      qc.invalidateQueries({ queryKey: ["portal"] });
    },
  });
  const update = useMutation({
    mutationFn: () =>
      reportApi.updatePortalRequest(edit!.key, { title: f.title, data: body(step).data, version: edit!.version }),
    onSuccess: () => edit!.onDone(true),
  });
  // Rimandata in bozza con una domanda: per reinviarla si risponde, e la risposta resta sulla richiesta.
  const [reply, setReply] = useState("");
  const needsReply = !!edit?.send && edit.returned?.kind === "back";
  // «Salva e invia»: le modifiche, poi il passaggio di invio, in un clic solo.
  const updateAndSend = useMutation({
    mutationFn: async () => {
      await reportApi.updatePortalRequest(edit!.key, { title: f.title, data: body(step).data, version: edit!.version });
      if (needsReply) await reportApi.answerReturn(edit!.key, reply.trim());
      // Le modifiche restano salvate anche se l'invio non riesce: si riprova da «Invia» nella pagina della richiesta.
      return api.transition(edit!.id, edit!.send!.to).then(
        () => true,
        () => false,
      );
    },
    onSuccess: (sent) => edit!.onDone(true, sent),
  });
  const send = useMutation({
    mutationFn: async () => {
      const d = await persist(body(step));
      return reportApi.submitDraft(d.id);
    },
    onSuccess: (el) => {
      qc.invalidateQueries({ queryKey: ["portal"] });
      navigate({ to: "/portal/requests/$key", params: { key: el.key }, search: { sent: true } });
    },
  });
  const go = (s: number) => {
    if (!edit) save.mutate(s);
    setStep(s);
  };
  const cur = steps[step].key;
  const stepView = cur.startsWith("passo-") ? entry.steps[Number(cur.slice(6))] : undefined;
  const anyIncomplete = entry.steps.some((s) => stepIncomplete(entry, s, f, custom, facts));
  // Obbligatorie all'invio (le chiede il processo): non si invia lo stesso, si dice cosa manca e si porta al campo.
  const blockers = requiredForSend(entry, f);
  const blockedNow = blockers.length > 0;
  const canNext =
    cur === "cosa"
      ? f.title.trim().length > 0 && !blockers.includes("need")
      : stepView
        ? !stepIncomplete(entry, stepView, f, custom, facts)
        : true;
  // Che cosa manca, a parole: «Avanti» e «Invia» spenti dicono perché (sul telefono il suggerimento al passaggio del mouse non c'è).
  const missingIn = useMissingInStep();
  const needLabel = entry.desc_label || t("work.portal.sumNeed");
  const missingHere =
    cur === "cosa"
      ? [
          ...(f.title.trim() ? [] : [entry.title_label || t("work.portal.sumRequest")]),
          ...(blockers.includes("need") ? [needLabel] : []),
        ]
      : stepView
        ? missingIn(entry, stepView, f, custom, facts)
        : [];
  const missingAll = entry.steps.flatMap((s) => missingIn(entry, s, f, custom, facts));
  const set = (k: keyof Form) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  // Descrizione o unità mancanti non bloccano (gli obblighi sono quelli dell'organizzazione), ma prima dell'invio si chiede conferma.
  const missing = missingForSend(entry, f);
  const [ask, setAsk] = useState<(() => void) | null>(null);
  const guard = (fn: () => void) => (missing.length > 0 ? setAsk(() => fn) : fn());

  return (
    <>
      {edit ? (
        <PortalHeader
          path={`${t("work.portal.path")} / ${edit.key}`}
          title={edit.sent ? t("portal.fix.title") : t("portal.return.editTitle")}
        >
          <p className="m-0 max-w-2xl text-muted">{edit.sent ? t("portal.fix.intro") : t("portal.return.editIntro")}</p>
          {/* Il motivo del rinvio resta in vista mentre si corregge. */}
          {edit.returned && <ReturnedBox note={edit.returned} editing />}
        </PortalHeader>
      ) : (
        <PortalHeader path={`${t("work.portal.path")} / ${entry.label.toLowerCase()}`} title={entry.label}>
          {entry.description && (
            <div className="max-w-2xl text-muted">
              <Markdown text={entry.description} />
            </div>
          )}
        </PortalHeader>
      )}
      <div className="flex max-w-3xl flex-col gap-6 px-4 pb-12 md:px-7">
        {/* Sul telefono i nomi dei passi non stanno nella barra: una riga dice a che punto si è. */}
        <p className="m-0 text-[13px] font-semibold sm:hidden" data-testid="portale-passo-telefono">
          {t("portal.nuova.stepOf", { n: step + 1, total: steps.length, name: steps[step].label })}
        </p>
        <ol className="m-0 flex list-none gap-1 p-0" aria-label={t("work.portal.steps")}>
          {steps.map((s, i) => (
            <li
              key={s.key}
              className="flex min-w-0 flex-1 flex-col gap-1.5"
              aria-current={i === step ? "step" : undefined}
            >
              <span className={`h-1 ${i < step ? "bg-fg" : i === step ? "bg-accent" : "bg-hair"}`} />
              <span className={`min-w-0 text-[12px] break-words ${i === step ? "font-semibold" : "text-muted"}`}>
                <span className="font-mono tabular">{i + 1}</span> <span className="hidden sm:inline">{s.label}</span>
              </span>
            </li>
          ))}
        </ol>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            if (cur === "invio") {
              if (!anyIncomplete && (edit || !blockedNow)) guard(() => (edit ? update : send).mutate());
            } else if (canNext) go(step + 1);
          }}
        >
          <h2 ref={headingRef} tabIndex={-1} className="m-0 text-[20px] font-bold outline-none">
            {steps[step].label}
          </h2>
          {cur === "cosa" && !edit && entry.type === "business_request" && (
            <>
              <GuidedEntry portalEntry={entry.key} />
              <BriefEntry
                portal
                targets={entry.fields.filter(
                  (field) =>
                    !field.visible_when &&
                    entry.steps.some((step) =>
                      step.fields.some((x) => !x.std && x.key === field.key && !x.visible_when),
                    ),
                )}
                onApply={(value, extra) => {
                  setF((x) => appendBrief(x, value));
                  setCustom((x) => appendBriefText(x, extra));
                }}
              />
            </>
          )}
          {cur === "cosa" && (
            <FirstStep entry={entry} f={f} set={set} extra={edit ? undefined : <SimilarBox text={f.title} />} />
          )}
          {cur === "cosa" && <SponsorField entry={entry} f={f} setF={setF} />}
          {cur === "cosa" && !edit && (
            <DraftFiles files={files} setFiles={setFiles} ensureDraft={ensureDraft} draftId={() => idRef.current} />
          )}
          {stepView && (
            <StepBody
              entry={entry}
              step={stepView}
              f={f}
              setF={setF}
              custom={custom}
              setCustom={(k, v) => setCustom((c) => ({ ...c, [k]: v }))}
              units={portal.units}
              myUnit={portal.my_unit}
            />
          )}
          {cur === "invio" && (
            <ReviewStep entry={entry} f={f} custom={custom} units={portal.units} files={edit ? undefined : files} />
          )}
          {cur === "invio" && (!edit || !!edit.send) && (
            <section
              className="flex flex-col gap-1.5 border-l-2 border-hair pl-3"
              aria-label={t("portal.nuova.after.title")}
              data-testid="portale-dopo-invio"
            >
              <h3 className="m-0 text-[14px] font-bold">{t("portal.nuova.after.title")}</h3>
              <ul className="m-0 flex list-disc flex-col gap-0.5 pl-4 text-[13px] text-muted">
                <li>{t("portal.nuova.after.read")}</li>
                <li>{t("portal.nuova.after.follow")}</li>
                <li>{t("portal.nuova.after.fix")}</li>
              </ul>
            </section>
          )}
          {cur === "invio" && needsReply && (
            <label
              className="flex flex-col gap-1 border-l-2 border-flag pl-3"
              data-testid="portale-risposta-rimando-modulo"
            >
              <span className="label text-muted">{t("portal.chiarimento.return.label")}</span>
              <span className="text-[12.5px] text-muted">{t("portal.chiarimento.return.hint")}</span>
              <textarea
                className="field min-h-20"
                maxLength={2000}
                value={reply}
                onChange={(e) => setReply(e.target.value)}
              />
            </label>
          )}
          {cur === "invio" && blockedNow && (
            <div
              role="alert"
              className="flex flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]"
              data-testid="portale-obbligatori"
            >
              <p className="m-0 font-semibold">
                {t("portal.hints.mancano", {
                  cosa: blockers
                    .map((m) =>
                      m === "need" ? entry.desc_label || t("work.portal.sumNeed") : t("work.portal.sumUnit"),
                    )
                    .join(", "),
                })}
              </p>
              <p className="m-0 text-muted">{t("portal.required.required")}</p>
              <div className="flex flex-wrap gap-2">
                {blockers.map((m) => (
                  <button key={m} type="button" className="btn" onClick={() => go(stepOfMissing(entry, m))}>
                    {t("portal.required.vaiAl", {
                      cosa: m === "need" ? entry.desc_label || t("work.portal.sumNeed") : t("work.portal.sumUnit"),
                    })}
                  </button>
                ))}
              </div>
            </div>
          )}
          {cur === "invio" && anyIncomplete && !blockedNow && (
            <p
              role="status"
              className="m-0 border-l-2 border-flag pl-3 text-[13px]"
              data-testid="portale-mancano-risposte"
            >
              {missingAll.length > 0
                ? t("work.catalogo.missingNamed", { cosa: missingAll.join(", ") })
                : t("work.catalogo.missing")}
            </p>
          )}
          {cur === "invio" && ask && (
            <div
              role="alertdialog"
              aria-labelledby="mancano-titolo"
              className="flex flex-col gap-3 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
            >
              <p id="mancano-titolo" className="m-0 font-semibold">
                {t("portal.hints.mancano", {
                  cosa: missing
                    .map((m) =>
                      m === "need" ? entry.desc_label || t("work.portal.sumNeed") : t("work.portal.sumUnit"),
                    )
                    .join(", "),
                })}
              </p>
              <p className="m-0 text-[13px] text-muted">{t("portal.hints.whoReceivesIt")}</p>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => {
                    setAsk(null);
                    go(stepOfMissing(entry, missing[0]));
                  }}
                >
                  {t("portal.hints.completa")}
                </button>
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    const fn = ask;
                    setAsk(null);
                    fn();
                  }}
                >
                  {t("portal.hints.sendAnyway")}
                </button>
              </div>
            </div>
          )}
          <ErrorNote error={send.error ?? update.error ?? updateAndSend.error ?? save.error} />
          <div className="flex flex-wrap items-center gap-2 border-t border-hair pt-4">
            {step > 0 && (
              <button type="button" className="btn" onClick={() => go(step - 1)}>
                {t("work.portal.back")}
              </button>
            )}
            {cur === "invio" && edit ? (
              <>
                {/* «Controlla e invia»: si invia davvero, oppure si salva e si invia più tardi. */}
                {edit.send && (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={
                      updateAndSend.isPending ||
                      update.isPending ||
                      !f.title.trim() ||
                      anyIncomplete ||
                      blockedNow ||
                      (needsReply && !reply.trim())
                    }
                    onClick={() => guard(() => updateAndSend.mutate())}
                  >
                    {updateAndSend.isPending
                      ? t("work.portal.sending")
                      : t("portal.return.saveAndSend", { label: edit.send.label.toLocaleLowerCase() })}
                  </button>
                )}
                <button
                  className={`btn ${edit.send ? "" : "btn-primary"}`}
                  disabled={update.isPending || updateAndSend.isPending || !f.title.trim() || anyIncomplete}
                >
                  {update.isPending
                    ? t("work.portal.saving")
                    : edit.sent
                      ? t("portal.fix.save")
                      : t("portal.return.saveEdit")}
                </button>
              </>
            ) : cur === "invio" ? (
              <button
                className="btn btn-primary"
                disabled={send.isPending || !f.title.trim() || anyIncomplete || blockedNow}
              >
                {send.isPending ? t("work.portal.sending") : t("work.portal.send")}
              </button>
            ) : (
              <button className="btn btn-primary" disabled={!canNext}>
                {t("work.portal.next")}
              </button>
            )}
            {edit ? (
              <button type="button" className="btn" onClick={() => edit.onDone(false)}>
                {t("portal.return.cancelEdit")}
              </button>
            ) : (
              <>
                <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate(step)}>
                  {t("work.portal.saveLater")}
                </button>
                <span className="text-[12px] text-muted" aria-live="polite">
                  {save.isPending
                    ? t("work.portal.saving")
                    : saved
                      ? t("work.portal.draftSaved", { when: ago(saved) })
                      : t("work.portal.autoSave")}
                </span>
              </>
            )}
          </div>
          {cur !== "invio" && !canNext && missingHere.length > 0 && (
            <p role="status" className="m-0 text-[13px] text-muted" data-testid="portale-manca-avanti">
              {t("work.portal.nextNeeds", { cosa: missingHere.join(", ") })}
            </p>
          )}
          {!edit && (
            <Link to="/portal" className="touch-44 self-start text-[12px] text-muted underline">
              {t("work.portal.backToPortal")}
            </Link>
          )}
        </form>
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// La richiesta vista dal richiedente

/** «Perché è tornata da te» (o la motivazione dell'esito): il commento dell'ultimo passaggio di fase. */
function ReturnedBox({ note, editing = false }: { note: NonNullable<PortalRequest["returned"]>; editing?: boolean }) {
  const t = useT();
  const title = note.kind === "back" ? t("portal.return.whyBack") : t("portal.return.whyOutcome", { phase: note.to });
  return (
    <section aria-label={title} className="flex flex-col gap-2 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4">
      <h2 className="m-0 text-[17px] font-bold">{title}</h2>
      <blockquote className="m-0 text-[15px]">
        <Markdown text={note.comment} />
      </blockquote>
      <span className="text-[12.5px] text-muted">
        {note.by
          ? t("portal.return.byWhen", { name: note.by, when: date(note.at), from: note.from })
          : t("portal.return.when", { when: date(note.at), from: note.from })}
      </span>
      {note.kind === "back" && !editing && <span className="text-[13px]">{t("portal.return.whatNow")}</span>}
    </section>
  );
}

/** «Non mi serve più»: ritira subito con la conferma, oppure chiede di chiuderla a chi la segue. */
function WithdrawBox({ r, onDone }: { r: PortalRequest; onDone: () => void }) {
  const t = useT();
  const w = r.withdraw!;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: async () => {
      if (w.mode === "now") await api.transition(r.id, w.to!, text.trim() || undefined);
      else await reportApi.askClose(r.key, text.trim());
    },
    onSuccess: () => {
      setOpen(false);
      setText("");
      onDone();
    },
  });
  const required = w.mode === "ask" || !!w.comment_required;
  const who = w.decider;
  if (w.mode === "ask" && w.pending) {
    return (
      <div
        className="flex max-w-2xl flex-col gap-1 border-l-2 border-flag pl-3 text-[14px]"
        data-testid="ritiro-chiesto"
      >
        <span>{t("requesterWithdrawal.pending", { when: date(w.pending.at), who })}</span>
        <span className="text-[12.5px] text-muted">
          {t("requesterWithdrawal.pendingReason", { reason: w.pending.reason })}
        </span>
      </div>
    );
  }
  return (
    <div className="flex max-w-2xl flex-col gap-2" data-testid="ritiro">
      {w.mode === "ask" && w.last?.answer === "declined" && (
        <p className="m-0 border-l-2 border-hair pl-3 text-[13px]" data-testid="ritiro-risposta">
          {w.last.answered_by
            ? t("requesterWithdrawal.declined", { who: w.last.answered_by, note: w.last.answer_note ?? "" })
            : t("requesterWithdrawal.declinedNoBy", { note: w.last.answer_note ?? "" })}
        </p>
      )}
      {!open ? (
        <button
          type="button"
          className="btn min-h-[44px] self-start md:min-h-0"
          onClick={() => setOpen(true)}
          data-testid="ritiro-apri"
        >
          {t("requesterWithdrawal.button")}
        </button>
      ) : (
        <form
          className="flex flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t(w.mode === "now" ? "requesterWithdrawal.now.title" : "requesterWithdrawal.ask.title")}
          onSubmit={(e) => {
            e.preventDefault();
            if (!required || text.trim()) m.mutate();
          }}
        >
          <h3 className="m-0 text-[14px] font-semibold">
            {t(w.mode === "now" ? "requesterWithdrawal.now.title" : "requesterWithdrawal.ask.title")}
          </h3>
          <p className="m-0 text-[13px]">
            {w.mode === "now"
              ? t("requesterWithdrawal.now.what", { to: w.to ?? "" })
              : t("requesterWithdrawal.ask.what", { who })}
          </p>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">
              {t(
                w.mode === "ask"
                  ? "requesterWithdrawal.ask.why"
                  : required
                    ? "requesterWithdrawal.now.whyRequired"
                    : "requesterWithdrawal.now.why",
              )}
            </span>
            <textarea
              className="field min-h-16"
              required={required}
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary min-h-[44px] md:min-h-0"
              disabled={m.isPending || (required && !text.trim())}
            >
              {t(w.mode === "now" ? "requesterWithdrawal.now.confirm" : "requesterWithdrawal.ask.confirm")}
            </button>
            <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
              {t("requesterWithdrawal.cancel")}
            </button>
          </div>
          <ErrorNote error={m.error} />
        </form>
      )}
    </div>
  );
}

/** «Sollecita»: un avviso a chi segue la richiesta, con un messaggio facoltativo, al massimo uno al giorno. */
function NudgeBox({ r, onDone }: { r: PortalRequest; onDone: () => void }) {
  const t = useT();
  const n = r.nudge!;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: () => reportApi.nudge(r.key, text.trim()),
    onSuccess: () => {
      setOpen(false);
      setText("");
      onDone();
    },
  });
  const wait = n.last && Date.now() - new Date(n.last).getTime() < 86_400_000;
  if (wait)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="sollecito-fatto">
        {t("portal.nudge.done", { when: ago(n.last!) })}
      </p>
    );
  if (!open) {
    return (
      <button
        type="button"
        className="btn min-h-[44px] self-start md:min-h-0"
        onClick={() => setOpen(true)}
        data-testid="sollecita-apri"
      >
        {t("portal.nudge.button")}
      </button>
    );
  }
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("portal.nudge.title")}
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("portal.nudge.title")}</h3>
      <p className="m-0 text-[13px]">{t("portal.nudge.what", { who: n.to.join(", ") })}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portal.nudge.message")}</span>
        <textarea className="field min-h-16" maxLength={1000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending}>
          {t("portal.nudge.confirm")}
        </button>
        <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
          {t("requesterWithdrawal.cancel")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

/** «da 12 giorni» accanto al passo corrente. */
function daysSince(t: ReturnType<typeof useT>, iso: string): string {
  const days = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
  return days === 0 ? t("portal.chiarimento.path.today") : t("portal.chiarimento.path.since", { count: days });
}

export function PortalRequestPage({ refKey, justSent }: { refKey: string; justSent?: boolean }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const qc = useQueryClient();
  const decisions = useToDecide();
  const questions = useQuestionsForMe();
  const portalOnly = useMe().data?.active_tenant?.member_type === "requester";
  const req = useQuery({ queryKey: ["portal-request", refKey], queryFn: () => reportApi.portalRequest(refKey) });
  const [comment, setComment] = useState("");
  const [editing, setEditing] = useState(false);
  const [edited, setEdited] = useState(false);
  const [corrected, setCorrected] = useState(false);
  const [sent, setSent] = useState(false);
  // «Riprendi» riporta in Bozza e va reinviata a mano: prima si legge e si conferma.
  const [resuming, setResuming] = useState<string | null>(null);
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: !!req.data?.edit });
  const act = useMutation({
    mutationFn: ({ to, comment }: { to: string; comment?: string }) => api.transition(req.data!.id, to, comment),
    onSuccess: () => {
      setComment("");
      // Dopo un passaggio (l'invio) «Modifiche salvate. Quando è pronta, inviala.» non vale più.
      setEdited(false);
      qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
      qc.invalidateQueries({ queryKey: ["portal"] });
    },
  });
  // se la richiesta non si apre nel portale ma la persona la vede in Regia, lo si dice, con il collegamento.
  const missing = req.error instanceof ApiError && req.error.status === 404;
  const inRegia = useQuery({
    queryKey: ["portal-request-regia", refKey],
    queryFn: () => api.element(refKey),
    enabled: missing,
    retry: false,
  });
  // A ogni cambiamento in azienda la richiesta si rilegge, e intanto il suo errore sparisce: la pagina resta com'è, con la conferma
  // aperta o il motivo che la persona sta scrivendo.
  const notFound = missing || (!req.data && !req.error && inRegia.isFetched);
  if (missing && !inRegia.isFetched) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  // Un link a /e viene riportato qui dalla shell del portale. Per un progetto
  // si decide sul posto usando esclusivamente i passi restituiti dalla propria posta.
  const element = inRegia.data?.element;
  const hasSteps = !!inRegia.data?.transitions.length;
  const assigned = decisions.data?.find((i) => i.element_key === refKey && i.element_type === "project");
  if (portalOnly && notFound && (element?.type === "project" || assigned)) {
    return (
      <div className="flex max-w-3xl flex-col gap-4 px-4 py-6 md:px-7" data-testid="portale-firme-progetto">
        <header className="flex flex-col gap-1">
          <span className="label text-muted">{t("portal.decisioni.project", { key: refKey })}</span>
          <h1 className="m-0 break-words text-[24px] font-bold">{element?.title ?? assigned?.title}</h1>
          {element?.state && <span className="text-muted">{phaseName(element.state)}</span>}
        </header>
        {inRegia.data && <ProjectStepsBox key={`passi-${refKey}`} detail={inRegia.data} />}
        <ToDecideRequest
          key={refKey}
          refKey={refKey}
          project={inRegia.isSuccess ? (hasSteps ? "quiet" : "alone") : "quiet"}
        />
        <Link to="/portal" className="touch-44 inline-flex items-center self-start text-accent underline">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  // Non dipende dall'errore: mentre la richiesta si rilegge la pagina resta, con la risposta che la persona sta scrivendo.
  if (portalOnly && !req.data && element && element.type !== "project" && !assigned)
    return <QuestionsOnly refKey={refKey} title={element.title} />;
  if (notFound && inRegia.data) {
    return (
      <div className="flex flex-col gap-4 px-4 py-6 md:px-7">
        <FromRegia refKey={refKey} />
        <Link to="/portal" className="text-accent underline max-md:py-2">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  if (req.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={req.error} />
        <Link to="/portal" className="text-accent underline max-md:py-2">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  if (!req.data) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  const r = req.data;
  const project = r.project?.progress;
  const active =
    project && !["cancelled", "done"].includes(project.state_category) && !["cancelled", "done"].includes(r.category)
      ? project
      : null;
  const phase = active && currentPhase(active.phases);
  const focus = portalPriority(
    !!decisions.data?.some((i) => i.element_key === r.key),
    !!r.returned ||
      r.clarifications.some((c) => c.kind === "ask" && !c.answered_at) ||
      !!questions.data?.some((i) => i.key === r.key),
    r.asks,
    !!active,
  );
  const needsComment = r.actions.some((a) => a.comment_required);
  // Respinta, ritirata, annullata: com'è finita sta in una frase sola nello stato (non in un riquadro a parte).
  const ended = r.category === "cancelled" && !!r.outcome;
  const awaited = r.category !== "done" && r.category !== "cancelled" && r.path[0]?.state !== "current";
  const editEntry = r.edit && portal.data?.entries.find((e) => e.key === r.edit!.entry);
  // Il passaggio in avanti che la invia («Invia»): il modulo di modifica lo offre all'ultimo passo.
  const sendAction = r.actions.find(
    (a) => a.to === r.path.find((p) => p.state === "todo")?.name && !a.comment_required && !a.blocked,
  );
  // rimandata in bozza con una domanda, il reinvio passa dalla risposta (obbligatoria).
  const replyToSend = r.returned?.kind === "back" && !!r.edit && !!sendAction;
  if (editing && r.edit && portal.data && editEntry) {
    return (
      <Wizard
        entry={editEntry}
        portal={portal.data}
        draft={{
          title: r.edit.title,
          data: { ...r.edit.data, ...(r.edit.sponsor_name ? { sponsor_name: r.edit.sponsor_name } : {}) },
        }}
        edit={{
          key: r.key,
          id: r.id,
          version: r.edit.version,
          returned: r.returned,
          sent: r.edit.sent,
          send: sendAction && !r.edit.sent ? { to: sendAction.to, label: sendAction.label } : undefined,
          onDone: (saved, sent) => {
            setEditing(false);
            if (saved) {
              // Inviata: il messaggio «Quando è pronta, inviala» non ha più senso; corretta dopo l'invio, nemmeno.
              setCorrected(!!r.edit?.sent);
              setEdited(!sent && !r.edit?.sent);
              setSent(!!sent);
              qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
              qc.invalidateQueries({ queryKey: ["portal"] });
            }
            window.scrollTo(0, 0);
          },
        }}
      />
    );
  }
  return (
    <article className="flex flex-col" aria-label={`${r.key} ${r.title}`}>
      <PortalHeader path={`${t("work.portal.path")} / ${r.key}`} title={r.title}>
        {(justSent || sent) && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("work.portal.justSent")}
          </p>
        )}
        {edited && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("portal.return.edited")}
          </p>
        )}
        {corrected && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="correzione-salvata">
            {t("portal.fix.saved")}
          </p>
        )}
        {r.my_role && (
          <p className="m-0 max-w-2xl text-[13px] text-muted" data-testid="portale-sola-lettura">
            {t("portal.chiarimento.readOnly", { role: r.my_role })}
          </p>
        )}
      </PortalHeader>
      <div className="grid max-w-5xl grid-cols-1 gap-8 px-4 pb-12 md:px-7 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="flex min-w-0 flex-col gap-7">
          <ToDecideRequest refKey={r.key} />
          <OpenQuestions r={r} />
          {focus === "documenti" && <DocsToDo asks={r.asks} />}
          <PortalSendbackDecision refKey={r.key} ended={ended} />
          {!ended && <MoneyAsks refKey={r.key} />}
          {r.returned && !ended && <ReturnedBox note={r.returned} />}
          <section className="flex flex-col gap-3" aria-label={t("work.portal.status")}>
            <SectionTitle>{t("work.portal.status")}</SectionTitle>
            {/* Una frase sola: com'è finita, dove si è fermata, quando e perché (niente riquadro in alto e testo doppio sotto). */}
            {ended && r.outcome ? (
              <div className="flex flex-col gap-1" data-testid="portale-esito">
                <p className="m-0 text-[18px] leading-snug font-semibold">
                  {r.outcome.from
                    ? t("portal.esito.in", {
                        phase: phaseName(r.phase),
                        from: phaseName(r.outcome.from),
                        when: date(r.outcome.at),
                      })
                    : t("portal.esito.noFrom", { phase: phaseName(r.phase), when: date(r.outcome.at) })}
                </p>
                {r.outcome.comment && (
                  <div className="max-w-2xl border-l-2 border-hair pl-3 text-[15px]">
                    <span className="label text-muted">{t("portal.esito.reason")}</span>
                    <Markdown text={r.outcome.comment} />
                  </div>
                )}
                {r.continues_in && (
                  <Link
                    to="/portal/requests/$key"
                    params={{ key: r.continues_in.key }}
                    className="self-start text-accent underline"
                    title={t("portal.esito.continuesTitle", { key: r.continues_in.key, title: r.continues_in.title })}
                    data-testid="portale-continua-in"
                  >
                    {t("portal.esito.continues", { key: r.continues_in.key })}
                  </Link>
                )}
              </div>
            ) : (
              <p className="m-0 text-[18px] leading-snug">
                <span className="font-semibold">{phaseName(r.phase)}.</span>{" "}
                {active
                  ? phase
                    ? t("portal.azione.fase", { key: active.key, fase: phase.name })
                    : t("portal.azione.stato", { key: active.key, state: phaseName(active.state) })
                  : r.text}
              </p>
            )}
            {r.campaign && !ended && <CampaignDecision r={r.campaign} />}
            {r.delivered && (
              <dl
                className="m-0 flex max-w-2xl flex-col text-[14px]"
                aria-label={t("portal.delivered.title")}
                data-testid="portale-consegnato"
              >
                <dt className="label mb-1 text-muted">{t("portal.delivered.title")}</dt>
                {r.delivered.project && (
                  <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                    <dd className="m-0 text-muted">{t("portal.delivered.project")}</dd>
                    <dd className="m-0 break-words">
                      <span className="font-mono text-[12.5px] text-accent">{r.delivered.project.key}</span>{" "}
                      {r.delivered.project.title}
                    </dd>
                  </div>
                )}
                {r.delivered.release && (
                  <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                    <dd className="m-0 text-muted">{t("portal.delivered.release")}</dd>
                    <dd className="m-0 break-words">
                      {r.delivered.released_at
                        ? t("portal.delivered.releaseDate", {
                            version: r.delivered.release,
                            when: date(r.delivered.released_at),
                          })
                        : t("portal.delivered.releaseNoDate", { version: r.delivered.release })}
                    </dd>
                  </div>
                )}
              </dl>
            )}
            <ol className="m-0 flex list-none flex-col gap-0 p-0">
              {r.path.map((s, i) => (
                <li key={s.name} className="grid grid-cols-[22px_minmax(0,1fr)] items-center gap-2 py-1">
                  <span
                    aria-hidden="true"
                    className={`flex size-[18px] items-center justify-center border font-mono text-[10px] tabular ${
                      s.state === "done"
                        ? "border-fg bg-fg text-bg"
                        : s.state === "current"
                          ? "border-accent bg-accent text-accent-fg"
                          : s.state === "stopped"
                            ? "border-flag bg-flag text-bg"
                            : "border-hair text-muted"
                    }`}
                  >
                    {i + 1}
                  </span>
                  <span
                    className={
                      s.state === "current" || s.state === "stopped"
                        ? "font-semibold"
                        : s.state === "done"
                          ? ""
                          : "text-muted"
                    }
                  >
                    {phaseName(s.name)}
                    <span className="sr-only">
                      {s.state === "done"
                        ? ` ${t("work.portal.done")}`
                        : s.state === "current"
                          ? ` ${t("work.portal.now")}`
                          : s.state === "stopped"
                            ? ` ${t("portal.esito.stoppedHere")}`
                            : ""}
                    </span>
                    {s.state === "stopped" && (
                      <span className="ml-2 text-[12px] font-normal text-flag" aria-hidden="true">
                        {t("portal.esito.stoppedHere")}
                      </span>
                    )}
                    {s.at &&
                      (s.state === "done" ||
                        s.state === "stopped" ||
                        (s.state === "current" && r.category === "done")) && (
                        <span className="ml-2 font-mono text-[12px] font-normal text-muted tabular">{date(s.at)}</span>
                      )}
                    {s.at && s.state === "current" && r.category !== "done" && (
                      <span className="ml-2 text-[12px] font-normal text-muted">{daysSince(t, s.at)}</span>
                    )}
                  </span>
                </li>
              ))}
            </ol>
            {!active && r.next_step && (
              <p className="m-0 border-l-2 border-accent pl-3">
                <span className="label text-muted">{t("work.portal.nextStep")}</span>
                <br />
                {r.next_step}
                {focus === "percorso" && decisions.isSuccess && r.next_ask && (
                  <>
                    <br />
                    <span className="label text-muted">{t("portal.chiarimento.nextAsk")}</span>
                    <br />
                    {r.next_ask}
                  </>
                )}
              </p>
            )}
            {r.edit && (
              <div className="flex flex-col gap-1.5">
                <button
                  type="button"
                  className="btn btn-primary self-start"
                  disabled={!editEntry}
                  onClick={() => setEditing(true)}
                  data-testid="portale-correggi"
                >
                  {r.edit.sent ? t("portal.fix.button") : t("portal.return.edit")}
                </button>
                <span className="text-[12.5px] text-muted">
                  {r.edit.sent ? t("portal.fix.hint") : t("portal.return.editHint")}
                </span>
              </div>
            )}
            {replyToSend && (
              <ReturnReply
                r={r}
                sendTo={sendAction!.to}
                onDone={() => {
                  setEdited(false);
                  qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
                  qc.invalidateQueries({ queryKey: ["portal"] });
                }}
              />
            )}
            {r.actions.filter((a) => !(replyToSend && a.to === sendAction!.to)).length > 0 && (
              <div className="flex flex-col gap-2">
                {needsComment && (
                  <label className="flex flex-col gap-1">
                    <span className="label text-muted">{t("work.portal.reason")}</span>
                    <textarea className="field min-h-16" value={comment} onChange={(e) => setComment(e.target.value)} />
                  </label>
                )}
                <div className="flex flex-wrap gap-2">
                  {r.actions
                    .filter((a) => !(replyToSend && a.to === sendAction!.to))
                    .map((a) => (
                      <button
                        key={a.to}
                        className={`btn ${a.to === r.path.find((p) => p.state === "todo")?.name ? "btn-primary" : ""}`}
                        disabled={act.isPending || !!a.blocked || (a.comment_required && !comment.trim())}
                        title={a.blocked}
                        onClick={() =>
                          r.category === "cancelled"
                            ? setResuming(a.to)
                            : act.mutate({ to: a.to, comment: a.comment_required ? comment : undefined })
                        }
                      >
                        {a.label}
                      </button>
                    ))}
                </div>
                {/* un pulsante spento dice perché, con i nomi dei campi. */}
                {r.actions
                  .filter((a) => !(replyToSend && a.to === sendAction!.to) && !!a.blocked)
                  .map((a) => (
                    <p
                      key={a.to}
                      className="m-0 max-w-2xl text-[13px] text-muted"
                      data-testid="portale-azione-bloccata"
                    >
                      {a.missing && a.missing.length > 0
                        ? r.path[0]?.state === "current" && a.to === r.path[1]?.name
                          ? t("portal.azione.missingSubmission", { fields: a.missing.join(", ") })
                          : t("portal.azione.manca", { label: a.label, fields: a.missing.join(", ") })
                        : t("portal.azione.blocked", { label: a.label, why: (a.blocked ?? "").replace(/\.$/, "") })}
                    </p>
                  ))}
                {resuming && (
                  <div
                    className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
                    data-testid="riprendi-conferma"
                  >
                    <p className="m-0 text-[13px]">{t("requesterWithdrawal.resume.what")}</p>
                    <div className="flex flex-wrap gap-2">
                      <button
                        className="btn btn-primary min-h-[44px] md:min-h-0"
                        disabled={act.isPending}
                        onClick={() => act.mutate({ to: resuming }, { onSuccess: () => setResuming(null) })}
                      >
                        {t("requesterWithdrawal.resume.confirm")}
                      </button>
                      <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setResuming(null)}>
                        {t("requesterWithdrawal.cancel")}
                      </button>
                    </div>
                  </div>
                )}
                <ErrorNote error={act.error} />
              </div>
            )}
            {r.withdraw && !r.edit && r.path.findIndex((x) => x.state === "current") >= 1 && <CorrectionBox r={r} />}
            {r.withdraw && (
              <WithdrawBox
                r={r}
                onDone={() => {
                  qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
                  qc.invalidateQueries({ queryKey: ["portal"] });
                }}
              />
            )}
          </section>
          <PortalProjectView r={r} />
          {focus !== "documenti" && <DocsToDo asks={r.asks} />}
          <QuestionHistory items={r.clarifications} />
          {r.description && (
            <section className="flex flex-col gap-2" aria-label={t("work.portal.theRequest")}>
              <SectionTitle>{t("work.portal.theNeed")}</SectionTitle>
              <div className="leading-relaxed">
                <Markdown text={r.description} />
              </div>
            </section>
          )}
          <Comments refKey={r.key} />
          <Attachments refKey={r.key} />
        </div>
        <aside className="flex flex-col gap-6" aria-label={t("work.portal.summary")}>
          {/* «La prenderà in carico» vale solo tra l'invio e la conclusione: in bozza e a cose fatte non c'è nessuno da aspettare. */}
          {(r.followed_by.length > 0 || r.sponsor_note || awaited) && (
            <section className="flex flex-col gap-2">
              <SectionTitle>{t("work.portal.followers")}</SectionTitle>
              {r.sponsor_note && (
                <p className="m-0 text-[12.5px] text-muted" data-testid="sponsor-note">
                  {r.sponsor_note}
                  {r.edit && editEntry?.sponsor === "requester" && ` ${t("portal.return.sponsorYou")}`}
                </p>
              )}
              {r.followed_by.length === 0 ? (
                awaited && <p className="m-0 text-[12.5px] text-muted">{t("work.portal.noFollowers")}</p>
              ) : (
                <dl className="m-0 flex flex-col">
                  {r.followed_by.map((p, i) => (
                    <div key={i} className="flex flex-col border-b border-hair py-1.5">
                      <dt className="text-[12px] text-muted">{p.role}</dt>
                      <dd className="m-0 font-semibold">{p.name}</dd>
                      {p.group && p.contacts.length > 0 && (
                        <dd className="m-0 mt-0.5 text-[12px] text-muted">{t("portal.chiarimento.followers.group")}</dd>
                      )}
                      {p.contacts.map((c, j) => (
                        <dd key={j} className="m-0 text-[13px] break-words">
                          {p.group && <span>{c.name} · </span>}
                          {c.email ? (
                            <a
                              href={`mailto:${c.email}`}
                              className="text-accent underline"
                              aria-label={t("portal.chiarimento.followers.write", { name: c.name })}
                            >
                              {c.email}
                            </a>
                          ) : (
                            <span className="text-muted">
                              {p.group ? t("portal.chiarimento.followers.noEmail") : ""}
                            </span>
                          )}
                        </dd>
                      ))}
                    </div>
                  ))}
                </dl>
              )}
              {r.nudge && (
                <NudgeBox
                  r={r}
                  onDone={() => {
                    qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
                  }}
                />
              )}
            </section>
          )}
          <section className="flex flex-col gap-2">
            <SectionTitle>{t("work.portal.data")}</SectionTitle>
            <dl className="m-0 flex flex-col text-[13px]">
              {[
                [t("work.portal.code"), r.key],
                [t("work.portal.type"), r.type_name],
                [t("work.portal.opened"), date(r.created_at)],
                [t("work.portal.updatedLabel"), ago(r.updated_at)],
                ...r.data.map((x) => [x.label, x.value]),
              ].map(([k, v]) => (
                <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                  <dt className="text-muted">{k}</dt>
                  <dd className="m-0 break-words">{v.includes("**") ? <Markdown text={v} /> : v}</dd>
                </div>
              ))}
            </dl>
          </section>
          <Link to="/portal" className="text-[12.5px] text-accent underline max-md:py-2">
            {t("work.portal.allMine")}
          </Link>
        </aside>
      </div>
    </article>
  );
}
