import { GuidedEntry } from "./GuidedEntry";
import { BriefEntry, appendBrief, appendBriefText } from "./BriefEntry";
// Portale del richiedente (demand.md §14 D01, §16 decisione 7; piano, passo 14; ondata 3: catalogo).
// Semplice e accogliente ma sobrio: un catalogo di voci (carte con ricerca), ognuna con il suo modulo a passi e la
// bozza salvata sul server; le mie richieste con la fase spiegata in parole semplici, il prossimo passo, chi la
// segue, i commenti e gli allegati per i chiarimenti. Il modulo di ogni voce si disegna in Configurazione → Portale.
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CampagnaFascia } from "./campagne/Fascia";
import { ApiError, api } from "../api";
import { defaultsOf, payloadOf } from "../fields";
import { Markdown } from "../markdown";
import { catalogApi, type EntryView } from "../portalCatalogApi";
import {
  reportApi,
  type MyRequest,
  type Portal,
  type PortalDraft,
  type PortalDraftFile,
  type PortalRequest,
} from "../reportApi";
import { useMe } from "../shell";
import { ErrorNote, SectionTitle, ago, date, Loading } from "../ui";
import { Attachments, Comments } from "./Collaboration";
import {
  CatalogIcon,
  EMPTY,
  FirstStep,
  ReviewStep,
  missingForSend,
  requiredForSend,
  stepOfMissing,
  SponsorField,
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
import { DraftFiles } from "./PortalAllegati";
import { useT } from "../i18n/react";
import { currentPhase } from "./progetti/faseCorrente";
import { prioritaPortale } from "./portalPriorita";
import { DaDecidereHome, DaDecidereRichiesta, useDaDecidere } from "./PortalDecisioni";
import { PortalRitornoDecisione } from "./PortalRitornoDecisione";
import { PortalProgetto } from "./PortalProgetto";
import { DocumentiDaScrivere } from "./PortalDocumenti";
import { CorrectionBox, DocsToDo, FromRegia, OpenQuestions, QuestionHistory, ReturnReply } from "./PortalChiarimenti";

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
  // Il server apre il portale a chi può scrivere o ha portal.submit: un Lettore non può aprire richieste, ma può
  // dover decidere su quelle di altri («Da decidere» usa la posta delle approvazioni, aperta a tutti).
  const perms = me?.active_tenant?.permissions;
  const canSubmit = !perms || perms.includes("*") || perms.includes("element.write") || perms.includes("portal.submit");
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: canSubmit });
  const p = portal.data;
  const returned = p?.requests.filter(waitsForMe) ?? [];
  const drafts = p?.requests.filter(isDraftRequest) ?? [];
  const requests = p?.requests.filter((r) => !waitsForMe(r) && !isDraftRequest(r)) ?? [];
  const draftCount = (p?.drafts.length ?? 0) + drafts.length;
  const first = me?.display_name.split(/\s+/)[0] ?? "";
  return (
    <>
      <PortalHeader
        path={t("lavoro.portal.path")}
        title={first ? t("lavoro.portal.hello", { name: first }) : t("lavoro.portal.title")}
      >
        {p?.welcome ? (
          <div className="max-w-2xl text-[15px] leading-relaxed">
            <Markdown text={p.welcome} />
          </div>
        ) : (
          <p className="m-0 max-w-2xl text-[15px] text-muted">{t("lavoro.portal.intro")}</p>
        )}
      </PortalHeader>
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7">
        <ErrorNote error={portal.error} />
        {p && (
          <nav className="ux-jumps" aria-label={t("lavoro.portal.path")}>
            {returned.length > 0 && (
              <a href="#risposte-portale">
                {t("lavoro.portal.returnedTitle")} <span>{returned.length}</span>
              </a>
            )}
            {p.entries.length > 0 && (
              <a href="#catalogo-portale">
                {t("ux.new")} <span aria-hidden="true">↓</span>
              </a>
            )}
            <a href="#richieste-portale">
              {t("lavoro.portal.myRequests")} <span>{requests.length}</span>
            </a>
            {draftCount > 0 && (
              <a href="#bozze-portale">
                {t("lavoro.portal.drafts")} <span>{draftCount}</span>
              </a>
            )}
          </nav>
        )}
        {canSubmit && p?.entries.some((x) => x.type === "business_request") && <GuidedEntry portalEntry="" />}
        {canSubmit && <CampagnaFascia />}
        {!canSubmit && (
          <section
            className="flex max-w-[70ch] flex-col gap-1"
            aria-label={t("shell.ritocchi.portale.soloLettura.title")}
            data-testid="portale-solo-lettura"
          >
            <h2 className="m-0 text-[17px] font-bold">{t("shell.ritocchi.portale.soloLettura.title")}</h2>
            <p className="m-0 text-muted">{t("shell.ritocchi.portale.soloLettura.testo")}</p>
          </section>
        )}
        {/* Le approvazioni che aspettano la sua decisione (è sponsor): prima di tutto (verifica Voltaria, G8). */}
        <DaDecidereHome />
        {/* I documenti del piano di cui è autrice (per esempio i requisiti di business): li scrive da qui. */}
        <DocumentiDaScrivere />
        {/* Le richieste rimandate a chi le ha aperte vengono prima di tutto: aspettano lui. */}
        {returned.length > 0 && <Returned items={returned} />}
        {p && <Catalog portal={p} />}
        {p && draftCount > 0 && <Drafts drafts={p.drafts} requests={drafts} entries={p.entries} />}
        {p && <MyRequests items={requests} />}
      </div>
    </>
  );
}

/** Aspetta chi l'ha aperta: rimandata indietro, oppure con una domanda senza risposta (C12). */
const waitsForMe = (r: MyRequest) => !!r.returned || !!r.asked;
/** La richiesta già creata ma ancora nella prima fase (bozza): sta con le bozze, non tra le richieste (C2). */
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
  if (portal.entries.length === 0) return <p className="m-0 text-muted">{t("lavoro.portal.noTypes")}</p>;
  return (
    <section
      id="catalogo-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-4"
      aria-label={t("portale.home.choose")}
    >
      <SectionTitle>{t("portale.home.choose")}</SectionTitle>
      {portal.entries.length >= CATALOG_SEARCH_FROM && (
        <input
          type="search"
          className="field max-w-md"
          aria-label={t("lavoro.catalogo.search")}
          placeholder={t("lavoro.catalogo.searchPlaceholder")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      )}
      {shown.length === 0 && (
        <p role="status" className="m-0 text-muted">
          {t("lavoro.catalogo.noMatch", { text: search.trim() })}
        </p>
      )}
      {groups.map((cat) => (
        <div key={cat} className="flex flex-col gap-2">
          {groups.length > 1 && <h3 className="label m-0 text-muted">{cat || t("lavoro.catalogo.other")}</h3>}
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
        to="/portale/nuova"
        search={{ tipo: entry.key }}
        aria-label={t("lavoro.catalogo.startNamed", { name: entry.label })}
        className="btn btn-primary self-start no-underline"
      >
        {t("lavoro.portal.start")}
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
      aria-label={t("lavoro.portal.drafts")}
    >
      <SectionTitle
        aside={<span className="font-mono text-[11.5px] text-muted tabular">{drafts.length + requests.length}</span>}
      >
        {t("lavoro.portal.draftsToFinish")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {drafts.map((d) => (
          <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="min-w-0 font-semibold break-words">{d.title || t("lavoro.portal.untitled")}</span>
              <span className="text-[12px] text-muted">
                {entries.find((x) => x.key === d.entry)?.label ?? d.type} ·{" "}
                {t("lavoro.portal.saved", { when: ago(d.updated_at) })}
              </span>
            </span>
            <Link to="/portale/nuova" search={{ tipo: d.entry, bozza: d.id }} className="btn no-underline">
              {t("lavoro.portal.resume")}
            </Link>
            <button
              className="touch-44 text-[12px] text-muted underline hover:text-danger"
              onClick={() => window.confirm(t("lavoro.portal.confirmDelete")) && remove.mutate(d.id)}
            >
              {t("lavoro.portal.delete")}
            </button>
          </li>
        ))}
        {/* La richiesta già creata e ancora da inviare (per esempio ripresa dopo un ritiro): è una bozza anche lei. */}
        {requests.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="min-w-0 font-semibold break-words">{r.title}</span>
              <span className="text-[12px] text-muted">
                {t("portale.home.draftRequest", { key: r.key })} ·{" "}
                {t("lavoro.portal.updated", { when: ago(r.updated_at) })}
              </span>
            </span>
            <Link to="/portale/richieste/$key" params={{ key: r.key }} className="btn no-underline">
              {t("lavoro.portal.resume")}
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
      aria-label={t("lavoro.portal.returnedTitle")}
      data-testid="portale-tornate"
    >
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
        {t("lavoro.portal.returnedTitle")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col gap-2 p-0">
        {items.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center gap-3 border-l-[3px] border-flag bg-sel/40 px-3 py-2.5">
            <span className="flex min-w-0 flex-1 basis-60 flex-col gap-0.5">
              <span className="text-[12px] font-semibold text-flag">
                {r.asked && !r.returned ? t("portale.home.askedTag") : t("lavoro.portal.returnedTag")}
              </span>
              <span className="flex items-baseline gap-2">
                <span className="shrink-0 font-mono text-[12px] text-accent">{r.key}</span>
                <span className="min-w-0 text-[15px] font-semibold break-words">{r.title}</span>
              </span>
              <span className="text-[12px] text-muted">
                {t("lavoro.portal.updated", { when: ago(r.updated_at) })}
                {r.comments > 0 && ` · ${t("lavoro.portal.comments", { count: r.comments })}`}
              </span>
            </span>
            <Link
              to="/portale/richieste/$key"
              params={{ key: r.key }}
              className="btn btn-primary touch-44 no-underline"
              aria-label={
                r.asked && !r.returned
                  ? t("portale.home.answerNamed", { title: r.title })
                  : t("lavoro.portal.returnedOpenNamed", { title: r.title })
              }
            >
              {r.asked && !r.returned ? t("portale.home.answer") : t("lavoro.portal.returnedOpen")}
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
        to="/portale/richieste/$key"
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
              {r.role && <span className="font-semibold text-fg">{t("portale.home.myRole", { role: r.role })} · </span>}
              {t("lavoro.portal.updated", { when: ago(r.updated_at) })}
              {r.comments > 0 && ` · ${t("lavoro.portal.comments", { count: r.comments })}`}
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
      aria-label={t("lavoro.portal.myRequests")}
    >
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>}>
        {t("lavoro.portal.myRequests")}
      </SectionTitle>
      {items.length === 0 ? (
        <p className="m-0 text-muted">{t("lavoro.portal.noneSent")}</p>
      ) : (
        <>
          {open.length > 0 ? (
            <ul className="m-0 flex list-none flex-col p-0">{visible.map(row)}</ul>
          ) : (
            <p className="m-0 text-muted">{t("portale.home.noneOpen")}</p>
          )}
          {open.length > REQUESTS_IN_VIEW && (
            <button
              type="button"
              className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
              aria-expanded={showAll}
              onClick={() => setShowAll(!showAll)}
            >
              {showAll ? t("portale.home.showFewer") : t("portale.home.showAll", { count: open.length })}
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
                {showClosed ? t("portale.home.hideClosed") : t("portale.home.showClosed", { count: closed.length })}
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

/** «Richieste simili già aperte»: si cerca mentre si scrive il titolo (con una pausa); «È questa» aggiunge un voto e un commento. */
function SimilarBox({ text }: { text: string }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [typed, setTyped] = useState(text);
  const [no, setNo] = useState<string[]>([]);
  useEffect(() => {
    const id = window.setTimeout(() => setTyped(text), 400);
    return () => window.clearTimeout(id);
  }, [text]);
  const q = typed.trim();
  const found = useQuery({
    queryKey: ["portal", "similar", q],
    queryFn: () => reportApi.similar(q),
    enabled: q.length >= 8,
    staleTime: 30_000,
  });
  const support = useMutation({
    mutationFn: (key: string) => catalogApi.support(key, t("lavoro.catalogo.supportText")),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["portal"] });
      navigate({ to: "/portale/richieste/$key", params: { key: r.key } });
    },
  });
  const items = (q.length >= 8 ? (found.data?.items ?? []) : []).filter((r) => !no.includes(r.key));
  if (items.length === 0) return null;
  return (
    <section aria-label={t("dafare.portal.similarTitle")} className="flex flex-col gap-2 border border-hair p-3">
      <h3 className="m-0 text-[14px] font-bold">{t("dafare.portal.similarTitle")}</h3>
      <p className="m-0 text-[12.5px] text-muted">{t("lavoro.catalogo.similarHint")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((r) => (
          <li key={r.key} className="flex flex-col gap-1 border-t border-hair py-2">
            <span className="flex flex-wrap items-baseline gap-x-2.5">
              <span className="font-mono text-[12px] text-accent">{r.key}</span>
              <span className="min-w-0 flex-1 font-semibold">{r.title}</span>
              <span className="text-[12px] text-muted">{phaseName(r.phase)}</span>
            </span>
            <span className="flex flex-wrap gap-2">
              {r.mine ? (
                <Link to="/portale/richieste/$key" params={{ key: r.key }} className="btn no-underline">
                  {t("dafare.portal.similarOpen", { key: r.key })}
                </Link>
              ) : (
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={support.isPending}
                  onClick={() => support.mutate(r.key)}
                >
                  {t("lavoro.catalogo.itIsThis")}
                  <span className="sr-only"> {r.key}</span>
                </button>
              )}
              <button type="button" className="btn" onClick={() => setNo([...no, r.key])}>
                {t("lavoro.catalogo.notThis")}
                <span className="sr-only"> {r.key}</span>
              </button>
            </span>
          </li>
        ))}
      </ul>
      <ErrorNote error={support.error} />
    </section>
  );
}

export function PortalNew({ type, draftId }: { type?: string; draftId?: string }) {
  const t = useT();
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal });
  if (portal.error)
    return (
      <div className="p-6">
        <ErrorNote error={portal.error} />
      </div>
    );
  if (!portal.data) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  const asked = portal.data.drafts.find((d) => d.id === draftId);
  const found = portal.data.entries.find((x) => x.key === (asked?.entry ?? type)) ?? portal.data.entries[0];
  if (!found) return <p className="px-4 py-6 text-muted md:px-7">{t("lavoro.portal.noTypesAvailable")}</p>;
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
      <PortalHeader path={`${t("lavoro.portal.path")} / ${entry.label.toLowerCase()}`} title={entry.label}>
        {entry.description && (
          <div className="max-w-2xl text-muted">
            <Markdown text={entry.description} />
          </div>
        )}
      </PortalHeader>
      <section
        className="flex max-w-3xl flex-col gap-4 px-4 pb-12 md:px-7"
        aria-label={t("ondata.compiti.c.portal.chooseTitle", { count: drafts.length })}
        data-testid="riprendi-o-nuova"
      >
        <h2 className="m-0 text-[20px] font-bold">
          {t("ondata.compiti.c.portal.chooseTitle", { count: drafts.length })}
        </h2>
        <p className="m-0 max-w-2xl text-muted">{t("ondata.compiti.c.portal.chooseIntro")}</p>
        <ul className="m-0 flex list-none flex-col p-0">
          {drafts.map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2.5">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="min-w-0 font-semibold break-words">{d.title || t("lavoro.portal.untitled")}</span>
                <span className="text-[12px] text-muted">{t("lavoro.portal.saved", { when: ago(d.updated_at) })}</span>
              </span>
              {/* Il titolo è già accanto: sul pulsante basta «Riprendi», che sul telefono non esce dallo schermo. */}
              <Link
                to="/portale/nuova"
                search={{ tipo: d.entry, bozza: d.id }}
                aria-label={t("ondata.compiti.c.portal.resumeNamed", { title: d.title || t("lavoro.portal.untitled") })}
                className="btn no-underline"
              >
                {t("ondata.compiti.c.portal.resume")}
              </Link>
            </li>
          ))}
        </ul>
        <button type="button" className="btn btn-primary self-start" onClick={onNew}>
          {t("ondata.compiti.c.portal.startNew")}
        </button>
        <Link to="/portale" className="touch-44 self-start text-[12px] text-muted underline">
          {t("lavoro.portal.backToPortal")}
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
  /** Già inviata e non ancora presa in carico: si corregge (C15), non si reinvia. */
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
    { key: "cosa", label: t("lavoro.portal.stepWhat") },
    ...entry.steps.map((s, i) => ({ key: `passo-${i}`, label: stepTitle(s, i) })),
    { key: "invio", label: t("lavoro.portal.stepReview") },
  ];
  const [step, setStep] = useState(Math.min(draft?.step ?? 0, steps.length - 1));
  const [saved, setSaved] = useState<string | null>(draft?.updated_at ?? null);
  // Gli allegati caricati nel modulo (restano con la bozza; solo per la richiesta nuova: quella inviata ha i suoi sotto la pagina).
  const [files, setFiles] = useState<PortalDraftFile[]>(draft?.files ?? []);
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => headingRef.current?.focus(), [step]);

  const facts = entryFacts(entry, f, custom);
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
  // Rimandata in bozza con una domanda (C13): per reinviarla si risponde, e la risposta resta sulla richiesta.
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
      navigate({ to: "/portale/richieste/$key", params: { key: el.key }, search: { inviata: true } });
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
  const needLabel = entry.desc_label || t("lavoro.portal.sumNeed");
  const missingHere =
    cur === "cosa"
      ? [
          ...(f.title.trim() ? [] : [entry.title_label || t("lavoro.portal.sumRequest")]),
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
          path={`${t("lavoro.portal.path")} / ${edit.key}`}
          title={edit.sent ? t("portale.correggi.title") : t("portale.ritorno.editTitle")}
        >
          <p className="m-0 max-w-2xl text-muted">
            {edit.sent ? t("portale.correggi.intro") : t("portale.ritorno.editIntro")}
          </p>
          {/* Il motivo del rinvio resta in vista mentre si corregge. */}
          {edit.returned && <ReturnedBox note={edit.returned} editing />}
        </PortalHeader>
      ) : (
        <PortalHeader path={`${t("lavoro.portal.path")} / ${entry.label.toLowerCase()}`} title={entry.label}>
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
          {t("portale.nuova.stepOf", { n: step + 1, total: steps.length, name: steps[step].label })}
        </p>
        <ol className="m-0 flex list-none gap-1 p-0" aria-label={t("lavoro.portal.steps")}>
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
              aria-label={t("portale.nuova.after.title")}
              data-testid="portale-dopo-invio"
            >
              <h3 className="m-0 text-[14px] font-bold">{t("portale.nuova.after.title")}</h3>
              <ul className="m-0 flex list-disc flex-col gap-0.5 pl-4 text-[13px] text-muted">
                <li>{t("portale.nuova.after.read")}</li>
                <li>{t("portale.nuova.after.follow")}</li>
                <li>{t("portale.nuova.after.fix")}</li>
              </ul>
            </section>
          )}
          {cur === "invio" && needsReply && (
            <label
              className="flex flex-col gap-1 border-l-2 border-flag pl-3"
              data-testid="portale-risposta-rimando-modulo"
            >
              <span className="label text-muted">{t("portale.chiarimento.return.label")}</span>
              <span className="text-[12.5px] text-muted">{t("portale.chiarimento.return.hint")}</span>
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
                {t("accordatura.c.portale.mancano", {
                  cosa: blockers
                    .map((m) =>
                      m === "need" ? entry.desc_label || t("lavoro.portal.sumNeed") : t("lavoro.portal.sumUnit"),
                    )
                    .join(", "),
                })}
              </p>
              <p className="m-0 text-muted">{t("aperti.b.portale.obbligatori")}</p>
              <div className="flex flex-wrap gap-2">
                {blockers.map((m) => (
                  <button key={m} type="button" className="btn" onClick={() => go(stepOfMissing(entry, m))}>
                    {t("aperti.b.portale.vaiAl", {
                      cosa: m === "need" ? entry.desc_label || t("lavoro.portal.sumNeed") : t("lavoro.portal.sumUnit"),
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
                ? t("lavoro.catalogo.missingNamed", { cosa: missingAll.join(", ") })
                : t("lavoro.catalogo.missing")}
            </p>
          )}
          {cur === "invio" && ask && (
            <div
              role="alertdialog"
              aria-labelledby="mancano-titolo"
              className="flex flex-col gap-3 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
            >
              <p id="mancano-titolo" className="m-0 font-semibold">
                {t("accordatura.c.portale.mancano", {
                  cosa: missing
                    .map((m) =>
                      m === "need" ? entry.desc_label || t("lavoro.portal.sumNeed") : t("lavoro.portal.sumUnit"),
                    )
                    .join(", "),
                })}
              </p>
              <p className="m-0 text-[13px] text-muted">{t("accordatura.c.portale.chiLaRiceve")}</p>
              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => {
                    setAsk(null);
                    go(stepOfMissing(entry, missing[0]));
                  }}
                >
                  {t("accordatura.c.portale.completa")}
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
                  {t("accordatura.c.portale.inviaLoStesso")}
                </button>
              </div>
            </div>
          )}
          <ErrorNote error={send.error ?? update.error ?? updateAndSend.error ?? save.error} />
          <div className="flex flex-wrap items-center gap-2 border-t border-hair pt-4">
            {step > 0 && (
              <button type="button" className="btn" onClick={() => go(step - 1)}>
                {t("lavoro.portal.back")}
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
                      ? t("lavoro.portal.sending")
                      : t("portale.ritorno.saveAndSend", { label: edit.send.label.toLocaleLowerCase() })}
                  </button>
                )}
                <button
                  className={`btn ${edit.send ? "" : "btn-primary"}`}
                  disabled={update.isPending || updateAndSend.isPending || !f.title.trim() || anyIncomplete}
                >
                  {update.isPending
                    ? t("lavoro.portal.saving")
                    : edit.sent
                      ? t("portale.correggi.save")
                      : t("portale.ritorno.saveEdit")}
                </button>
              </>
            ) : cur === "invio" ? (
              <button
                className="btn btn-primary"
                disabled={send.isPending || !f.title.trim() || anyIncomplete || blockedNow}
              >
                {send.isPending ? t("lavoro.portal.sending") : t("lavoro.portal.send")}
              </button>
            ) : (
              <button className="btn btn-primary" disabled={!canNext}>
                {t("lavoro.portal.next")}
              </button>
            )}
            {edit ? (
              <button type="button" className="btn" onClick={() => edit.onDone(false)}>
                {t("portale.ritorno.cancelEdit")}
              </button>
            ) : (
              <>
                <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate(step)}>
                  {t("lavoro.portal.saveLater")}
                </button>
                <span className="text-[12px] text-muted" aria-live="polite">
                  {save.isPending
                    ? t("lavoro.portal.saving")
                    : saved
                      ? t("lavoro.portal.draftSaved", { when: ago(saved) })
                      : t("lavoro.portal.autoSave")}
                </span>
              </>
            )}
          </div>
          {cur !== "invio" && !canNext && missingHere.length > 0 && (
            <p role="status" className="m-0 text-[13px] text-muted" data-testid="portale-manca-avanti">
              {t("lavoro.portal.nextNeeds", { cosa: missingHere.join(", ") })}
            </p>
          )}
          {!edit && (
            <Link to="/portale" className="touch-44 self-start text-[12px] text-muted underline">
              {t("lavoro.portal.backToPortal")}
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
  const title =
    note.kind === "back" ? t("portale.ritorno.whyBack") : t("portale.ritorno.whyOutcome", { phase: note.to });
  return (
    <section aria-label={title} className="flex flex-col gap-2 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4">
      <h2 className="m-0 text-[17px] font-bold">{title}</h2>
      <blockquote className="m-0 text-[15px]">
        <Markdown text={note.comment} />
      </blockquote>
      <span className="text-[12.5px] text-muted">
        {note.by
          ? t("portale.ritorno.byWhen", { name: note.by, when: date(note.at), from: note.from })
          : t("portale.ritorno.when", { when: date(note.at), from: note.from })}
      </span>
      {note.kind === "back" && !editing && <span className="text-[13px]">{t("portale.ritorno.whatNow")}</span>}
    </section>
  );
}

/** «Non mi serve più» (C16, C17): ritira subito con la conferma, oppure chiede di chiuderla a chi la segue. */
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
        <span>{t("ritiroRichiedente.pending", { when: date(w.pending.at), who })}</span>
        <span className="text-[12.5px] text-muted">
          {t("ritiroRichiedente.pendingReason", { reason: w.pending.reason })}
        </span>
      </div>
    );
  }
  return (
    <div className="flex max-w-2xl flex-col gap-2" data-testid="ritiro">
      {w.mode === "ask" && w.last?.answer === "declined" && (
        <p className="m-0 border-l-2 border-hair pl-3 text-[13px]" data-testid="ritiro-risposta">
          {w.last.answered_by
            ? t("ritiroRichiedente.declined", { who: w.last.answered_by, note: w.last.answer_note ?? "" })
            : t("ritiroRichiedente.declinedNoBy", { note: w.last.answer_note ?? "" })}
        </p>
      )}
      {!open ? (
        <button
          type="button"
          className="btn min-h-[44px] self-start md:min-h-0"
          onClick={() => setOpen(true)}
          data-testid="ritiro-apri"
        >
          {t("ritiroRichiedente.button")}
        </button>
      ) : (
        <form
          className="flex flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t(w.mode === "now" ? "ritiroRichiedente.now.title" : "ritiroRichiedente.ask.title")}
          onSubmit={(e) => {
            e.preventDefault();
            if (!required || text.trim()) m.mutate();
          }}
        >
          <h3 className="m-0 text-[14px] font-semibold">
            {t(w.mode === "now" ? "ritiroRichiedente.now.title" : "ritiroRichiedente.ask.title")}
          </h3>
          <p className="m-0 text-[13px]">
            {w.mode === "now"
              ? t("ritiroRichiedente.now.what", { to: w.to ?? "" })
              : t("ritiroRichiedente.ask.what", { who })}
          </p>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">
              {t(
                w.mode === "ask"
                  ? "ritiroRichiedente.ask.why"
                  : required
                    ? "ritiroRichiedente.now.whyRequired"
                    : "ritiroRichiedente.now.why",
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
              {t(w.mode === "now" ? "ritiroRichiedente.now.confirm" : "ritiroRichiedente.ask.confirm")}
            </button>
            <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
              {t("ritiroRichiedente.cancel")}
            </button>
          </div>
          <ErrorNote error={m.error} />
        </form>
      )}
    </div>
  );
}

/** «Sollecita» (C7): un avviso a chi segue la richiesta, con un messaggio facoltativo, al massimo uno al giorno. */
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
        {t("portale.sollecita.done", { when: ago(n.last!) })}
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
        {t("portale.sollecita.button")}
      </button>
    );
  }
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-flag pl-3"
      aria-label={t("portale.sollecita.title")}
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("portale.sollecita.title")}</h3>
      <p className="m-0 text-[13px]">{t("portale.sollecita.what", { who: n.to.join(", ") })}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("portale.sollecita.message")}</span>
        <textarea className="field min-h-16" maxLength={1000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary min-h-[44px] md:min-h-0" disabled={m.isPending}>
          {t("portale.sollecita.confirm")}
        </button>
        <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
          {t("ritiroRichiedente.cancel")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </form>
  );
}

/** «da 12 giorni» accanto al passo corrente (B7). */
function daysSince(t: ReturnType<typeof useT>, iso: string): string {
  const days = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
  return days === 0 ? t("portale.chiarimento.path.today") : t("portale.chiarimento.path.since", { count: days });
}

export function PortalRequestPage({ refKey, justSent }: { refKey: string; justSent?: boolean }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const qc = useQueryClient();
  const decisions = useDaDecidere();
  const portalOnly = useMe().data?.active_tenant?.member_type === "requester";
  const req = useQuery({ queryKey: ["portal-request", refKey], queryFn: () => reportApi.portalRequest(refKey) });
  const [comment, setComment] = useState("");
  const [editing, setEditing] = useState(false);
  const [edited, setEdited] = useState(false);
  const [corrected, setCorrected] = useState(false);
  const [sent, setSent] = useState(false);
  // C17: «Riprendi» riporta in Bozza e va reinviata a mano: prima si legge e si conferma.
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
  // B10: se la richiesta non si apre nel portale ma la persona la vede in Regia, lo si dice, con il collegamento.
  const notFound = req.error instanceof ApiError && req.error.status === 404;
  const inRegia = useQuery({
    queryKey: ["portal-request-regia", refKey],
    queryFn: () => api.element(refKey),
    enabled: notFound,
    retry: false,
  });
  if (req.error && notFound && inRegia.isLoading) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  // Un link a /e viene riportato qui dalla shell del portale. Per un progetto
  // si decide sul posto usando esclusivamente i passi restituiti dalla propria posta.
  const element = inRegia.data?.element;
  const assigned = decisions.data?.find((i) => i.element_key === refKey && i.element_type === "project");
  if (portalOnly && notFound && (element?.type === "project" || assigned)) {
    return (
      <div className="flex max-w-3xl flex-col gap-4 px-4 py-6 md:px-7" data-testid="portale-firme-progetto">
        <header className="flex flex-col gap-1">
          <span className="label text-muted">{t("portale.decisioni.project", { key: refKey })}</span>
          <h1 className="m-0 break-words text-[24px] font-bold">{element?.title ?? assigned?.title}</h1>
          {element?.state && <span className="text-muted">{phaseName(element.state)}</span>}
        </header>
        <DaDecidereRichiesta key={refKey} refKey={refKey} project />
        <Link to="/portale" className="touch-44 inline-flex items-center self-start text-accent underline">
          {t("lavoro.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  if (req.error && notFound && inRegia.data) {
    return (
      <div className="flex flex-col gap-4 px-4 py-6 md:px-7">
        <FromRegia refKey={refKey} />
        <Link to="/portale" className="text-accent underline max-md:py-2">
          {t("lavoro.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  if (req.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={req.error} />
        <Link to="/portale" className="text-accent underline max-md:py-2">
          {t("lavoro.portal.backToPortal")}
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
  const focus = prioritaPortale(
    !!decisions.data?.some((i) => i.element_key === r.key),
    !!r.returned || r.clarifications.some((c) => c.kind === "ask" && !c.answered_at),
    r.asks,
    !!active,
  );
  const needsComment = r.actions.some((a) => a.comment_required);
  // Respinta, ritirata, annullata: com'è finita sta in una frase sola nello stato (non in un riquadro a parte).
  const ended = r.category === "cancelled" && !!r.outcome;
  const editEntry = r.edit && portal.data?.entries.find((e) => e.key === r.edit!.entry);
  // Il passaggio in avanti che la invia («Invia»): il modulo di modifica lo offre all'ultimo passo.
  const sendAction = r.actions.find(
    (a) => a.to === r.path.find((p) => p.state === "todo")?.name && !a.comment_required && !a.blocked,
  );
  // C13: rimandata in bozza con una domanda, il reinvio passa dalla risposta (obbligatoria).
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
      <PortalHeader path={`${t("lavoro.portal.path")} / ${r.key}`} title={r.title}>
        {(justSent || sent) && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("lavoro.portal.justSent")}
          </p>
        )}
        {edited && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("portale.ritorno.edited")}
          </p>
        )}
        {corrected && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="correzione-salvata">
            {t("portale.correggi.saved")}
          </p>
        )}
        {r.my_role && (
          <p className="m-0 max-w-2xl text-[13px] text-muted" data-testid="portale-sola-lettura">
            {t("portale.chiarimento.readOnly", { role: r.my_role })}
          </p>
        )}
      </PortalHeader>
      <div className="grid max-w-5xl grid-cols-1 gap-8 px-4 pb-12 md:px-7 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="flex min-w-0 flex-col gap-7">
          <DaDecidereRichiesta refKey={r.key} />
          <OpenQuestions r={r} />
          {focus === "documenti" && <DocsToDo asks={r.asks} />}
          <PortalRitornoDecisione refKey={r.key} ended={ended} />
          {r.returned && !ended && <ReturnedBox note={r.returned} />}
          <section className="flex flex-col gap-3" aria-label={t("lavoro.portal.status")}>
            <SectionTitle>{t("lavoro.portal.status")}</SectionTitle>
            {/* Una frase sola: com'è finita, dove si è fermata, quando e perché (niente riquadro in alto e testo doppio sotto). */}
            {ended && r.outcome ? (
              <div className="flex flex-col gap-1" data-testid="portale-esito">
                <p className="m-0 text-[18px] leading-snug font-semibold">
                  {r.outcome.from
                    ? t("portale.esito.in", {
                        phase: phaseName(r.phase),
                        from: phaseName(r.outcome.from),
                        when: date(r.outcome.at),
                      })
                    : t("portale.esito.noFrom", { phase: phaseName(r.phase), when: date(r.outcome.at) })}
                </p>
                {r.outcome.comment && (
                  <div className="max-w-2xl border-l-2 border-hair pl-3 text-[15px]">
                    <span className="label text-muted">{t("portale.esito.reason")}</span>
                    <Markdown text={r.outcome.comment} />
                  </div>
                )}
                {r.continues_in && (
                  <Link
                    to="/portale/richieste/$key"
                    params={{ key: r.continues_in.key }}
                    className="self-start text-accent underline"
                    title={t("portale.esito.continuesTitle", { key: r.continues_in.key, title: r.continues_in.title })}
                    data-testid="portale-continua-in"
                  >
                    {t("portale.esito.continues", { key: r.continues_in.key })}
                  </Link>
                )}
              </div>
            ) : (
              <p className="m-0 text-[18px] leading-snug">
                <span className="font-semibold">{phaseName(r.phase)}.</span>{" "}
                {active
                  ? phase
                    ? t("portale.azione.fase", { key: active.key, fase: phase.name })
                    : t("portale.azione.stato", { key: active.key, state: phaseName(active.state) })
                  : r.text}
              </p>
            )}
            {r.delivered && (
              <dl
                className="m-0 flex max-w-2xl flex-col text-[14px]"
                aria-label={t("portale.consegnato.title")}
                data-testid="portale-consegnato"
              >
                <dt className="label mb-1 text-muted">{t("portale.consegnato.title")}</dt>
                {r.delivered.project && (
                  <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                    <dd className="m-0 text-muted">{t("portale.consegnato.project")}</dd>
                    <dd className="m-0 break-words">
                      <span className="font-mono text-[12.5px] text-accent">{r.delivered.project.key}</span>{" "}
                      {r.delivered.project.title}
                    </dd>
                  </div>
                )}
                {!r.delivered.release && (
                  <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                    <dd className="m-0 text-muted">{t("portale.consegnato.release")}</dd>
                    <dd className="m-0 text-muted">{t("portale.consegnato.noRelease")}</dd>
                  </div>
                )}
                {r.delivered.release && (
                  <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                    <dd className="m-0 text-muted">{t("portale.consegnato.release")}</dd>
                    <dd className="m-0 break-words">
                      {r.delivered.released_at
                        ? t("portale.consegnato.releaseDate", {
                            version: r.delivered.release,
                            when: date(r.delivered.released_at),
                          })
                        : t("portale.consegnato.releaseNoDate", { version: r.delivered.release })}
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
                        ? ` ${t("lavoro.portal.done")}`
                        : s.state === "current"
                          ? ` ${t("lavoro.portal.now")}`
                          : s.state === "stopped"
                            ? ` ${t("portale.esito.stoppedHere")}`
                            : ""}
                    </span>
                    {s.state === "stopped" && (
                      <span className="ml-2 text-[12px] font-normal text-flag" aria-hidden="true">
                        {t("portale.esito.stoppedHere")}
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
                <span className="label text-muted">{t("lavoro.portal.nextStep")}</span>
                <br />
                {r.next_step}
                {focus === "percorso" && decisions.isSuccess && r.next_ask && (
                  <>
                    <br />
                    <span className="label text-muted">{t("portale.chiarimento.nextAsk")}</span>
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
                  {r.edit.sent ? t("portale.correggi.button") : t("portale.ritorno.edit")}
                </button>
                <span className="text-[12.5px] text-muted">
                  {r.edit.sent ? t("portale.correggi.hint") : t("portale.ritorno.editHint")}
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
                    <span className="label text-muted">{t("lavoro.portal.reason")}</span>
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
                {/* B5: un pulsante spento dice perché, con i nomi dei campi. */}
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
                          ? t("portale.azione.mancaInvio", { fields: a.missing.join(", ") })
                          : t("portale.azione.manca", { label: a.label, fields: a.missing.join(", ") })
                        : t("portale.azione.bloccata", { label: a.label, why: (a.blocked ?? "").replace(/\.$/, "") })}
                    </p>
                  ))}
                {resuming && (
                  <div
                    className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
                    data-testid="riprendi-conferma"
                  >
                    <p className="m-0 text-[13px]">{t("ritiroRichiedente.resume.what")}</p>
                    <div className="flex flex-wrap gap-2">
                      <button
                        className="btn btn-primary min-h-[44px] md:min-h-0"
                        disabled={act.isPending}
                        onClick={() => act.mutate({ to: resuming }, { onSuccess: () => setResuming(null) })}
                      >
                        {t("ritiroRichiedente.resume.confirm")}
                      </button>
                      <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setResuming(null)}>
                        {t("ritiroRichiedente.cancel")}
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
          <PortalProgetto r={r} />
          {focus !== "documenti" && <DocsToDo asks={r.asks} />}
          <QuestionHistory items={r.clarifications} />
          {r.description && (
            <section className="flex flex-col gap-2" aria-label={t("lavoro.portal.theRequest")}>
              <SectionTitle>{t("lavoro.portal.theNeed")}</SectionTitle>
              <div className="leading-relaxed">
                <Markdown text={r.description} />
              </div>
            </section>
          )}
          <Comments refKey={r.key} />
          <Attachments refKey={r.key} />
        </div>
        <aside className="flex flex-col gap-6" aria-label={t("lavoro.portal.summary")}>
          <section className="flex flex-col gap-2">
            <SectionTitle>{t("lavoro.portal.followers")}</SectionTitle>
            {r.sponsor_note && (
              <p className="m-0 text-[12.5px] text-muted" data-testid="sponsor-note">
                {r.sponsor_note}
                {r.edit && editEntry?.sponsor === "requester" && ` ${t("portale.ritorno.sponsorYou")}`}
              </p>
            )}
            {r.followed_by.length === 0 ? (
              <p className="m-0 text-[12.5px] text-muted">{t("lavoro.portal.noFollowers")}</p>
            ) : (
              <dl className="m-0 flex flex-col">
                {r.followed_by.map((p, i) => (
                  <div key={i} className="flex flex-col border-b border-hair py-1.5">
                    <dt className="text-[12px] text-muted">{p.role}</dt>
                    <dd className="m-0 font-semibold">{p.name}</dd>
                    {p.group && p.contacts.length > 0 && (
                      <dd className="m-0 mt-0.5 text-[12px] text-muted">{t("portale.chiarimento.followers.group")}</dd>
                    )}
                    {p.contacts.map((c, j) => (
                      <dd key={j} className="m-0 text-[13px] break-words">
                        {p.group && <span>{c.name} · </span>}
                        {c.email ? (
                          <a
                            href={`mailto:${c.email}`}
                            className="text-accent underline"
                            aria-label={t("portale.chiarimento.followers.write", { name: c.name })}
                          >
                            {c.email}
                          </a>
                        ) : (
                          <span className="text-muted">
                            {p.group ? t("portale.chiarimento.followers.noEmail") : ""}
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
          <section className="flex flex-col gap-2">
            <SectionTitle>{t("lavoro.portal.data")}</SectionTitle>
            <dl className="m-0 flex flex-col text-[13px]">
              {[
                [t("lavoro.portal.code"), r.key],
                [t("lavoro.portal.type"), r.type_name],
                [t("lavoro.portal.opened"), date(r.created_at)],
                [t("lavoro.portal.updatedLabel"), ago(r.updated_at)],
                ...r.data.map((x) => [x.label, x.value]),
              ].map(([k, v]) => (
                <div key={k} className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
                  <dt className="text-muted">{k}</dt>
                  <dd className="m-0 break-words">{v.includes("**") ? <Markdown text={v} /> : v}</dd>
                </div>
              ))}
            </dl>
          </section>
          <Link to="/portale" className="text-[12.5px] text-accent underline max-md:py-2">
            {t("lavoro.portal.allMine")}
          </Link>
        </aside>
      </div>
    </article>
  );
}
