import { EntitySelect, Select } from "../select";
import { CabContext, cabSession, useMeetingApi } from "../cabSessionApi";
import { pathOn } from "../modules";
import { CabEvidence } from "./cab/CabFile";
import { useContext, useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  api,
  call,
  portfolioApi,
  type BodyInput,
  type GovBody,
  type MeetingDetail,
  type MeetingStatus,
  type MeetingSummary,
} from "../api";
import { PageHeader, useMe } from "../shell";
import { managesAll } from "../responsabiliApi";
import { OwnerLine } from "./ResponsabiliUi";
import { ErrorNote, SectionTitle, useInvioUnico } from "../ui";
import { moneyExact } from "../money";
import { fmtScore } from "./Evaluation";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { fmtDate, loc } from "../i18n/format";
import { PortfolioTabs } from "./portafoglio-ui";
import { UltimeModifiche } from "../casa/UltimeModifiche";
import { type AgendaItemMore, type ConditionInput, type MeetingMore } from "../comitatiApi";
import { SedutaAnnullata, SedutaAzioni, SedutaPannello } from "./comitati/SedutaAzioni";
import { CorreggiDecisione, CorrezioniStoria, lastRectification } from "./comitati/CorreggiDecisione";
import { CondizioniInput, emptyCondition } from "./comitati/CondizioniInput";
import { NonSposta } from "./comitati/NonSposta";
import {
  AvvisoConflitto,
  ContestoPunto,
  RiepilogoConflitti,
  puntiConConflitto,
  roleName,
} from "./comitati/ContestoPunto";
import {
  EsitiScopo,
  IntestazioneScopo,
  TipoPunto,
  esitoScopo,
  groupByPurpose,
  purposeOf,
  showHeads,
} from "./cab/AgendaPerScopo";
import { Markdown } from "../markdown";
import { PageMarkdown } from "../kbMarkdown";
import { derogheApi, type RatifyItem } from "../derogheApi";
import { CampiPrenotabile, campiAgendaDi, campiAgendaInput } from "./agenda/CampiPrenotabile";
import { FinestreOrgano } from "./agenda/FinestreOrgano";
import { PrenotazioniSeduta } from "./agenda/PrenotazioniSeduta";
import { ArchiviaOrgano, Assenza, DoveInterviene, MembriAssenti, OrganiDoppi } from "./comitati/OrganiExtra";

// Governance (demand.md §7, D06): organi con presidente, segretario, membri e quorum;
// calendario delle sedute; dettaglio della seduta con ordine del giorno proposto dalle
// approvazioni attive dell'organo, presenze, decisioni e verbale.

const MEETING_STATUS: Record<MeetingStatus, Key> = {
  planned: "lavoro.governance.status.planned",
  convened: "lavoro.governance.status.convened",
  held: "lavoro.governance.status.held",
  minuted: "lavoro.governance.status.minuted",
  cancelled: "lavoro.governance.status.cancelled",
};
const STEPS: MeetingStatus[] = ["planned", "convened", "held", "minuted"];

const OUTCOMES: Record<string, Key> = {
  approved: "lavoro.governance.outcome.approved",
  approved_with_conditions: "lavoro.governance.outcome.approved_with_conditions",
  rejected: "lavoro.governance.outcome.rejected",
  deferred: "lavoro.governance.outcome.deferred",
  informational: "lavoro.governance.outcome.informational",
};

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

export function dayTime(iso: string): string {
  const d = new Date(iso);
  return `${fmtDate(d, { weekday: "short", day: "numeric", month: "short" })} · ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function Governance() {
  const t = useT();
  const bodies = useQuery({ queryKey: ["bodies", "all"], queryFn: portfolioApi.bodiesAll });
  const [showArchived, setShowArchived] = useState(false);
  const [month, setMonth] = useState(() => {
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), 1);
  });
  const next = new Date(month.getFullYear(), month.getMonth() + 1, 1);
  const meetings = useQuery({
    queryKey: ["meetings", ymd(month)],
    queryFn: () => portfolioApi.meetings(ymd(month), ymd(next)),
  });
  const upcoming = useQuery({
    queryKey: ["meetings", "upcoming"],
    queryFn: () => portfolioApi.meetings(ymd(new Date())),
  });
  // Il calendario si apre sul mese corrente; se è vuoto e c'è una seduta in programma più avanti,
  // si apre sul mese di quella (finché la persona non sceglie un mese da sé).
  const [touched, setTouched] = useState(false);
  const nextMeeting = (upcoming.data?.items ?? []).find((m) => m.status !== "cancelled");
  // «Prossime sedute» e calendario non ripetono lo stesso elenco: sotto il calendario restano le sedute del mese che
  // l'elenco in alto non mostra.
  const upcomingShown = (upcoming.data?.items ?? []).filter((m) => m.status !== "cancelled").slice(0, 8);
  const shownIds = new Set(upcomingShown.map((m) => m.id));
  const monthRest = (meetings.data?.items ?? []).filter((m) => !shownIds.has(m.id));
  useEffect(() => {
    if (touched || !nextMeeting || !meetings.data || meetings.data.items.length > 0) return;
    const d = new Date(nextMeeting.scheduled_at);
    const target = new Date(d.getFullYear(), d.getMonth(), 1);
    if (target.getTime() > month.getTime()) setMonth(target);
  }, [touched, nextMeeting, meetings.data, month]);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<GovBody | "new" | null>(null);
  const [savedBody, setSavedBody] = useState<string | null>(null);
  const manageable = (bodies.data?.items ?? []).filter((b) => b.can_manage && !b.archived);
  const me = useQuery({ queryKey: ["ranking"], queryFn: portfolioApi.ranking }); // can_admin
  const canAdmin = !!me.data?.can_admin;
  // Gli organi archiviati si vedono solo a chi li può ripristinare, e solo se ce n'è almeno uno.
  const archivedCount = (bodies.data?.items ?? []).filter((b) => b.archived && (canAdmin || b.can_edit)).length;
  const shown = (bodies.data?.items ?? []).filter((b) => !b.archived || (showArchived && (canAdmin || b.can_edit)));
  const meUser = useMe();
  // Creare un organo: chi gestisce tutta la governance. Modificarne uno: anche il suo responsabile (can_edit).
  const canNew = canAdmin || managesAll(meUser.data, "governance");

  return (
    <>
      <PageHeader
        path={t("lavoro.governance.path")}
        title={t("lavoro.governance.title")}
        actions={
          manageable.length > 0 && (
            <button className="btn btn-primary" onClick={() => setCreating((c) => !c)}>
              {creating ? t("lavoro.governance.close") : t("lavoro.governance.newMeeting")}
            </button>
          )
        }
      />
      <PortfolioTabs />
      <div className="flex flex-col gap-7 px-4 pb-10 md:px-7">
        <ErrorNote error={bodies.error ?? meetings.error} />
        {creating && <NewMeeting bodies={manageable} onDone={() => setCreating(false)} />}

        <section className="flex flex-col gap-2">
          <SectionTitle
            aside={
              canNew && (
                <button className="text-[12px] text-accent underline" onClick={() => setEditing("new")}>
                  {t("lavoro.governance.newBody")}
                </button>
              )
            }
          >
            {t("lavoro.governance.bodies")}
          </SectionTitle>
          {canNew && <OrganiDoppi bodies={(bodies.data?.items ?? []).filter((b) => !b.archived)} />}
          {editing === "new" && <BodyForm onDone={(id) => (setEditing(null), setSavedBody(id ?? null))} />}
          <ul className="m-0 flex list-none flex-col p-0">
            {shown.map((b) => (
              <li key={b.id} className="flex flex-col gap-1 border-b border-hair py-2.5">
                <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <span className="text-[15px] font-semibold">{b.name}</span>
                  {b.kind_name.trim().toLowerCase() !== b.name.trim().toLowerCase() && (
                    <span className="text-[12px] text-muted">{b.kind_name}</span>
                  )}
                  {b.archived && <span className="text-[12px] text-muted">{t("lavoro.governance.archived")}</span>}
                  {b.pending > 0 && (
                    <span className="font-mono text-[12px] font-semibold text-accent tabular">
                      {t("lavoro.governance.pending", { count: b.pending })}
                    </span>
                  )}
                  {(canAdmin || b.can_edit) && (
                    <button
                      className="ml-auto text-[12px] text-accent underline"
                      onClick={() => setEditing(editing === b ? null : b)}
                    >
                      {editing === b ? t("lavoro.governance.close") : t("lavoro.governance.edit")}
                    </button>
                  )}
                </div>
                <OwnerLine area="governance" kind="governance_body" objectKey={b.id} />
                <div className="flex flex-wrap gap-x-5 gap-y-0.5 text-[12.5px]">
                  <span>
                    <span className="text-muted">{t("lavoro.governance.chair")}</span> {b.chair ?? "—"}
                    <Assenza away={b.chair_away} role="chair" />
                  </span>
                  <span>
                    <span className="text-muted">{t("lavoro.governance.secretary")}</span> {b.secretary ?? "—"}
                    <Assenza away={b.secretary_away} role="secretary" />
                  </span>
                  <span>
                    <span className="text-muted">{t("lavoro.governance.members")}</span>{" "}
                    <span className="tabular">
                      {t("lavoro.governance.membersCount", {
                        total: b.effective.length,
                        voting: b.effective.filter((m) => m.voting).length,
                      })}
                    </span>
                    {b.groups.length > 0 && (
                      <span className="text-muted">
                        {t("lavoro.governance.groupsList", { groups: b.groups.map((g) => g.name).join(", ") })}
                      </span>
                    )}
                  </span>
                  <MembriAssenti body={b} />
                  <span>
                    <span className="text-muted">{t("lavoro.governance.quorum")}</span>{" "}
                    <span className="font-mono tabular">{b.quorum_required}</span>
                    {b.quorum == null && <span className="text-muted">{t("lavoro.governance.majority")}</span>}
                  </span>
                  <span>
                    <span className="text-muted">{t("lavoro.governance.decision")}</span>{" "}
                    {b.inline_decision ? t("lavoro.governance.decisionInline") : t("lavoro.governance.decisionAfter")}
                  </span>
                  <span>
                    <span className="text-muted">{t("lavoro.governance.nextMeeting")}</span>{" "}
                    {b.next_meeting ? dayTime(b.next_meeting) : "—"}
                  </span>
                </div>
                {b.ratify_offsession && <DaRatificare bodyId={b.id} />}
                {savedBody === b.id && editing !== b && (
                  <p
                    role="status"
                    ref={(el) => el?.scrollIntoView({ block: "nearest" })}
                    className="m-0 text-[13px] font-semibold text-ok"
                    data-testid="organo-salvato"
                  >
                    {t("lavoro.governance.body.saved", { name: b.name })}
                  </p>
                )}
                {editing === b && <BodyForm body={b} onDone={(id) => (setEditing(null), setSavedBody(id ?? null))} />}
                {/* Dove interviene si legge a organo salvato e ogni volta che lo si riapre (A9). */}
                {(savedBody === b.id || editing === b) && <DoveInterviene body={b} />}
                {b.bookable && !b.archived && (
                  <FinestreOrgano key={`${b.id}:${savedBody === b.id}`} body={b} defaultOpen={savedBody === b.id} />
                )}
                {(canAdmin || b.can_edit) && editing !== b && <ArchiviaOrgano body={b} />}
                {editing === b && <UltimeModifiche area="governance" kind="governance_body" objectKey={b.id} />}
              </li>
            ))}
          </ul>
          {archivedCount > 0 && (
            <button
              type="button"
              className="touch-44 self-start text-[12.5px] text-accent underline"
              aria-pressed={showArchived}
              onClick={() => setShowArchived(!showArchived)}
              data-testid="organi-mostra-archiviati"
            >
              {showArchived ? t("organi.archivia.nascondi") : t("organi.archivia.mostra", { count: archivedCount })}
            </button>
          )}
        </section>

        <section className="flex flex-col gap-2">
          <SectionTitle>{t("lavoro.governance.upcoming")}</SectionTitle>
          <MeetingList items={upcomingShown} empty={t("lavoro.governance.noUpcoming")} />
        </section>

        <section className="flex flex-col gap-3">
          <SectionTitle
            aside={
              <span className="flex items-center gap-1">
                <button
                  className="btn px-2 py-0.5"
                  aria-label={t("lavoro.governance.prevMonth")}
                  onClick={() => {
                    setTouched(true);
                    setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1));
                  }}
                >
                  ←
                </button>
                <span className="w-32 text-center text-[13px] font-semibold capitalize">
                  {fmtDate(month, { month: "long", year: "numeric" })}
                </span>
                <button
                  className="btn px-2 py-0.5"
                  aria-label={t("lavoro.governance.nextMonth")}
                  onClick={() => {
                    setTouched(true);
                    setMonth(next);
                  }}
                >
                  →
                </button>
              </span>
            }
          >
            {t("lavoro.governance.calendar")}
          </SectionTitle>
          <MonthGrid month={month} items={meetings.data?.items ?? []} />
          {monthRest.length === 0 && (meetings.data?.items.length ?? 0) > 0 ? (
            <p className="m-0 text-[12.5px] text-muted" data-testid="calendario-gia-sopra">
              {t("organi.calendario.giaSopra")}
            </p>
          ) : (
            <MeetingList
              items={monthRest}
              empty={
                nextMeeting
                  ? t("lavoro.governance.noMeetingsNext", { when: dayTime(nextMeeting.scheduled_at) })
                  : t("lavoro.governance.noMeetings")
              }
            />
          )}
        </section>

        {/* Il registro viene dopo le sedute: prima ciò che sta per succedere, poi ciò che è cambiato. */}
        <UltimeModifiche area="governance" enabled={canNew} />
      </div>
    </>
  );
}

/** Griglia del mese (da tablet in su): una cella per giorno, le sedute come righe brevi. */
function MonthGrid({ month, items }: { month: Date; items: MeetingSummary[] }) {
  const t = useT();
  const first = (month.getDay() + 6) % 7; // lunedì = 0
  const days = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const today = ymd(new Date());
  const cells: (number | null)[] = [...Array(first).fill(null), ...Array.from({ length: days }, (_, i) => i + 1)];
  while (cells.length % 7) cells.push(null);
  const byDay = new Map<number, MeetingSummary[]>();
  for (const m of items) {
    const d = new Date(m.scheduled_at).getDate();
    byDay.set(d, [...(byDay.get(d) ?? []), m]);
  }
  return (
    <div className="hidden grid-cols-7 border-t border-l border-hair md:grid">
      {Array.from({ length: 7 }, (_, i) => fmtDate(new Date(2024, 0, 1 + i), { weekday: "short" })).map((d) => (
        <span key={d} className="label border-r border-b border-hair px-2 py-1 text-muted">
          {d}
        </span>
      ))}
      {cells.map((d, i) => {
        const iso = d ? ymd(new Date(month.getFullYear(), month.getMonth(), d)) : "";
        return (
          <div key={i} className={`min-h-16 border-r border-b border-hair p-1.5 ${i % 7 >= 5 ? "bg-hair/25" : ""}`}>
            {d && (
              <span
                className={`font-mono text-[11.5px] tabular ${iso === today ? "bg-accent px-1 font-semibold text-accent-fg" : "text-muted"}`}
              >
                {d}
              </span>
            )}
            {(d ? (byDay.get(d) ?? []) : []).map((m) => (
              <Link
                key={m.id}
                to="/governance/sedute/$id"
                params={{ id: m.id }}
                className={`mt-1 block truncate border-l-2 pl-1 text-[11.5px] no-underline hover:underline ${
                  m.status === "cancelled" ? "border-muted text-muted line-through" : "border-accent text-fg"
                }`}
                title={`${m.title.trim() || m.body} · ${t(MEETING_STATUS[m.status])}`}
              >
                <span className="font-mono tabular">{dayTime(m.scheduled_at).split(" · ")[1]}</span> {m.body}
              </Link>
            ))}
          </div>
        );
      })}
    </div>
  );
}

function MeetingList({ items, empty }: { items: MeetingSummary[]; empty: string }) {
  const t = useT();
  if (items.length === 0) return <p className="m-0 text-muted">{empty}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((m) => (
        <li key={m.id} className="border-b border-hair">
          <Link
            to="/governance/sedute/$id"
            params={{ id: m.id }}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-2 text-fg no-underline hover:bg-sel/50"
          >
            <span className="w-36 shrink-0 font-mono text-[12.5px] tabular">{dayTime(m.scheduled_at)}</span>
            <span className="min-w-0 flex-1">
              {/* A8: una seduta senza titolo si chiama come il suo organo (la data sta già accanto). */}
              <span className="font-semibold">{m.title.trim() || m.body}</span>{" "}
              {m.title.trim() && <span className="text-[12px] text-muted">{m.body}</span>}
            </span>
            <span className="font-mono text-[12px] text-muted tabular">
              {t("lavoro.governance.decidedCount", { decided: m.decided, total: m.items })}
            </span>
            <span
              className={`w-24 text-right text-[12px] ${m.status === "minuted" ? "font-semibold" : m.status === "cancelled" ? "text-muted" : "text-accent"}`}
            >
              {t(MEETING_STATUS[m.status])}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function NewMeeting({ bodies, onDone }: { bodies: GovBody[]; onDone: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const portfolioApi = useMeetingApi();
  const cab = useContext(CabContext);
  const qc = useQueryClient();
  // L'organo di cui la persona è segretario (o presidente), non il primo dell'elenco (verifica per compiti, ondata 2).
  const meId = useMe().data?.active_tenant?.member_id;
  const mine =
    (meId && (bodies.find((b) => b.secretary_id === meId) ?? bodies.find((b) => b.chair_id === meId))) || bodies[0];
  const [body, setBody] = useState(mine?.id ?? "");
  const [title, setTitle] = useState("");
  const [when, setWhen] = useState("");
  const [location, setLocation] = useState("");
  const [link, setLink] = useState("");
  const [propose, setPropose] = useState(true);
  const create = useInvioUnico({
    mutationFn: () =>
      portfolioApi.createMeeting({
        body_id: body,
        title,
        scheduled_at: new Date(when).toISOString(),
        location,
        link,
        propose,
      }),
    onSuccess: (m) => {
      qc.invalidateQueries({ queryKey: ["meetings"] });
      qc.invalidateQueries({ queryKey: ["bodies"] });
      onDone();
      nav({ to: cab ? "/change/cab/sedute/$id" : "/governance/sedute/$id", params: { id: m.id } });
    },
  });
  const sel = bodies.find((b) => b.id === body);
  return (
    <form
      className="grid grid-cols-1 gap-3 border-l-2 border-accent pl-3 md:grid-cols-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.governance.form.body")}</span>
        <Select className="field" value={body} onChange={(e) => setBody(e.target.value)}>
          {bodies.map((b) => (
            <option key={b.id} value={b.id}>
              {b.name}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.governance.form.when")}</span>
        <input
          className="field"
          type="datetime-local"
          required
          value={when}
          onChange={(e) => setWhen(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.governance.form.title")}</span>
        <input
          className="field"
          placeholder={sel ? t("lavoro.governance.form.titlePh", { name: sel.name }) : ""}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.governance.form.location")}</span>
        <input className="field" value={location} onChange={(e) => setLocation(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("lavoro.governance.form.link")}</span>
        <input
          className="field"
          type="url"
          placeholder="https://"
          value={link}
          onChange={(e) => setLink(e.target.value)}
        />
      </label>
      <label className="flex items-center gap-2 self-end pb-2">
        <input type="checkbox" checked={propose} onChange={(e) => setPropose(e.target.checked)} />
        {sel && sel.pending > 0
          ? t("lavoro.governance.form.proposePending", { count: sel.pending })
          : t("lavoro.governance.form.propose")}
      </label>
      <div className="flex gap-2 md:col-span-2">
        <button className="btn btn-primary" disabled={create.isPending || !body || !when}>
          {t("lavoro.governance.form.schedule")}
        </button>
      </div>
      <div className="md:col-span-2">
        <ErrorNote error={create.error} />
      </div>
    </form>
  );
}

export function BodyForm({ body, onDone }: { body?: GovBody; onDone: (savedId?: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const people = useQuery({ queryKey: ["members"], queryFn: api.members });
  const portfolioApi = useMeetingApi();
  const cab = useContext(CabContext);
  const catalog = useQuery({ queryKey: ["bodies", ...(cab ? ["cab"] : [])], queryFn: portfolioApi.bodies }).data;
  const kinds = catalog?.kinds ?? {};
  const [groups, setGroups] = useState<Record<string, boolean>>(() =>
    Object.fromEntries((body?.groups ?? []).map((g) => [g.group_id, g.voting])),
  );
  const [name, setName] = useState(body?.name ?? "");
  // K22: il tipo di un organo nuovo parte vuoto e si sceglie (salvare lo chiede): «Altro organo» è un tipo come gli altri,
  // non il valore che resta quando nessuno ha guardato il campo.
  const [kind, setKind] = useState(body?.kind ?? "");
  const [missing, setMissing] = useState<"name" | "chair" | "kind" | null>(null);
  const [chair, setChair] = useState(body?.chair_id ?? "");
  const [secretary, setSecretary] = useState(body?.secretary_id ?? "");
  const [quorum, setQuorum] = useState(body?.quorum != null ? String(body.quorum) : "");
  const [inline, setInline] = useState(body?.inline_decision ?? true);
  const [autoAgenda, setAutoAgenda] = useState(body?.auto_agenda ?? false);
  const [sampleSize, setSampleSize] = useState(String(body?.sample_size ?? 0));
  const [ratify, setRatify] = useState(body?.ratify_offsession ?? false);
  const [agenda, setAgenda] = useState(() => campiAgendaDi(body));
  const [members, setMembers] = useState<Record<string, boolean>>(() =>
    Object.fromEntries((body?.members ?? []).map((m) => [m.member_id, m.voting])),
  );
  const save = useMutation({
    mutationFn: () => {
      const input: BodyInput = {
        name,
        kind,
        chair_id: chair,
        secretary_id: secretary,
        quorum: quorum ? Number(quorum) : null,
        inline_decision: inline,
        auto_agenda: autoAgenda,
        sample_size: Number(sampleSize) || 0,
        ratify_offsession: ratify,
        ...campiAgendaInput(agenda),
        members: Object.entries(members).map(([member_id, voting]) => ({ member_id, voting })),
        groups: Object.entries(groups).map(([group_id, voting]) => ({ group_id, voting })),
        // Descrizione e limite si rimandano com'erano: il modulo non li mostra e salvare non deve cancellarli.
        description: body?.description,
        approval_limit_cents: body?.approval_limit_cents,
        archived: body?.archived ?? false,
      };
      return body ? portfolioApi.updateBody(body.id, input) : portfolioApi.createBody(input);
    },
    onSuccess: (saved) => {
      qc.invalidateQueries({ queryKey: ["bodies"] });
      onDone(saved?.id ?? body?.id);
    },
  });
  // Un utente di servizio (la pipeline) non siede in un organo; se c'è già si vede, così si può togliere.
  const list =
    people.data?.items.filter(
      (m) => m.member_type !== "requester" && (!m.service || m.id in members || m.id === chair || m.id === secretary),
    ) ?? [];
  return (
    <form
      className="mt-2 flex flex-col gap-3 border-l-2 border-accent pl-3"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        // L'errore sta sotto il campo (non nel fumetto del browser, che compare lontano dal pulsante).
        const manca = !name.trim() ? "name" : !chair ? "chair" : !kind ? "kind" : null;
        setMissing(manca);
        if (manca) {
          document
            .getElementById(manca === "name" ? "organo-nome" : manca === "chair" ? "organo-presidente" : "organo-tipo")
            ?.focus();
          return;
        }
        save.mutate();
      }}
    >
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <label className="flex flex-col gap-1">
          <span className="label">
            {t("lavoro.governance.body.name")}{" "}
            <span className="font-normal normal-case text-muted">· {t("organi.form.obbligatorio")}</span>
          </span>
          <input
            id="organo-nome"
            className="field"
            required
            aria-invalid={missing === "name" || undefined}
            aria-describedby={missing === "name" ? "organo-nome-err" : undefined}
            value={name}
            onChange={(e) => (setName(e.target.value), setMissing(null))}
          />
          {missing === "name" && (
            <span id="organo-nome-err" role="alert" className="text-[12.5px] text-danger">
              {t("organi.form.nomeManca")}
            </span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">
            {t("lavoro.governance.body.type")}{" "}
            <span className="font-normal normal-case text-muted">· {t("organi.form.obbligatorio")}</span>
          </span>
          <Select
            id="organo-tipo"
            className="field"
            value={kind}
            aria-invalid={missing === "kind" || undefined}
            aria-describedby={missing === "kind" ? "organo-tipo-err" : undefined}
            onChange={(e) => (setKind(e.target.value), setMissing(null))}
          >
            <option value="">{t("organi.form.tipoScegli")}</option>
            {Object.entries(kinds).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
            {kind && !kinds[kind] && <option value={kind}>{kind}</option>}
          </Select>
          {missing === "kind" && (
            <span id="organo-tipo-err" role="alert" className="text-[12.5px] text-danger">
              {t("organi.form.tipoManca")}
            </span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.body.quorum")}</span>
          <input
            className="field tabular"
            inputMode="numeric"
            value={quorum}
            onChange={(e) => setQuorum(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">
            {t("lavoro.governance.chair")}{" "}
            <span className="font-normal normal-case text-muted">· {t("organi.form.obbligatorio")}</span>
          </span>
          <EntitySelect
            id="organo-presidente"
            kind="member"
            filter={(o) => !o.requester}
            noneLabel="—"
            className="field"
            required
            aria-invalid={missing === "chair" || undefined}
            aria-describedby={missing === "chair" ? "organo-presidente-err" : undefined}
            value={chair}
            onChange={(v) => (setChair(v), setMissing(null))}
          />
          {missing === "chair" && (
            <span id="organo-presidente-err" role="alert" className="text-[12.5px] text-danger">
              {t("organi.form.presidenteManca")}
            </span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.secretary")}</span>
          <EntitySelect
            kind="member"
            filter={(o) => !o.requester}
            noneLabel="—"
            className="field"
            value={secretary}
            onChange={(v) => setSecretary(v)}
          />
        </label>
      </div>
      <label className="flex items-start gap-2">
        <input type="checkbox" className="mt-1" checked={inline} onChange={(e) => setInline(e.target.checked)} />
        <span className="flex flex-col">
          <span>{t("lavoro.governance.body.inline")}</span>
          <span className="text-[12.5px] text-muted">{t("lavoro.governance.body.inlineHint")}</span>
        </span>
      </label>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1"
          checked={autoAgenda}
          onChange={(e) => setAutoAgenda(e.target.checked)}
          data-testid="ordine-automatico"
        />
        <span className="flex flex-col">
          <span>{t("cab.organo.automatico")}</span>
          <span className="text-[12.5px] text-muted">{t("cab.organo.automaticoAiuto")}</span>
        </span>
      </label>
      {autoAgenda && (
        <label className="flex max-w-xs flex-col gap-1">
          <span className="label">{t("cab.organo.campione")}</span>
          <input
            type="number"
            min={0}
            max={50}
            className="field w-24 font-mono"
            value={sampleSize}
            onChange={(e) => setSampleSize(e.target.value)}
          />
          <span className="text-[12.5px] text-muted">{t("cab.organo.campioneAiuto")}</span>
        </label>
      )}
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1"
          checked={ratify}
          onChange={(e) => setRatify(e.target.checked)}
          data-testid="organo-ratifica"
        />
        <span className="flex flex-col">
          <span>{t("deroghe.ratifica.setting")}</span>
          <span className="text-[12.5px] text-muted">{t("deroghe.ratifica.settingHint")}</span>
        </span>
      </label>
      <CampiPrenotabile value={agenda} onChange={setAgenda} />
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label pb-1">{t("lavoro.governance.members")}</legend>
        <div className="grid grid-cols-1 gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
          {list.map((m) => {
            const on = m.id in members || m.id === chair;
            return (
              <div key={m.id} className="flex items-center gap-2 border-b border-hair py-1">
                <label className="flex flex-1 items-center gap-2">
                  <input
                    type="checkbox"
                    checked={on}
                    disabled={m.id === chair}
                    onChange={(e) =>
                      setMembers((s) => {
                        const n = { ...s };
                        if (e.target.checked) n[m.id] = true;
                        else delete n[m.id];
                        return n;
                      })
                    }
                  />
                  {m.display_name}
                </label>
                {on && (
                  <label className="flex items-center gap-1 text-[12px] text-muted">
                    <input
                      type="checkbox"
                      checked={m.id === chair || members[m.id] !== false}
                      disabled={m.id === chair}
                      onChange={(e) => setMembers((s) => ({ ...s, [m.id]: e.target.checked }))}
                    />
                    {t("lavoro.governance.body.votes")}
                  </label>
                )}
              </div>
            );
          })}
        </div>
      </fieldset>
      {(catalog?.groups.length ?? 0) > 0 && (
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label pb-1">{t("lavoro.governance.body.groups")}</legend>
          <p className="m-0 pb-1 text-[12.5px] text-muted">{t("lavoro.governance.body.groupsHint")}</p>
          <div className="grid grid-cols-1 gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
            {catalog?.groups.map((g) => {
              const on = g.id in groups;
              return (
                <div key={g.id} className="flex items-center gap-2 border-b border-hair py-1">
                  <label className="flex flex-1 items-center gap-2">
                    <input
                      type="checkbox"
                      checked={on}
                      onChange={(e) =>
                        setGroups((s) => {
                          const n = { ...s };
                          if (e.target.checked) n[g.id] = true;
                          else delete n[g.id];
                          return n;
                        })
                      }
                    />
                    <span>
                      {g.name} <span className="text-[12px] text-muted">({g.members})</span>
                    </span>
                  </label>
                  {on && (
                    <label className="flex items-center gap-1 text-[12px] text-muted">
                      <input
                        type="checkbox"
                        checked={groups[g.id] !== false}
                        onChange={(e) => setGroups((s) => ({ ...s, [g.id]: e.target.checked }))}
                      />
                      {t("lavoro.governance.body.groupVote")}
                    </label>
                  )}
                </div>
              );
            })}
          </div>
        </fieldset>
      )}
      {body && body.effective.some((m) => m.via_group) && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("lavoro.governance.body.sitting", {
            count: body.effective.length,
            viaGroup: body.effective.filter((m) => m.via_group).length,
          })}
        </p>
      )}
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {body ? t("lavoro.governance.body.save") : t("lavoro.governance.body.create")}
        </button>
        <button type="button" className="btn" onClick={() => onDone()}>
          {t("lavoro.governance.cancel")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

// ---------------------------------------------------------------------------
// Dettaglio della seduta
// ---------------------------------------------------------------------------

export function MeetingPage({ id, cab = false }: { id: string; cab?: boolean }) {
  return (
    <CabContext.Provider value={cab}>
      <Session id={id} cab={cab} />
    </CabContext.Provider>
  );
}

function Session({ id, cab }: { id: string; cab: boolean }) {
  const t = useT();
  const portfolioApi = useMeetingApi();
  const qc = useQueryClient();
  const memberId = useMe().data?.active_tenant?.member_id;
  const key = ["meeting", id, ...(cab ? ["cab"] : [])];
  const mt = useQuery({ queryKey: key, queryFn: () => portfolioApi.meeting(id) });
  const [mode, setMode] = useState<"" | "edit" | "start" | "cancel">("");
  const set = (m: MeetingDetail) => {
    qc.setQueryData(key, m);
    qc.invalidateQueries({ queryKey: ["cab-file"] });
    qc.invalidateQueries({ queryKey: ["cab-inbox"] });
    qc.invalidateQueries({ queryKey: ["to-ratify"] });
    qc.invalidateQueries({ queryKey: ["change"] });
    qc.invalidateQueries({ queryKey: ["todo"] });
    qc.invalidateQueries({ queryKey: ["meetings"] });
    qc.invalidateQueries({ queryKey: ["bodies"] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["inbox"] });
    qc.invalidateQueries({ queryKey: ["element"] });
  };
  const status = useMutation({ mutationFn: (s: MeetingStatus) => portfolioApi.meetingStatus(id, s), onSuccess: set });
  const compose = useMutation({ mutationFn: () => cabSession.compose(id), onSuccess: set });
  if (mt.error)
    return (
      <div className="p-4 md:p-7">
        <ErrorNote error={mt.error} />
      </div>
    );
  if (!mt.data) return null;
  const m: MeetingMore = mt.data;
  const d = new Date(m.scheduled_at);
  const when = t("lavoro.governance.when", {
    date: fmtDate(d, { weekday: "long", day: "numeric", month: "long", year: "numeric" }),
    time: `${pad(d.getHours())}:${pad(d.getMinutes())}`,
  });
  const officer = !!memberId && (memberId === m.chair_id || memberId === m.secretary_id);
  const attendee = m.attendance.find((a) => a.member_id === memberId);
  const idx = STEPS.indexOf(m.status);
  const decided = m.items.filter((i) => i.outcome).length;

  return (
    <>
      <PageHeader
        path={t("lavoro.governance.meetingPath", { body: m.body.toLowerCase() })}
        title={m.title.trim() || `${m.body} · ${dayTime(m.scheduled_at).split(" · ")[0]}`}
        actions={
          <SedutaAzioni
            m={m}
            mode={mode}
            setMode={setMode}
            convene={() => status.mutate("convened")}
            pending={status.isPending}
          />
        }
      />
      <div className="flex flex-col gap-1.5 px-4 md:px-7">
        <p className="m-0 flex flex-wrap gap-x-3 text-[13px]">
          <span className="first-letter:uppercase">{when}</span>
          {m.location && <span className="text-muted">{m.location}</span>}
          {m.link && (
            <a href={m.link} target="_blank" rel="noreferrer noopener" className="text-accent">
              {t("lavoro.governance.linkText")}
            </a>
          )}
        </p>
        {m.status === "cancelled" ? (
          <>
            <span className="font-semibold text-danger">{t("lavoro.governance.canceledTitle")}</span>
            <SedutaAnnullata m={m} />
          </>
        ) : (
          <span
            className="flex max-w-xl flex-col gap-1"
            aria-label={t("lavoro.governance.statusAria", { status: t(MEETING_STATUS[m.status]) })}
          >
            <span className="flex gap-0.5" aria-hidden="true">
              {STEPS.map((s, i) => (
                <span key={s} className={`h-1.5 flex-1 ${i < idx ? "bg-fg" : i === idx ? "bg-accent" : "bg-hair"}`} />
              ))}
            </span>
            <span className="flex text-[11.5px]">
              {STEPS.map((s, i) => (
                <span key={s} className={`flex-1 ${i === idx ? "font-semibold text-accent" : "text-muted"}`}>
                  {t(MEETING_STATUS[s])}
                </span>
              ))}
            </span>
          </span>
        )}
        {cab && (
          <section
            data-testid="cab-role"
            className="my-2 flex min-w-0 flex-col gap-1 rounded-lg bg-sel p-3 text-sm [overflow-wrap:anywhere]"
          >
            <strong>
              {m.status === "minuted" || m.status === "cancelled"
                ? t("scala.past")
                : m.can_decide
                  ? t(officer ? "scala.official" : "scala.asAdmin")
                  : t(attendee?.voting ? "scala.voter" : "scala.reader")}
            </strong>
            <div>
              {t("lavoro.governance.chair")} · {m.chair || t("scala.unspecified")}
              {m.secretary && "  ·  " + t("lavoro.governance.secretary") + " · " + m.secretary}
            </div>
            {m.status === "held" && (
              <span>{t("scala.attendance", { count: m.quorum.present, required: m.quorum.required })}</span>
            )}
            {(m.status === "planned" || m.status === "convened") && <span>{t("scala.before")}</span>}
          </section>
        )}
        {cab && (
          <div className="flex flex-wrap items-center gap-3">
            <Link to="/change/cab">{t("rilasci.desk.cab")}</Link>
            {m.can_manage && (m.status === "planned" || m.status === "convened") && (
              <button className="btn" disabled={compose.isPending} onClick={() => compose.mutate()}>
                {t("rilasci.desk.compose")}
              </button>
            )}
            {m.status === "held" && !m.quorum.reached && (
              <span className="text-flag">{t("rilasci.desk.noQuorum")}</span>
            )}
            <ErrorNote error={compose.error} />
          </div>
        )}
        <ErrorNote error={status.error} />
        <SedutaPannello
          key={`${m.scheduled_at}|${m.title}|${m.location}|${m.link}`}
          m={m}
          mode={mode}
          setMode={setMode}
          onDone={set}
        />
      </div>
      <div className="flex flex-wrap gap-x-10 gap-y-7 px-4 py-6 md:px-7">
        <div className="flex min-w-0 flex-[999_1_520px] flex-col gap-6">
          <section className="flex flex-col gap-2">
            <SectionTitle
              aside={
                <span className="font-mono text-[12px] text-muted tabular">
                  {t("lavoro.governance.decidedCount", { decided, total: m.items.length })}
                </span>
              }
            >
              {t("lavoro.governance.agenda")}
            </SectionTitle>
            {m.items.length === 0 && <p className="m-0 text-muted">{t("lavoro.governance.noAgenda")}</p>}
            <RiepilogoConflitti items={m.items} />
            {/* Ordine del giorno composto (ondata 3): i punti stanno raggruppati per scopo. */}
            {(() => {
              const gruppi = groupByPurpose(m.items);
              return gruppi.map((g) => (
                <div key={g.purpose} className="flex flex-col">
                  {showHeads(gruppi) && <IntestazioneScopo purpose={g.purpose} count={g.items.length} />}
                  <ol className="m-0 flex list-none flex-col p-0">
                    {g.items.map((it, i) => (
                      <AgendaRow
                        key={it.element_id}
                        m={m}
                        it={it}
                        n={g.first + i}
                        onDone={set}
                        conflictCompact={puntiConConflitto(m.items) >= 2}
                      />
                    ))}
                  </ol>
                </div>
              ));
            })()}
            {m.can_manage && m.status !== "minuted" && m.status !== "cancelled" && <Proposals m={m} onDone={set} />}
          </section>
          {!cab && <PrenotazioniSeduta meetingId={id} />}
        </div>
        <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-6">
          <Attendance m={m} onDone={set} />
          <Minutes m={m} onDone={set} />
        </div>
      </div>
    </>
  );
}

function AgendaRow({
  m,
  it,
  n,
  onDone,
  conflictCompact = false,
}: {
  m: MeetingMore;
  it: AgendaItemMore;
  n: number;
  onDone: (m: MeetingDetail) => void;
  conflictCompact?: boolean;
}) {
  const t = useT();
  const [mode, setMode] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const [conditions, setConditions] = useState<ConditionInput[]>([emptyCondition()]);
  // Decisa qui senza un passo dell'organo: dopo il clic si ricorda che la richiesta non si è mossa.
  const [noStepDecided, setNoStepDecided] = useState(false);
  // Un membro del comitato ha un ruolo sulla richiesta: prima di registrare si chiede conferma (F24); non blocca.
  const [ask, setAsk] = useState<string | null>(null);
  const conflicts = it.conflicts ?? [];
  const portfolioApi = useMeetingApi();
  const me = useMe();
  const file =
    it.type === "change" &&
    pathOn(me.data, "/change/cab") &&
    ["cab", "cab_emergency", "cab_emergenza"].includes(m.body_kind);
  const [version, setVersion] = useState<string>();
  const decide = useMutation({
    mutationFn: (decision: string) =>
      portfolioApi.decide(
        m.id,
        it.key,
        decision,
        note,
        decision === "approved_with_conditions" ? conditions : [],
        conflicts.length > 0,
        version,
      ),
    onSuccess: (data) => {
      setMode(null);
      setAsk(null);
      setNoStepDecided(!it.step_active);
      onDone(data);
    },
  });
  const attempt = (decision: string) => (conflicts.length > 0 ? setAsk(decision) : decide.mutate(decision));
  const remove = useMutation({ mutationFn: () => portfolioApi.removeItem(m.id, it.key), onSuccess: onDone });
  const canDecide = m.can_decide && m.status === "held" && !it.outcome && (!file || !!version);
  // Dopo il verbale vale l'ultima rettifica (G11): il punto del verbale resta com'era.
  const rect = lastRectification(it);
  const outcome = rect?.outcome ?? it.outcome;
  const good = outcome?.startsWith("approved");
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3">
      <div className="flex items-start gap-3">
        <span className="w-6 shrink-0 font-mono text-[15px] font-bold tabular">{n}</span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <Link to="/e/$key" params={{ key: it.key }} className="font-semibold text-fg no-underline hover:underline">
            {it.title}
          </Link>
          <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px]">
            <span className="font-mono text-accent">{it.key}</span>
            <span className="text-muted">{it.state}</span>
            {it.amount_cents != null && <span className="font-mono tabular">{moneyExact(it.amount_cents)}</span>}
            {it.score != null && (
              <span className="font-mono text-muted tabular">
                {t("lavoro.governance.score", { score: fmtScore(it.score) })}
              </span>
            )}
            {it.is_mandatory && (
              <span className="border border-flag px-1 text-[10.5px] font-semibold text-flag">
                {t("lavoro.governance.mandatory")}
              </span>
            )}
            {it.step_active && !it.outcome && (
              <span className="text-accent">{t("lavoro.governance.waitingBoard")}</span>
            )}
            {it.proposed && <span className="text-muted">{t("lavoro.governance.proposed")}</span>}
            <TipoPunto type={it.type} typeName={it.type_name} itemKey={it.key} />
          </span>
          {/* C37: che cosa si chiede di decidere e di che cosa si tratta, senza aprire la richiesta. */}
          {it.ask && (
            <span className="text-[13px] font-semibold" data-testid="punto-domanda">
              {t("comitato.item.ask", { ask: it.ask })}
            </span>
          )}
          {it.summary && (
            <span className="text-[12.5px] break-words text-muted" data-testid="punto-sintesi">
              {it.summary}
            </span>
          )}
        </span>
        {outcome ? (
          <span
            className={`shrink-0 border px-1.5 py-0.5 text-[12px] font-semibold ${good ? "border-fg bg-fg text-bg" : outcome === "informational" ? "border-muted text-muted" : "border-danger text-danger"}`}
          >
            {t(esitoScopo(it.purpose, outcome) ?? OUTCOMES[outcome])}
            {rect && <span className="font-normal"> · {t("comitati.correggi.rettificata")}</span>}
          </span>
        ) : (
          m.can_manage &&
          m.status !== "minuted" && (
            <button
              className="shrink-0 text-[12px] text-muted underline hover:text-danger"
              disabled={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {t("lavoro.governance.remove")}
            </button>
          )
        )}
      </div>
      {file && <CabEvidence reference={it.key} onVersion={setVersion} decided={!!outcome} />}
      <AvvisoConflitto it={it} compact={conflictCompact} />
      <ContestoPunto it={it} />
      {it.outcome && (it.conditions || it.note) && (
        <div className="flex flex-col gap-0.5 pl-9 text-[12.5px] text-muted">
          {it.conditions && <span>{t("lavoro.governance.conditionsIs", { conditions: it.conditions }).trim()}</span>}
          {it.note && <Markdown text={it.note} />}
          {it.decided_by && (
            <span>{t("lavoro.governance.recordedBy", { name: it.decided_by }).replace(/^\s*·\s*/, "")}</span>
          )}
        </div>
      )}
      {it.outcome && (
        <div className="flex flex-col gap-1.5 pl-9">
          {noStepDecided && <NonSposta it={it} after />}
          <CorrezioniStoria it={it} />
          <CorreggiDecisione m={m} it={it} onDone={onDone} />
        </div>
      )}
      {canDecide && (
        <div className="flex flex-col gap-2 pl-9">
          <NonSposta it={it} />
          {ask ? (
            <div
              className="flex flex-col gap-2 border border-flag p-2"
              role="alertdialog"
              aria-label={t("governance.sedute.conflict.title")}
              data-testid="conferma-conflitto"
            >
              <p className="m-0 text-[12.5px]">
                {t("governance.sedute.conflict.confirmText", {
                  names: conflicts.map((c) => `${c.name} (${roleName(c, t)})`).join(", "),
                })}
              </p>
              <div className="flex gap-2">
                <button className="btn btn-primary" disabled={decide.isPending} onClick={() => decide.mutate(ask)}>
                  {t("governance.sedute.conflict.confirm")}
                </button>
                <button className="btn" onClick={() => setAsk(null)}>
                  {t("governance.sedute.conflict.back")}
                </button>
              </div>
            </div>
          ) : !mode && purposeOf(it.purpose) !== "decisione" ? (
            <EsitiScopo
              purpose={purposeOf(it.purpose)}
              quorumReached={m.quorum.reached}
              pending={decide.isPending}
              attempt={attempt}
              setMode={setMode}
            />
          ) : !mode ? (
            <div className="decisioni">
              <button
                className="btn btn-primary py-1.5"
                disabled={decide.isPending || !m.quorum.reached}
                onClick={() => attempt("approved")}
              >
                {t("lavoro.governance.approve")}
              </button>
              <button
                className="btn py-1.5"
                disabled={!m.quorum.reached}
                onClick={() => setMode("approved_with_conditions")}
              >
                {t("lavoro.governance.withConditions")}
              </button>
              <button className="btn py-1.5" disabled={!m.quorum.reached} onClick={() => setMode("deferred")}>
                {t("lavoro.governance.defer")}
              </button>
              <button
                className="btn btn-danger py-1.5"
                disabled={!m.quorum.reached}
                onClick={() => setMode("rejected")}
              >
                {t("lavoro.governance.reject")}
              </button>
              <button className="btn py-1.5" disabled={decide.isPending} onClick={() => setMode("informational")}>
                {t("lavoro.governance.acknowledge")}
              </button>
              {!m.quorum.reached && (
                <span className="self-center text-[12px] text-danger">{t("lavoro.governance.noQuorum")}</span>
              )}
              {/* C38: «Respingi la chiude» è vero solo quando il punto decide un passo dell'iter; altrimenti resta agli atti. */}
              <p className="m-0 basis-full text-[12px] text-muted">
                {t(it.step_active ? "accordatura2.a.deferExplain" : "accordatura2.a.deferExplainAtti")}
              </p>
            </div>
          ) : (
            <form
              className="flex flex-col gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                attempt(mode);
              }}
            >
              {mode === "approved_with_conditions" && <CondizioniInput value={conditions} onChange={setConditions} />}
              <label className="flex flex-col gap-1">
                <span className="label">
                  {mode === "rejected" || mode === "deferred"
                    ? t("lavoro.governance.reason")
                    : t("lavoro.governance.notes")}
                </span>
                <textarea
                  className="field min-h-14"
                  required={mode === "rejected" || mode === "deferred"}
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                />
              </label>
              <div className="flex gap-2">
                <button
                  className={`btn ${mode === "rejected" ? "btn-danger" : "btn-primary"}`}
                  disabled={decide.isPending}
                >
                  {t("lavoro.governance.record", {
                    outcome: t(esitoScopo(it.purpose, mode) ?? OUTCOMES[mode] ?? "lavoro.governance.outcome.approved"),
                  })}
                </button>
                <button type="button" className="btn" onClick={() => setMode(null)}>
                  {t("lavoro.governance.cancel")}
                </button>
              </div>
            </form>
          )}
          <ErrorNote error={decide.error} />
        </div>
      )}
      <ErrorNote error={remove.error} />
    </li>
  );
}

function Proposals({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const t = useT();
  const portfolioApi = useMeetingApi();
  const [ref, setRef] = useState("");
  // C39: dopo l'aggiunta si dice se i membri sono stati avvisati e quanti.
  const [added, setAdded] = useState<string | null>(null);
  const add = useInvioUnico({
    mutationFn: (key: string) => portfolioApi.addItem(m.id, key),
    onSuccess: (d) => {
      setRef("");
      setAdded(
        d.status === "convened"
          ? (d.notified ?? 0) > 0
            ? t("comitato.agenda.addedNotified", { count: d.notified ?? 0 })
            : t("comitato.agenda.addedNobody")
          : t("comitato.agenda.addedLater"),
      );
      onDone(d);
    },
  });
  return (
    <div className="flex flex-col gap-2 pt-2">
      {m.proposals.length > 0 && (
        <>
          <span className="label text-muted">{t("lavoro.governance.waitingDecision")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {m.proposals.map((p) => (
              <li key={p.element_id} className="flex items-center gap-3 border-b border-hair py-1.5 text-[13px]">
                <span className="font-mono text-[12px] text-accent">{p.key}</span>
                <span className="min-w-0 flex-1 break-words">
                  {p.title}
                  {p.type && p.type !== "business_request" && (
                    <span className="ml-2 text-[11.5px] text-muted">{p.type_name}</span>
                  )}
                  {(p.fields ?? []).length > 0 && (
                    <span className="block text-[12px] text-muted">
                      {(p.fields ?? []).map((f) => `${f.name}: ${f.value}`).join(" · ")}
                    </span>
                  )}
                </span>
                {p.type === "business_request" || !p.type ? (
                  <span className="font-mono text-[12px] tabular">{moneyExact(p.amount_cents)}</span>
                ) : null}
                <button className="btn py-1" disabled={add.isPending} onClick={() => add.mutate(p.key)}>
                  {t("lavoro.governance.add")}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <form
        className="flex min-w-0 flex-col gap-2 sm:flex-row"
        onSubmit={(e) => {
          e.preventDefault();
          if (ref.trim()) add.mutate(ref.trim());
        }}
      >
        {/* Il punto per nome (G30): richieste e progetti, senza digitare la chiave. */}
        <EntitySelect
          kind="element"
          types={["business_request", "project"]}
          memory="punto-seduta"
          className="field max-w-sm"
          placeholder={t("selettori.seduta.cerca")}
          aria-label={t("selettori.seduta.punto")}
          value={ref}
          onChange={setRef}
          data-testid="punto-seduta"
        />
        <button className="btn shrink-0" disabled={add.isPending || !ref.trim()}>
          {t("lavoro.governance.addItem")}
        </button>
      </form>
      {added && !add.error && (
        <p role="status" className="m-0 text-[13px] font-semibold text-ok" data-testid="punto-aggiunto">
          {added}
        </p>
      )}
      <ErrorNote error={add.error} />
    </div>
  );
}

function Attendance({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const portfolioApi = useMeetingApi();
  const t = useT();
  const save = useMutation({
    mutationFn: (p: { member_id: string; present: boolean }) => portfolioApi.attendance(m.id, [p]),
    onSuccess: onDone,
  });
  const editable = m.can_manage && (m.status === "planned" || m.status === "convened" || m.status === "held");
  const q = m.quorum;
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("lavoro.governance.attendance")}</SectionTitle>
      <p className={`m-0 flex items-baseline gap-2 ${q.reached ? "text-ok" : "text-danger"}`}>
        <span className="font-mono text-[22px] font-bold tabular">{q.present}</span>
        <span className="text-[12.5px]">
          {t("lavoro.governance.quorumLine", {
            count: q.present,
            required: q.required,
            voting: q.voting,
            status: q.reached ? t("lavoro.governance.quorumReached") : t("lavoro.governance.quorumNot"),
          })}
        </span>
      </p>
      <ul className="m-0 flex list-none flex-col p-0">
        {m.attendance.map((a) => (
          <li key={a.member_id} className="flex items-center gap-2 border-b border-hair py-1.5">
            <label className="flex flex-1 items-center gap-2">
              <input
                type="checkbox"
                checked={a.present}
                disabled={!editable || save.isPending}
                onChange={(e) => save.mutate({ member_id: a.member_id, present: e.target.checked })}
              />
              <span>{a.name}</span>
              <span className="text-[12px] text-muted">
                {a.member_id === m.chair_id
                  ? t("lavoro.governance.roleChair")
                  : a.member_id === m.secretary_id
                    ? t("lavoro.governance.roleSecretary")
                    : ""}
                {!a.voting ? t("lavoro.governance.noVote") : ""}
              </span>
            </label>
            <span className={`text-[12px] ${a.present ? "font-semibold" : "text-muted"}`}>
              {a.present ? t("lavoro.governance.present") : t("lavoro.governance.absent")}
            </span>
          </li>
        ))}
      </ul>
      <ErrorNote error={save.error} />
    </section>
  );
}

function Minutes({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const portfolioApi = useMeetingApi();
  const t = useT();
  const [text, setText] = useState(m.minutes ?? m.minutes_draft);
  const [dirty, setDirty] = useState(false);
  useEffect(() => {
    if (!dirty) setText(m.minutes ?? m.minutes_draft);
  }, [m.minutes, m.minutes_draft, dirty]);
  const save = useMutation({
    mutationFn: () => portfolioApi.saveMinutes(m.id, text),
    onSuccess: (d) => {
      setDirty(false);
      onDone(d);
    },
  });
  const approve = useMutation({
    mutationFn: async () => {
      if (dirty) await portfolioApi.saveMinutes(m.id, text);
      return portfolioApi.approveMinutes(m.id);
    },
    onSuccess: (d) => {
      setDirty(false);
      onDone(d);
    },
  });
  // Dopo l'approvazione il verbale è immutabile: un clic non basta, serve la conferma in pagina (F41).
  const [confirming, setConfirming] = useState(false);
  const changedFromDraft = useMemo(
    () => m.minutes != null && m.minutes !== m.minutes_draft,
    [m.minutes, m.minutes_draft],
  );

  if (m.status === "minuted") {
    return (
      <section className="flex flex-col gap-2">
        <SectionTitle
          aside={<span className="text-[12px] font-semibold">{t("lavoro.governance.minutesApproved")}</span>}
        >
          {t("lavoro.governance.minutes")}
        </SectionTitle>
        <div className="text-[13px]">
          <PageMarkdown text={m.minutes ?? ""} compact />
        </div>
        <p className="m-0 border-t border-hair pt-2 text-[12px] text-muted">
          {t("lavoro.governance.approvedBy", {
            name: m.minutes_approved_by ?? "—",
            date: m.minutes_approved_at ? new Date(m.minutes_approved_at).toLocaleString(loc()) : "—",
          })}
          <br />
          <span className="font-mono break-all">SHA-256 {m.minutes_hash}</span>
        </p>
      </section>
    );
  }
  const editable = m.can_decide && m.status === "held";
  // Prima che la seduta inizi non ci sono presenze né decisioni: la bozza direbbe «nessuno presente, quorum non raggiunto».
  const notStarted = m.status === "planned" || m.status === "convened";
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={changedFromDraft && <span className="text-[12px] text-muted">{t("lavoro.governance.draftEdited")}</span>}
      >
        {t("lavoro.governance.minutes")}
      </SectionTitle>
      {!editable ? (
        <>
          <p className="m-0 text-[12.5px] text-muted">
            {m.status === "cancelled"
              ? t("lavoro.governance.minutesCanceled")
              : notStarted
                ? t("accordatura.b.minutes.notStarted")
                : t("lavoro.governance.minutesDraftInfo")}
          </p>
          {m.status !== "cancelled" && !notStarted && (
            <div className="max-h-72 overflow-auto border-l-2 border-hair pl-3 text-[12.5px] text-muted">
              <PageMarkdown text={m.minutes_draft} compact />
            </div>
          )}
        </>
      ) : (
        <>
          <textarea
            className="field min-h-[300px] text-[12.5px] leading-relaxed"
            aria-label={t("lavoro.governance.minutesAria")}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setDirty(true);
            }}
          />
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={save.isPending || !dirty} onClick={() => save.mutate()}>
              {t("lavoro.governance.saveDraft")}
            </button>
            <button
              className="btn"
              onClick={() => {
                setText(m.minutes_draft);
                setDirty(true);
              }}
            >
              {t("lavoro.governance.regenerate")}
            </button>
            {m.can_approve && !confirming && (
              <button className="btn btn-primary" disabled={approve.isPending} onClick={() => setConfirming(true)}>
                {t("lavoro.governance.approveMinutes")}
              </button>
            )}
          </div>
          {m.can_approve && confirming && (
            <div
              className="flex flex-col gap-2 border border-flag p-2"
              role="alertdialog"
              aria-label={t("governance.sedute.minutes.confirmTitle")}
              data-testid="conferma-verbale"
            >
              <span className="font-semibold">{t("governance.sedute.minutes.confirmTitle")}</span>
              <p className="m-0 text-[12.5px]">{t("governance.sedute.minutes.confirmText")}</p>
              <div className="flex flex-wrap gap-2">
                <button className="btn btn-primary" disabled={approve.isPending} onClick={() => approve.mutate()}>
                  {t("governance.sedute.minutes.confirm")}
                </button>
                <button className="btn" onClick={() => setConfirming(false)}>
                  {t("governance.sedute.minutes.back")}
                </button>
              </div>
            </div>
          )}
          {!m.can_approve && (
            <p className="m-0 text-[12px] text-muted">
              {m.chair
                ? t("lavoro.governance.chairApprovesNamed", { chair: m.chair })
                : t("lavoro.governance.chairApproves")}
            </p>
          )}
          <ErrorNote error={save.error ?? approve.error} />
        </>
      )}
    </section>
  );
}

/** Le decisioni che l'organo ha preso fuori seduta e che aspettano la ratifica (sola lettura: si ratifica in seduta). */
export function DaRatificare({ bodyId, cab = false }: { bodyId: string; cab?: boolean }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["to-ratify", bodyId, cab],
    queryFn: () =>
      cab
        ? call<{ items: RatifyItem[] }>("GET", "/devsecops/cab/bodies/" + bodyId + "/to-ratify")
        : derogheApi.toRatify(bodyId),
  });
  const items = q.data?.items ?? [];
  if (q.error) return <ErrorNote error={q.error} />;
  if (q.isPending || items.length === 0) return null;
  return (
    <section
      className="mt-2 flex flex-col gap-1 border-l-2 border-accent pl-3"
      aria-label={t("deroghe.ratifica.title", { count: items.length })}
      data-testid="organo-da-ratificare"
    >
      <h3 className="m-0 text-[13px] font-semibold">{t("deroghe.ratifica.title", { count: items.length })}</h3>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
        {items.map((it) => (
          <li key={it.element_id} className="flex flex-wrap gap-x-2">
            <span className="font-mono text-[12.5px]">
              {it.numbers.length ? it.numbers.join(", ") : it.element_key}
            </span>
            {cab ? (
              <Link to="/e/$key" params={{ key: it.element_key }}>
                {it.element_title}
              </Link>
            ) : (
              <span>{it.subject || it.element_title}</span>
            )}
            <span className="text-muted">
              {it.steps
                .map((s) => t("deroghe.ratifica.by", { name: s.decided_by, date: fmtDate(s.decided_at) }))
                .join("; ")}
            </span>
          </li>
        ))}
      </ul>
      <p className="m-0 text-[12.5px] text-muted">{t("deroghe.ratifica.hint")}</p>
    </section>
  );
}
