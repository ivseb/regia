import { Pages, usePages } from "../../components/Pages";
import { moduleOn } from "../../modules";
import { proposeSpaceKey } from "./kbKey";
import { EntitySelect, Select } from "../../components/select";
import { WhoApproves } from "../whoApproves/WhoApproves";
import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type FormEvent,
  type ReactNode,
} from "react";
import { Link, Navigate, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type Step } from "../../api";
import { portalDocumentsApi } from "../../api/portalDocumentsApi";
import {
  kb,
  type Comparison,
  type Home,
  type PageDetail,
  type Recent,
  type SearchHit,
  type Space,
  type SpaceView,
  type TreeNode,
  type VersionInfo,
} from "../../api/knowledgeApi";
import { headingsOf, PageMarkdown, citedKeys } from "../../components/kbMarkdown";
import { PageHeader, useMe } from "../../shell";
import { RelatedDiagrams } from "../ea/Proposal";
import { pathVisible } from "../../modules";
import { testingApi } from "../../api/testingApi";
import { ModuleChip } from "../../components/moduleIcon";
import { ago, date, DECISIONS, ErrorNote, SectionTitle, StageGate, Loading } from "../../components/ui";
import { Attachments, Comments } from "../collab/Collaboration";
import { EvidencePanel } from "./KnowledgeEvidence";
import { InlineLayer } from "./KnowledgeThreads";
import { ReadingsNotice, ReadingsSection } from "./KnowledgeReadings";
import { ExportDialog, ImportDialog, PageDownload, PagePrint } from "./KnowledgeTransfer";
import { useNarrow } from "../../components/timeline";
import { Dialog } from "../../components/work-ui";
import { useTypeNames } from "../../api/typesApi";
import { useT } from "../../i18n/react";
import { withTexts } from "../../i18n/core";
import { plandocApi } from "../../api/docplanApi";
import { fmtDate, fmtDateTime, fmtTime } from "../../i18n/format";
import { Trans } from "../../i18n/Trans";
import { EmptyState } from "../../components/emptyState";
import { ProcessProposals } from "../processes/ProcessProposals";
import { WaitingSignature } from "../approvals/WaitingSignature";
import { useDocumentRule } from "./useDocumentRule";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { useDebounced } from "../../lib/useDebounced";

// Knowledge (passo 19): «Documenti» con gli spazi e le pagine
// recenti, spazio con l'albero delle pagine e la ricerca, pagina con indice automatico,
// versioni e confronto, documento controllato con revisione e approvazione. L'editor si
// carica solo quando si modifica (KnowledgeEditor.tsx).

const PageEditor = lazy(() =>
  withTexts("editor", import("./KnowledgeEditor")).then((m) => ({ default: m.PageEditor })),
);

export type PageSearch = { view?: "history" | "edit"; v?: number; from?: number; to?: number; approved?: boolean };

function AccessBadge({ access }: { access: Space["access"] }) {
  const t = useT();
  return access === "restricted" ? (
    <span
      className="border border-flag px-1 text-[10.5px] font-semibold text-flag"
      title={t("knowledge.main.restricted.title")}
    >
      {t("knowledge.main.restricted.badge")}
    </span>
  ) : null;
}

function DocState({ state, category, controlled }: { state?: string; category?: string; controlled: boolean }) {
  if (!controlled || !state) return null;
  const cls =
    category === "done"
      ? "border-ok text-ok"
      : category === "in_progress"
        ? "border-accent text-accent"
        : category === "cancelled"
          ? "border-hair text-muted"
          : "border-rule text-fg";
  return <span className={`whitespace-nowrap border px-1 text-[10.5px] font-semibold uppercase ${cls}`}>{state}</span>;
}

// ---------------------------------------------------------------------
// Documenti: spazi e pagine recenti

// Il dispositivo conserva soltanto le chiavi. I titoli vengono risolti di nuovo con i permessi correnti.
function usePersonalPages() {
  const org = useQuery({ queryKey: ["me"], queryFn: api.me }).data?.active_tenant;
  const store = `regia.kb.${org?.member_id}`;
  function read(which: string): string[] {
    try {
      const keys = JSON.parse(localStorage.getItem(store + which) || "[]");
      return Array.isArray(keys) ? keys.filter((k) => typeof k === "string").slice(0, 40) : [];
    } catch {
      return [];
    }
  }
  const [favorites, setFavorites] = useState(() => read(".favorites"));
  const [recent, setRecent] = useState(() => read(".recent"));
  function update(key: string, star: boolean) {
    if (!org) return;
    const name = star ? ".favorites" : ".recent";
    const old = read(name);
    const rest = old.filter((x) => x !== key);
    const keys = star && old.includes(key) ? rest : [key, ...rest].slice(0, star ? 40 : 6);
    try {
      localStorage.setItem(store + name, JSON.stringify(keys));
    } catch {
      /* solo memoria */
    }
    if (star) setFavorites(keys);
    else setRecent(keys);
  }
  return { favorites, recent, update };
}

function DocumentDesk() {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [query, setQuery] = useState("");
  const draft = useQuery({ queryKey: ["kb", "private-list"], queryFn: kb.drafts, staleTime: 0 });
  const remove = useMutation({
    mutationFn: kb.discard,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["kb", "private-list"] }),
  });
  const { favorites, recent } = usePersonalPages();
  const keys = [...new Set([...favorites, ...recent])];
  const refs = useQuery({
    queryKey: ["kb", "personal", keys],
    queryFn: () => kb.refs(keys),
    enabled: keys.length > 0,
    staleTime: 0,
  });
  const links = (items: string[], label: string) => {
    const pages = items.map((k) => refs.data?.items.find((i) => i.key === k && i.type === "page")).filter((i) => !!i);
    if (!pages.length) return null;
    return (
      <section className="min-w-0 flex-1">
        <SectionTitle>{label}</SectionTitle>
        <div className="max-h-44 overflow-y-auto">
          {pages.map((p) => (
            <Link
              className="block truncate py-1 text-sm no-underline hover:underline"
              key={p.key}
              to="/documents/$key"
              params={{ key: p.key }}
            >
              <span className="font-mono text-xs text-muted">{p.key}</span> {p.title}
            </Link>
          ))}
        </div>
      </section>
    );
  };
  return (
    <div className="mb-5 flex flex-col gap-3 px-4 md:px-7">
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          nav({ to: "/search", search: { q: query.trim(), kind: "page" } });
        }}
      >
        <label className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="label">{t("knowledge.desk.search")}</span>
          <input
            type="search"
            className="field"
            placeholder={t("knowledge.desk.hint")}
            value={query}
            minLength={2}
            required
            onChange={(e) => setQuery(e.target.value)}
          />
        </label>
        <button type="submit" className="btn btn-primary" disabled={query.trim().length < 2}>
          {t("palette.submit")}
        </button>
      </form>
      <ErrorNote error={draft.error || remove.error} />
      {!!draft.data?.length && (
        <section className="rounded-lg border border-hair bg-sel/30 px-3 py-2">
          <SectionTitle>{t("knowledge.private.mine")}</SectionTitle>
          <div className="max-h-52 overflow-auto">
            {draft.data.map((d) => (
              <div key={d.id} className="flex flex-wrap items-center gap-2 border-t border-hair py-2">
                <div className="min-w-0 flex-1 text-sm">
                  <div className="truncate font-semibold">{d.title || t("knowledge.private.untitled")}</div>
                  <div className="text-xs text-muted">
                    {d.page || d.space} · {ago(d.updated_at)}
                  </div>
                </div>
                {d.page ? (
                  <Link className="btn" to="/documents/$key" params={{ key: d.page }} search={{ view: "edit" }}>
                    {t("knowledge.private.resume")}
                  </Link>
                ) : (
                  <Link className="btn" to="/documents/drafts/$id" params={{ id: d.id }}>
                    {t("knowledge.private.resume")}
                  </Link>
                )}
                <button
                  className="btn"
                  disabled={remove.isPending}
                  onClick={() => {
                    if (window.confirm(t("knowledge.private.check"))) remove.mutate(d);
                  }}
                >
                  {t("knowledge.private.delete")}
                </button>
              </div>
            ))}
          </div>
        </section>
      )}
      {!!refs.data?.items.length && (
        <div className="flex flex-col gap-3 md:flex-row">
          {links(favorites, t("knowledge.desk.stars"))}
          {links(recent, t("knowledge.desk.recent"))}
        </div>
      )}
    </div>
  );
}

export function KnowledgeHome() {
  const t = useT();
  const home = useQuery({ queryKey: ["kb", "home"], queryFn: kb.home });
  const [creating, setCreating] = useState(false);
  const [newDoc, setNewDoc] = useState(false);
  const h = home.data;
  const [filter, setFilter] = useState("");
  const term = filter.trim().toLocaleLowerCase();
  const spaces = (h?.spaces ?? []).filter((s) => (s.key + " " + s.name).toLocaleLowerCase().includes(term));
  // «Nuovo documento» con la scelta dello spazio: prima da
  // qui si poteva solo creare uno spazio, e il documento si cercava entrando in uno spazio.
  const writable = (h?.spaces ?? []).filter((s) => s.rights.write && !s.archived);
  return (
    <>
      <PageHeader
        path={t("knowledge.main.home.path")}
        title={t("knowledge.main.home.title")}
        actions={
          (writable.length > 0 || h?.can_create) && (
            <>
              {writable.length > 0 && (
                <button className="btn btn-primary" onClick={() => setNewDoc(true)}>
                  {t("knowledge.newDocument.nuovo")}
                </button>
              )}
              {h?.can_create && (
                <button className={writable.length > 0 ? "btn" : "btn btn-primary"} onClick={() => setCreating(true)}>
                  {t("knowledge.main.home.newSpace")}
                </button>
              )}
            </>
          )
        }
      />
      <DocumentDesk />
      {h && <IndicatorStrip h={h} />}
      <div className="grid min-w-0 grid-cols-1 gap-8 px-4 pb-10 md:px-7 lg:grid-cols-[minmax(0,1fr)_380px]">
        <section className="flex min-w-0 flex-col gap-2" aria-label={t("knowledge.main.home.spaces")}>
          <SectionTitle
            aside={<span className="font-mono text-[11.5px] text-muted tabular">{spaces.length || ""}</span>}
          >
            {t("knowledge.main.home.spaces")}
          </SectionTitle>
          <ErrorNote error={home.error} />
          {home.isPending && <Loading className="m-0 text-muted" />}
          {h && h.spaces.length === 0 && (
            <EmptyState
              title={t("work.vuoti.documenti.titolo")}
              text={t("work.vuoti.documenti.testo")}
              action={
                h.can_create ? (
                  <button className="btn btn-primary" onClick={() => setCreating(true)}>
                    {t("work.vuoti.documenti.azione")}
                  </button>
                ) : undefined
              }
            />
          )}
          {h && (h.spaces.length > 1 || filter) && (
            <input
              type="search"
              className="field"
              placeholder={t("ux.findSpace")}
              aria-label={t("ux.findSpace")}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
          )}
          {term && !spaces.length && (
            <p role="status" className="text-muted">
              {t("ux.noSpace")}
            </p>
          )}
          <ul className="m-0 flex list-none flex-col p-0">
            {spaces.map((s) => (
              <li key={s.id} className="mb-2 list-none">
                <Link
                  to="/documents/spaces/$space"
                  params={{ space: s.key }}
                  className="ux-space m-knowledge flex min-w-0 items-start gap-3 border border-hair bg-bg px-3 py-2.5 text-fg no-underline hover:text-accent"
                >
                  <ModuleChip module="knowledge" size="sm" />
                  <span className="w-14 shrink-0 pt-0.5 font-mono text-[12.5px] text-accent">{s.key}</span>
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="flex flex-wrap items-center gap-2 font-semibold">
                      {s.name} <AccessBadge access={s.access} />
                    </span>
                    {s.description && <span className="text-[12.5px] text-muted">{s.description}</span>}
                  </span>
                  <span className="hidden shrink-0 flex-col items-end text-[12px] text-muted sm:flex">
                    <span className="tabular">
                      {s.rights.read
                        ? t("knowledge.main.home.pages", { count: s.pages })
                        : t("knowledge.main.home.adminOnly")}
                    </span>
                    {s.updated_at && <span>{ago(s.updated_at)}</span>}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
          <ArchivedSpaces />
        </section>
        <div className="flex min-w-0 flex-col gap-8">
          {h && h.my_readings.length > 0 && <MyReadings items={h.my_readings} />}
          {h && h.to_review.length > 0 && <RecentList title={t("knowledge.main.home.toReview")} items={h.to_review} />}
          {h && h.review_due.length > 0 && (
            <div id="revisioni" className="scroll-mt-4">
              <RecentList
                title={t("knowledge.main.home.reviewDue")}
                items={h.review_due}
                total={h.indicators.review_overdue + h.indicators.review_soon}
              />
            </div>
          )}
          {h && h.open_threads.length > 0 && <OpenThreads items={h.open_threads} total={h.indicators.open_threads} />}
          {h && h.campaigns.length > 0 && <Campaigns items={h.campaigns} total={h.indicators.campaigns_active} />}
          {h && h.recent.length > 0 && <RecentList title={t("knowledge.main.home.recent")} items={h.recent} />}
        </div>
      </div>
      {creating && <NewSpaceDialog onClose={() => setCreating(false)} />}
      {newDoc && writable.length > 0 && (
        <NewPageDialog space={writable[0]} spaces={writable} onClose={() => setNewDoc(false)} />
      )}
    </>
  );
}

function Tile({
  label,
  value,
  note,
  tone,
  href,
}: {
  label: string;
  value: number;
  note: string;
  tone?: "danger" | "flag";
  href?: string;
}) {
  const color = value > 0 && tone === "danger" ? "text-danger" : value > 0 && tone === "flag" ? "text-flag" : "text-fg";
  const body = (
    <>
      <span className="text-[12.5px] text-muted">{label}</span>
      <span className={`text-[23px] leading-none font-bold tabular ${color}`}>{value}</span>
      <span className="text-[12px] text-muted">{note}</span>
    </>
  );
  const cls = "ux-metric flex min-w-0 flex-col gap-1.5 text-fg no-underline";
  return href ? (
    <a href={href} className={`${cls} hover:text-accent`}>
      {body}
    </a>
  ) : (
    <div className={cls}>{body}</div>
  );
}

/** Indicatori della home: revisioni scadute, commenti aperti, campagne di lettura. */
function IndicatorStrip({ h }: { h: Home }) {
  const t = useT();
  const i = h.indicators;
  if (h.spaces.length === 0 || !Object.values(i).some((n) => n > 0)) return null;
  return (
    <section
      aria-label={t("knowledge.main.ind.label")}
      className="grid grid-cols-2 gap-2 px-4 pb-5 md:px-7 lg:grid-cols-4"
    >
      {i.review_overdue + i.review_soon > 0 && (
        <Tile
          label={t("knowledge.main.ind.overdue")}
          value={i.review_overdue}
          tone="danger"
          note={
            i.review_soon > 0
              ? t("knowledge.main.ind.soon", { count: i.review_soon })
              : t("knowledge.main.ind.noneSoon")
          }
          href="#revisioni"
        />
      )}
      {i.open_threads > 0 && (
        <Tile
          label={t("knowledge.main.ind.openThreads")}
          value={i.open_threads}
          tone="flag"
          note={
            i.orphan_threads > 0
              ? t("knowledge.main.ind.orphans", { count: i.orphan_threads })
              : t("knowledge.main.ind.sentences")
          }
          href="#commenti-aperti"
        />
      )}
      {i.campaigns_active > 0 && (
        <Tile
          label={t("knowledge.main.ind.campaigns")}
          value={i.campaigns_active}
          tone="danger"
          note={
            i.campaigns_overdue > 0
              ? t("knowledge.main.ind.late", { count: i.campaigns_overdue })
              : i.readings_missing > 0
                ? t("knowledge.main.ind.missing", { count: i.readings_missing })
                : t("knowledge.main.ind.running")
          }
          href="#campagne"
        />
      )}
      {i.my_readings > 0 && (
        <Tile
          label={t("knowledge.main.ind.mine")}
          value={i.my_readings}
          tone="flag"
          note={t("knowledge.main.ind.mineWaiting")}
          href="#da-leggere"
        />
      )}
    </section>
  );
}

/** Quante righe della home si vedono insieme: le altre si sfogliano. */
const HOME_ROWS = 10;

/** Sotto un elenco della home: le pagine e, se il server ne ha mandate meno di quante ne conta, quante ne mancano. */
function HomeRest({ controls, shown, total = shown }: { controls: ReactNode; shown: number; total?: number }) {
  const t = useT();
  return (
    <>
      {controls}
      {total > shown && (
        <p className="m-0 text-[12.5px] text-muted">{t("knowledge.main.home.cut", { shown, total })}</p>
      )}
    </>
  );
}

function MyReadings({ items }: { items: Home["my_readings"] }) {
  const t = useT();
  const page = usePages(items, "readings", HOME_ROWS);
  return (
    <section id="da-leggere" className="flex scroll-mt-4 flex-col gap-1" aria-label={t("knowledge.main.mine.title")}>
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
        {t("knowledge.main.mine.title")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {page.items.map((r) => (
          <li key={r.key + r.name}>
            <Link
              to="/documents/$key"
              params={{ key: r.key }}
              hash="letture"
              className="flex min-w-0 flex-col py-1.5 text-fg no-underline hover:text-accent"
            >
              <span className="min-w-0 break-words">{r.title}</span>
              <span className="text-[11.5px] text-muted">
                <span className="font-mono">{r.key}</span>
                {t("knowledge.main.mine.version", { version: r.version })}
                {r.due && (
                  <span className={r.overdue ? "font-semibold text-danger" : ""}>
                    {t("knowledge.main.mine.due", { date: fmtDate(new Date(r.due + "T00:00:00")) })}
                  </span>
                )}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <HomeRest controls={page.controls} shown={items.length} />
    </section>
  );
}

function OpenThreads({ items, total }: { items: Home["open_threads"]; total: number }) {
  const t = useT();
  const page = usePages(items, "threads", HOME_ROWS);
  return (
    <section
      id="commenti-aperti"
      className="flex scroll-mt-4 flex-col gap-1"
      aria-label={t("knowledge.main.threads.title")}
    >
      <SectionTitle>{t("knowledge.main.threads.title")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {page.items.map((th) => (
          <li key={th.thread_id}>
            <Link
              to="/documents/$key"
              params={{ key: th.key }}
              className="flex min-w-0 flex-col gap-0.5 py-1.5 text-fg no-underline hover:text-accent"
            >
              <span className="min-w-0 break-words text-[12.5px] text-muted">
                «{th.quote}»{th.orphan ? t("knowledge.main.threads.gone") : ""}
              </span>
              <span className="min-w-0 break-words">{th.excerpt}</span>
              <span className="text-[11.5px] text-muted">
                {th.title} · {th.author} · {ago(th.updated_at)}
                {th.replies > 0 ? t("knowledge.main.threads.replies", { count: th.replies }) : ""}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <HomeRest controls={page.controls} shown={items.length} total={total} />
    </section>
  );
}

function Campaigns({ items, total }: { items: Home["campaigns"]; total: number }) {
  const t = useT();
  const page = usePages(items, "campaigns", HOME_ROWS);
  return (
    <section id="campagne" className="flex scroll-mt-4 flex-col gap-1" aria-label={t("knowledge.main.campaigns.title")}>
      <SectionTitle>{t("knowledge.main.campaigns.title")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {page.items.map((c) => (
          <li key={c.key + c.name}>
            <Link
              to="/documents/$key"
              params={{ key: c.key }}
              hash="letture"
              className="flex min-w-0 flex-col gap-1 py-1.5 text-fg no-underline hover:text-accent"
            >
              <span className="flex min-w-0 items-baseline justify-between gap-2">
                <span className="min-w-0 break-words">{c.title}</span>
                <span className="shrink-0 font-mono text-[12px] tabular">
                  {c.confirmed} / {c.total}
                </span>
              </span>
              <span className="h-1 w-full bg-hair">
                <span
                  className={`block h-full ${c.overdue ? "bg-danger" : "bg-accent"}`}
                  style={{ width: `${c.total ? Math.round((c.confirmed * 100) / c.total) : 0}%` }}
                />
              </span>
              <span className="text-[11.5px] text-muted">
                v{c.version}
                {c.due && (
                  <span className={c.overdue ? "font-semibold text-danger" : ""}>
                    {t("knowledge.main.mine.due", { date: fmtDate(new Date(c.due + "T00:00:00")) })}
                  </span>
                )}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <HomeRest controls={page.controls} shown={items.length} total={total} />
    </section>
  );
}

function RecentList({
  title,
  items,
  empty,
  total,
}: {
  title: string;
  items: Recent[];
  empty?: string;
  total?: number;
}) {
  const page = usePages(items, title, HOME_ROWS);
  return (
    <section className="flex flex-col gap-1" aria-label={title}>
      <SectionTitle>{title}</SectionTitle>
      {items.length === 0 && empty && <p className="m-0 text-[12.5px] text-muted">{empty}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {page.items.map((r) => (
          <li key={r.key}>
            <Link
              to="/documents/$key"
              params={{ key: r.key }}
              className="flex min-w-0 flex-col py-1.5 text-fg no-underline hover:text-accent"
            >
              <span className="flex min-w-0 items-baseline gap-2">
                <span className="min-w-0 break-words">{r.title}</span>
                <DocState state={r.state} category={r.state_category} controlled={r.controlled} />
              </span>
              <span className="text-[11.5px] text-muted">
                <span className="font-mono">{r.key}</span> · {r.space_name} · {ago(r.updated_at)}
                {r.updated_by ? ` · ${r.updated_by}` : ""}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <HomeRest controls={page.controls} shown={items.length} total={total} />
    </section>
  );
}

function NewSpaceDialog({ onClose }: { onClose: () => void }) {
  const t = useT();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [key, setKey] = useState("");
  const [touched, setTouched] = useState(false);
  const [description, setDescription] = useState("");
  const [access, setAccess] = useState<"open" | "restricted">("open");
  const auto = proposeSpaceKey(name);
  const create = useMutation({
    mutationFn: () => kb.createSpace({ key: touched ? key : auto, name, description, access }),
    onSuccess: (s) => {
      qc.invalidateQueries({ queryKey: ["kb"] });
      navigate({ to: "/documents/spaces/$space", params: { space: s.key } });
    },
  });
  return (
    <Dialog title={t("knowledge.main.newSpace.title")} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.newSpace.name")}</span>
          <input
            className="field"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t("knowledge.main.newSpace.namePh")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.newSpace.key")}</span>
          <input
            className="field font-mono uppercase"
            value={touched ? key : auto}
            onChange={(e) => {
              setTouched(true);
              setKey(e.target.value.toUpperCase());
            }}
            maxLength={20}
            pattern="[A-Z][A-Z0-9_]*"
            aria-describedby="chiave-aiuto"
          />
          <span id="chiave-aiuto" className="text-[12px] text-muted">
            {t("knowledge.main.newSpace.keyHelp", { key: (touched ? key : auto) || "DOC" })}
          </span>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.newSpace.description")}</span>
          <input className="field" value={description} onChange={(e) => setDescription(e.target.value)} />
        </label>
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className="label mb-1">{t("knowledge.main.newSpace.access")}</legend>
          <label className="flex items-start gap-2">
            <input
              type="radio"
              name="access"
              checked={access === "open"}
              onChange={() => setAccess("open")}
              className="mt-1"
            />
            <span>
              <span className="font-semibold">{t("knowledge.main.newSpace.open")}</span>
              <span className="block text-[12.5px] text-muted">{t("knowledge.main.newSpace.openHelp")}</span>
            </span>
          </label>
          <label className="flex items-start gap-2">
            <input
              type="radio"
              name="access"
              checked={access === "restricted"}
              onChange={() => setAccess("restricted")}
              className="mt-1"
            />
            <span>
              <span className="font-semibold">{t("knowledge.main.newSpace.restricted")}</span>
              <span className="block text-[12.5px] text-muted">{t("knowledge.main.newSpace.restrictedHelp")}</span>
            </span>
          </label>
        </fieldset>
        <ErrorNote error={create.error} />
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {t("knowledge.main.cancel")}
          </button>
          <button className="btn btn-primary" disabled={create.isPending || !name.trim()}>
            {t("knowledge.main.newSpace.create")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Albero delle pagine

type TreeIndex = { byParent: Map<string, TreeNode[]>; byId: Map<string, TreeNode>; byKey: Map<string, TreeNode> };

function indexTree(pages: TreeNode[]): TreeIndex {
  const byParent = new Map<string, TreeNode[]>();
  const byId = new Map<string, TreeNode>();
  const byKey = new Map<string, TreeNode>();
  for (const p of pages) {
    byId.set(p.id, p);
    byKey.set(p.key, p);
  }
  for (const p of pages) {
    const parent = p.parent_id && byId.has(p.parent_id) ? p.parent_id : "";
    byParent.set(parent, [...(byParent.get(parent) ?? []), p]);
  }
  return { byParent, byId, byKey };
}

function ancestors(idx: TreeIndex, key?: string): Set<string> {
  const out = new Set<string>();
  let n = key ? idx.byKey.get(key) : undefined;
  for (let i = 0; n && n.parent_id && i < 50; i++) {
    out.add(n.parent_id);
    n = idx.byId.get(n.parent_id);
  }
  return out;
}

function descendants(idx: TreeIndex, id: string): Set<string> {
  const out = new Set<string>([id]);
  const walk = (pid: string) => {
    for (const c of idx.byParent.get(pid) ?? []) {
      if (!out.has(c.id)) {
        out.add(c.id);
        walk(c.id);
      }
    }
  };
  walk(id);
  return out;
}

type ProjectGroup = { key: string; title: string; pages: TreeNode[] };

/** Le pagine di primo livello, con quelle di uno stesso progetto riunite nel posto della prima. */
function byProject(roots: TreeNode[]): (TreeNode | ProjectGroup)[] {
  const out: (TreeNode | ProjectGroup)[] = [];
  const groups = new Map<string, ProjectGroup>();
  for (const p of roots) {
    if (!p.project_key) {
      out.push(p);
      continue;
    }
    let g = groups.get(p.project_key);
    if (!g) {
      g = { key: p.project_key, title: p.project_title ?? "", pages: [] };
      groups.set(p.project_key, g);
      out.push(g);
    }
    g.pages.push(p);
  }
  return out;
}

/** «PRJ-5 · Disdetta delle polizze: Analisi tecnica» → «Analisi tecnica»: sotto il progetto il resto è già scritto. */
function shortTitle(p: TreeNode): string {
  const head = `${p.project_key} · ${p.project_title}: `;
  return p.title.startsWith(head) ? p.title.slice(head.length) : p.title;
}

/** Il progetto del ramo in cui sta la pagina: lo dice la pagina di primo livello. */
function projectOf(idx: TreeIndex, key?: string): string | undefined {
  let n = key ? idx.byKey.get(key) : undefined;
  for (let i = 0; n?.parent_id && idx.byId.has(n.parent_id) && i < 50; i++) n = idx.byId.get(n.parent_id);
  return n?.project_key;
}

type DropZone = "before" | "inside" | "after";

function SpaceTree({ view, current, onPick }: { view: SpaceView; current?: string; onPick?: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const idx = useMemo(() => indexTree(view.pages), [view.pages]);
  // I documenti dei progetti stanno sotto il loro progetto, chiuso tranne quello della pagina aperta: nello
  // spazio di tutti i progetti l'elenco era lungo un centinaio di righe.
  const openFor = () =>
    new Set([...ancestors(idx, current), ...(projectOf(idx, current) ? ["project:" + projectOf(idx, current)] : [])]);
  const [open, setOpen] = useState<Set<string>>(openFor);
  const [filter, setFilter] = useState("");
  const [drag, setDrag] = useState<{ key: string; over?: string; zone?: DropZone } | null>(null);
  const narrow = useNarrow();
  const canDrag = view.space.rights.write && !narrow;
  useEffect(() => {
    setOpen((o) => new Set([...o, ...openFor()]));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [idx, current]);
  const move = useMutation({
    mutationFn: (m: { key: string; parent?: string; after?: string; before?: string }) =>
      kb.move(m.key, { parent: m.parent, after: m.after, before: m.before }),
    onSettled: () => qc.invalidateQueries({ queryKey: ["kb"] }),
  });
  const toggle = (id: string) =>
    setOpen((o) => {
      const n = new Set(o);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });
  const zoneOf = (e: DragEvent<HTMLElement>): DropZone => {
    const r = e.currentTarget.getBoundingClientRect();
    const y = (e.clientY - r.top) / r.height;
    return y < 0.28 ? "before" : y > 0.72 ? "after" : "inside";
  };
  const drop = (target: TreeNode, zone: DropZone) => {
    if (!drag || drag.key === target.key) return;
    const src = idx.byKey.get(drag.key);
    if (!src || descendants(idx, src.id).has(target.id)) return;
    const parentKey = target.parent_id ? (idx.byId.get(target.parent_id)?.key ?? "") : "";
    if (zone === "inside") {
      move.mutate({ key: src.key, parent: target.key });
      setOpen((o) => new Set([...o, target.id]));
    } else move.mutate({ key: src.key, parent: parentKey, [zone]: target.key });
  };
  const f = filter.trim().toLowerCase();
  const matches = useMemo(
    () => (f ? view.pages.filter((p) => p.title.toLowerCase().includes(f) || p.key.toLowerCase().includes(f)) : []),
    [f, view.pages],
  );
  const roots = useMemo(() => byProject(idx.byParent.get("") ?? []), [idx]);
  const focused = useMemo(() => {
    if (!current) return -1;
    const parents = ancestors(idx, current);
    const relevant = (p: TreeNode) => p.key === current || parents.has(p.id);
    return roots.findIndex((p) => ("pages" in p ? p.pages.some(relevant) : relevant(p)));
  }, [roots, idx, current]);
  const top = usePages(roots, JSON.stringify([view.space.name, current]), 40, focused);
  const found = usePages(matches, f, 40);
  const [expanded, setExpanded] = useState<Record<string, number>>({});
  const branch = (id: string, rows: TreeNode[], depth: number) => {
    const start = (expanded[id] ?? 0) * 40;
    const target = rows.findIndex((r) => r.key === current || open.has(r.id));
    const page = Math.min(
      expanded[id] === undefined && target >= 0 ? Math.floor(target / 40) : start / 40,
      Math.max(0, Math.ceil(rows.length / 40) - 1),
    );
    return (
      <>
        {rows.length > 40 && (
          <li role="none">
            <Pages
              page={page}
              more={rows.length > (page + 1) * 40}
              size={40}
              total={rows.length}
              change={(n) => setExpanded((s) => ({ ...s, [id]: n }))}
            />
          </li>
        )}
        {rows.slice(page * 40, page * 40 + 40).map((r) => node(r, depth))}
      </>
    );
  };
  const node = (p: TreeNode, depth: number): ReactNode => {
    const kids = idx.byParent.get(p.id) ?? [];
    const isOpen = open.has(p.id);
    const active = p.key === current;
    const over = drag?.over === p.key ? drag.zone : undefined;
    return (
      <li
        key={p.id}
        role="treeitem"
        aria-expanded={kids.length ? isOpen : undefined}
        aria-selected={active}
        className="flex flex-col"
      >
        <div
          className={`flex min-w-0 items-center gap-1 border-y ${over === "before" ? "border-t-accent border-b-transparent" : over === "after" ? "border-b-accent border-t-transparent" : "border-transparent"} ${over === "inside" ? "bg-sel" : active ? "bg-sel" : ""}`}
          style={{ paddingLeft: depth * 14 }}
          draggable={canDrag}
          onDragStart={(e) => {
            e.dataTransfer.effectAllowed = "move";
            e.dataTransfer.setData("text/plain", p.key);
            setDrag({ key: p.key });
          }}
          onDragEnd={() => setDrag(null)}
          onDragOver={(e) => {
            if (!drag) return;
            e.preventDefault();
            const zone = zoneOf(e);
            if (drag.over !== p.key || drag.zone !== zone) setDrag({ ...drag, over: p.key, zone });
          }}
          onDrop={(e) => {
            e.preventDefault();
            drop(p, zoneOf(e));
            setDrag(null);
          }}
        >
          <button
            type="button"
            className={`flex size-6 shrink-0 items-center justify-center text-muted hover:text-fg max-md:size-11 ${kids.length ? "" : "invisible"}`}
            aria-label={
              isOpen
                ? t("knowledge.main.tree.close", { title: p.title })
                : t("knowledge.main.tree.open", { title: p.title })
            }
            onClick={() => toggle(p.id)}
            tabIndex={kids.length ? 0 : -1}
          >
            <span aria-hidden="true" className={`inline-block transition-transform ${isOpen ? "rotate-90" : ""}`}>
              ›
            </span>
          </button>
          <Link
            to="/documents/$key"
            params={{ key: p.key }}
            onClick={onPick}
            className={`flex min-w-0 flex-1 items-baseline gap-1.5 py-1 pr-2 no-underline max-md:min-h-11 max-md:items-center ${active ? "font-semibold text-accent" : "text-fg hover:text-accent"}`}
            aria-current={active ? "page" : undefined}
          >
            <span aria-hidden="true" className="m-knowledge relative top-px inline-block size-2 shrink-0 bg-mc" />
            <span className="min-w-0 break-words">{p.project_key ? shortTitle(p) : p.title}</span>
            {p.controlled && p.state && <span className="shrink-0 text-[10.5px] text-muted">{p.state}</span>}
          </Link>
        </div>
        {kids.length > 0 && isOpen && (
          <ul role="group" className="m-0 flex list-none flex-col p-0">
            {branch(p.id, kids, depth + 1)}
          </ul>
        )}
      </li>
    );
  };
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <input
        className="field py-1.5"
        type="search"
        placeholder={t("knowledge.main.tree.filter")}
        aria-label={t("knowledge.main.tree.filter")}
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <ErrorNote error={move.error} />
      {f ? found.controls : top.controls}
      {f ? (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("knowledge.main.tree.found")}>
          {found.items.map((p) => (
            <li key={p.id}>
              <Link
                to="/documents/$key"
                params={{ key: p.key }}
                onClick={onPick}
                className="flex min-w-0 flex-col py-1 text-fg no-underline hover:text-accent max-md:min-h-11 max-md:justify-center"
              >
                <span className="min-w-0 break-words">{p.title}</span>
                <span className="font-mono text-[11px] text-muted">{p.key}</span>
              </Link>
            </li>
          ))}
          {matches.length === 0 && (
            <li className="text-[12.5px] text-muted">{t("knowledge.main.tree.noMatch", { filter })}</li>
          )}
        </ul>
      ) : (
        <ul
          role="tree"
          aria-label={t("knowledge.main.tree.pagesOf", { name: view.space.name })}
          className="m-0 flex list-none flex-col p-0 text-[13px]"
        >
          {top.items.map((x) => {
            if (!("pages" in x)) return node(x, 0);
            const id = "project:" + x.key;
            const isOpen = open.has(id);
            return (
              <li
                key={id}
                role="treeitem"
                aria-expanded={isOpen}
                aria-selected={false}
                className="flex flex-col"
                data-testid="albero-progetto"
              >
                <button
                  type="button"
                  className="flex min-w-0 items-baseline gap-1.5 border-0 bg-transparent py-1 pr-2 text-left text-fg hover:text-accent max-md:min-h-11 max-md:items-center"
                  onClick={() => toggle(id)}
                >
                  <span
                    aria-hidden="true"
                    className={`inline-block w-6 shrink-0 text-center text-muted transition-transform ${isOpen ? "rotate-90" : ""}`}
                  >
                    ›
                  </span>
                  <span className="min-w-0 flex-1 break-words">
                    <span className="font-mono text-[11.5px] text-muted">{x.key}</span> {x.title}
                  </span>
                  <span className="shrink-0 font-mono text-[11px] text-muted">{x.pages.length}</span>
                </button>
                {isOpen && (
                  <ul role="group" className="m-0 flex list-none flex-col p-0">
                    {branch("project:" + x.key, x.pages, 1)}
                  </ul>
                )}
              </li>
            );
          })}
          {view.pages.length === 0 && <li className="text-[12.5px] text-muted">{t("knowledge.main.tree.empty")}</li>}
        </ul>
      )}
      {canDrag && view.pages.length > 1 && (
        <p className="m-0 text-[11.5px] text-muted">{t("knowledge.main.tree.dragHint")}</p>
      )}
    </div>
  );
}

/** Spazio con l'albero a sinistra (sotto i 1024 px a scomparsa). */
function useBrowse(space: string, page = 0, parent = "", title = "") {
  return useQuery({
    queryKey: ["kb", "tree", space, "browse", parent, title, page],
    queryFn: () => kb.browse(space, page, parent, title),
    staleTime: 15000,
  });
}

// Il filtro cerca in tutto lo spazio, non solo nella pagina visibile.
function BranchTree({ view, current, onPick }: { view: SpaceView; current?: string; onPick: () => void }) {
  const t = useT();
  const [word, setWord] = useState("");
  const title = useDebounced(word.trim(), 220);
  const [trail, drill] = useState<TreeNode[]>([]);
  const [page, go] = useState(0);
  const [all, loadAll] = useState(false);
  const parent = trail.at(-1);
  const rows = useBrowse(view.space.key, page, title ? "" : parent?.key, title);
  const full = useQuery({
    queryKey: ["kb", "tree", view.space.key],
    queryFn: () => kb.tree(view.space.key),
    enabled: all,
  });
  if (all && full.data) return <SpaceTree view={full.data} current={current} onPick={onPick} />;
  const enter = (next: TreeNode[]) => {
    drill(next);
    go(0);
    setWord("");
  };
  return (
    <nav className="flex min-w-0 flex-col gap-2 text-sm [overflow-wrap:anywhere]" data-testid="space-branches">
      <input
        type="search"
        className="field"
        placeholder={t("knowledge.main.tree.filter")}
        aria-label={t("knowledge.main.tree.filter")}
        value={word}
        onChange={(e) => {
          setWord(e.target.value);
          go(0);
        }}
      />
      {parent && !title && (
        <div className="flex flex-col items-start">
          <button type="button" className="touch-44 text-accent underline" onClick={() => enter(trail.slice(0, -1))}>
            ‹ {trail.at(-2)?.title || view.space.name}
          </button>
          <strong>{parent.title}</strong>
        </div>
      )}
      {current && !parent && !title && (
        <Link className="touch-44" to="/documents/$key" params={{ key: current }} aria-current="page">
          {current}
        </Link>
      )}
      <ErrorNote error={rows.error || full.error} />
      {(rows.isPending || full.isFetching) && <Loading />}
      <Pages page={page} more={!!rows.data?.more} change={go} busy={rows.isFetching} />
      {rows.data && !rows.data.pages.length && (
        <p role="status">{word.trim() ? t("scale.empty") : t("knowledge.main.tree.empty")}</p>
      )}
      {rows.data?.pages.map((p) => (
        <div key={p.key} className="flex min-w-0 items-center gap-1">
          <Link
            onClick={onPick}
            to="/documents/$key"
            params={{ key: p.key }}
            className="touch-44 min-w-0 flex-1 text-fg no-underline hover:underline max-md:flex max-md:items-center"
            aria-current={p.key === current ? "page" : undefined}
          >
            {p.title}
          </Link>
          {rows.data.folders?.includes(p.id) && (
            <button
              type="button"
              className="btn touch-44"
              aria-label={t("knowledge.main.tree.open", { title: p.title })}
              onClick={() => enter(title ? [p] : [...trail, p])}
            >
              ›
            </button>
          )}
        </div>
      ))}
      <button type="button" className="touch-44 text-left text-xs text-accent underline" onClick={() => loadAll(true)}>
        {t("scale.fullTree", { n: view.space.pages })}
      </button>
    </nav>
  );
}

function SpaceShell({
  spaceKey,
  current,
  children,
  aside,
}: {
  spaceKey: string;
  current?: string;
  children: ReactNode;
  aside?: ReactNode;
}) {
  const t = useT();
  const tn = useTypeNames();
  const view = useBrowse(spaceKey);
  const [drawer, setDrawer] = useState(false);
  const treeTrigger = useRef<HTMLButtonElement>(null);
  function closeTree() {
    setDrawer(false);
    treeTrigger.current?.focus({ preventScroll: true });
  }
  const [creating, setCreating] = useState(false);
  const v = view.data;
  useEffect(() => setDrawer(false), [current]);
  if (view.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={view.error} />
      </div>
    );
  const nav = v && (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="flex items-center gap-2">
        <Link
          to="/documents/spaces/$space"
          params={{ space: v.space.key }}
          className="min-w-0 flex-1 break-words font-bold text-fg no-underline hover:text-accent"
        >
          {v.space.name}
        </Link>
        <AccessBadge access={v.space.access} />
      </div>
      {v.space.rights.write && (
        <button className="btn justify-center" onClick={() => setCreating(true)}>
          {tn.create("page", t("knowledge.main.page.noun"))}
        </button>
      )}
      {v.paged ? (
        <BranchTree key={v.space.key} view={v} current={current} onPick={() => setDrawer(false)} />
      ) : (
        <SpaceTree view={v} current={current} onPick={() => setDrawer(false)} />
      )}
    </div>
  );
  return (
    <div className="flex min-w-0 flex-1 flex-col lg:flex-row">
      <aside
        aria-label={t("knowledge.main.shell.pagesOfSpace")}
        className="hidden w-[272px] shrink-0 border-r border-hair px-4 py-5 lg:sticky lg:top-0 lg:block lg:h-screen lg:overflow-y-auto"
      >
        {nav ?? <Loading className="m-0 text-muted" />}
      </aside>
      <div className="flex items-center gap-2 border-b border-hair px-4 py-2 lg:hidden">
        <button
          ref={treeTrigger}
          className="btn py-1"
          aria-expanded={drawer}
          aria-controls="albero-mobile"
          onClick={() => setDrawer(true)}
        >
          {t("knowledge.main.shell.pages")}
        </button>
        <span className="min-w-0 flex-1 break-words text-[12.5px] text-muted">{v?.space.name}</span>
      </div>
      {drawer && (
        <div
          className="fixed inset-0 z-[55] flex bg-fg/30 lg:hidden"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) {
              e.preventDefault();
              closeTree();
            }
          }}
        >
          <div
            id="albero-mobile"
            role="dialog"
            aria-modal="true"
            aria-label={t("knowledge.main.shell.pagesOfSpace")}
            className="flex h-full w-[86%] max-w-[340px] flex-col gap-3 overflow-y-auto border-r-2 border-rule bg-bg p-4"
            onKeyDown={(e) => {
              if (e.defaultPrevented || e.nativeEvent.isComposing || creating) return;
              if (e.key === "Escape") {
                e.preventDefault();
                e.stopPropagation();
                closeTree();
              }
              if (e.key !== "Tab") return;
              const items = Array.from(
                e.currentTarget.querySelectorAll<HTMLElement>("button:enabled, a[href], input:enabled"),
              ).filter(
                (el) => el.tabIndex >= 0 && el.getClientRects().length && getComputedStyle(el).visibility === "visible",
              );
              if (items.length && e.target === (e.shiftKey ? items[0] : items.at(-1))) {
                e.preventDefault();
                (e.shiftKey ? items.at(-1) : items[0])?.focus();
              }
            }}
          >
            <button type="button" autoFocus className="btn touch-44 shrink-0 self-end" onClick={closeTree}>
              {t("knowledge.main.close")}
            </button>
            {nav}
          </div>
        </div>
      )}
      <div className="flex min-w-0 flex-1">
        <div className="min-w-0 flex-1">{children}</div>
        {aside}
      </div>
      {creating && v && <NewPageDialog space={v.space} parent={current} onClose={() => setCreating(false)} />}
    </div>
  );
}

/**
 * Nuova pagina in uno spazio. Con `spaces` (da «Nuovo documento» della home dei documenti) lo spazio
 * si sceglie nella finestra stessa, e con lui i modelli.
 */
function NewPageDialog({
  space: first,
  spaces,
  parent,
  onClose,
}: {
  space: Space;
  spaces?: Space[];
  parent?: string;
  onClose: () => void;
}) {
  const t = useT();
  const tn = useTypeNames();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [chosen, setChosen] = useState(spaces && spaces.length > 1 ? "" : first.key);
  const space = spaces?.find((s) => s.key === chosen) ?? first;
  const templates = useQuery({
    queryKey: ["kb", "templates", space.key],
    queryFn: () => kb.templates(space.key),
    enabled: !!chosen,
  });
  const [title, setTitle] = useState("");
  const [template, setTemplate] = useState("");
  const candidate = useDebounced(title.trim(), 350);
  const similar = useQuery({
    queryKey: ["kb", "similar", chosen, candidate],
    queryFn: () => kb.search(chosen, candidate),
    enabled: !!chosen && candidate.length >= 4,
    retry: false,
  });
  const [asChild, setAsChild] = useState(!!parent);
  const create = useMutation({
    mutationFn: () =>
      kb.writeDraft({ space: space.key, title, template: template || undefined, parent: asChild ? parent : undefined }),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["kb"] });
      navigate({ to: "/documents/drafts/$id", params: { id: p.id } });
    },
  });
  const list = (templates.data?.items ?? []).filter((tp) => !tp.archived);
  return (
    <Dialog
      title={
        !chosen
          ? t("knowledge.newDocument.nuovo")
          : t("knowledge.main.newPage.title", {
              create: tn.create("page", t("knowledge.main.page.noun")),
              space: space.name,
            })
      }
      onClose={onClose}
      wide
    >
      <form
        className="flex flex-col gap-3"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (chosen) create.mutate();
        }}
      >
        {spaces && spaces.length > 1 && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("knowledge.newDocument.spazio")}</span>
            <Select
              className="field"
              value={chosen}
              onChange={(e) => {
                setChosen(e.target.value);
                setTemplate("");
              }}
            >
              <option value="">{t("knowledge.desk.pick")}</option>
              {spaces.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.name} ({s.key})
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.newPage.titleField")}</span>
          <input className="field" required value={title} onChange={(e) => setTitle(e.target.value)} maxLength={500} />
        </label>
        {!!similar.data?.items.length && candidate === title.trim() && (
          <div className="text-sm text-muted">
            {t("knowledge.desk.similar")}
            {similar.data.items.slice(0, 3).map((p) => (
              <Link className="block truncate" target="_blank" key={p.key} to="/documents/$key" params={{ key: p.key }}>
                {p.key} · {p.title}
              </Link>
            ))}
          </div>
        )}
        {parent && (
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={asChild} onChange={(e) => setAsChild(e.target.checked)} />
            {t("knowledge.main.newPage.asChild", { parent })}
          </label>
        )}
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label mb-1">{t("knowledge.main.newPage.template")}</legend>
          <ErrorNote error={templates.error} />
          <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
            {[
              {
                id: "",
                key: "",
                name: t("knowledge.main.newPage.blank"),
                description: t("knowledge.main.newPage.blankHelp"),
                controlled: false,
              },
              ...list,
            ].map((tp) => (
              <label
                key={tp.key || "vuota"}
                className={`flex cursor-pointer items-start gap-2 border p-2 ${template === tp.key ? "border-accent bg-sel" : "border-hair hover:border-rule"}`}
              >
                <input
                  type="radio"
                  name="template"
                  checked={template === tp.key}
                  onChange={() => setTemplate(tp.key)}
                  className="mt-1"
                />
                <span className="flex min-w-0 flex-col">
                  <span className="font-semibold">
                    {tp.name}
                    {tp.controlled && (
                      <span className="ml-1.5 text-[10.5px] font-semibold text-flag">
                        {t("knowledge.main.controlledBadge")}
                      </span>
                    )}
                  </span>
                  <span className="text-[12px] text-muted">{tp.description}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>
        {chosen && (
          <div className="rounded bg-sel/50 p-3 text-[14px]">
            <p className="m-0">{t("knowledge.private.notice", { name: space.name })}</p>
            <span className="text-xs text-muted">
              {t(space.access === "open" ? "knowledge.desk.open" : "knowledge.desk.restricted")} ·{" "}
              {t(
                list.find((v) => v.key === template)?.controlled
                  ? "knowledge.main.controlledBadge"
                  : "knowledge.transfer.uncontrolled",
              )}
            </span>
          </div>
        )}
        {template && (
          <details>
            <summary className="cursor-pointer">{t("knowledge.private.preview")}</summary>
            <div className="max-h-52 overflow-auto p-2 text-sm">
              <PageMarkdown text={list.find((v) => v.key === template)?.body ?? ""} />
            </div>
          </details>
        )}
        <ErrorNote error={create.error} />
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {t("knowledge.main.cancel")}
          </button>
          <button className="btn btn-primary" disabled={!chosen || create.isPending || !title.trim()}>
            {t("knowledge.desk.create")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Spazio: presentazione, ricerca, impostazioni

export function SpacePage({ spaceKey, q, onSearch }: { spaceKey: string; q?: string; onSearch: (q: string) => void }) {
  const t = useT();
  const tn = useTypeNames();
  const view = useBrowse(spaceKey);
  const [text, setText] = useState(q ?? "");
  const debounced = useDebounced(text.trim(), 250);
  useEffect(() => {
    if ((q ?? "") !== debounced) onSearch(debounced);
    // onSearch cambia a ogni render del router: basta il testo.
  }, [debounced]); // eslint-disable-line react-hooks/exhaustive-deps
  const found = useQuery({
    queryKey: ["kb", "search", spaceKey, debounced],
    queryFn: () => kb.search(spaceKey, debounced),
    enabled: debounced.length >= 2,
  });
  const v = view.data;
  const [transfer, setTransfer] = useState<"export" | "import" | null>(null);
  const [pos, turn] = useState({ key: spaceKey, index: 0 });
  const index = pos.key === spaceKey ? pos.index : 0;
  const branch = useBrowse(spaceKey, index);
  const recent = useMemo(
    () => v?.recent ?? [...(v?.pages ?? [])].sort((a, b) => b.updated_at.localeCompare(a.updated_at)).slice(0, 12),
    [v],
  );
  const roots = useMemo(() => (v?.pages ?? []).filter((p) => !p.parent_id), [v]);
  const sections = usePages(roots, spaceKey, 30);
  useEffect(() => {
    if (v) document.title = t("knowledge.main.space.docTitle", { name: v.space.name });
    return () => {
      document.title = "Regia";
    };
  }, [v]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <SpaceShell spaceKey={spaceKey}>
      <div className="flex max-w-[920px] min-w-0 flex-col gap-6 px-4 py-6 md:px-8">
        <header className="flex flex-wrap items-end gap-3">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="font-mono text-[11.5px] text-muted">
              <Link to="/documents" className="text-muted no-underline hover:text-accent">
                {t("knowledge.main.space.crumb")}
              </Link>{" "}
              / {spaceKey}
            </span>
            <h1 className="m-0 text-[30px] leading-[1.05] font-bold tracking-[-0.025em]">
              {v?.space.name ?? spaceKey}
            </h1>
            {v?.space.description && <p className="m-0 text-muted">{v.space.description}</p>}
          </div>
          <div className="ml-auto flex flex-wrap gap-2">
            {v && (
              <button className="btn" onClick={() => setTransfer("export")}>
                {t("knowledge.main.space.export")}
              </button>
            )}
            {v?.space.rights.write && (
              <button className="btn" onClick={() => setTransfer("import")}>
                {t("knowledge.main.space.import")}
              </button>
            )}
            {v?.space.rights.manage && (
              <Link to="/documents/spaces/$space/settings" params={{ space: spaceKey }} className="btn no-underline">
                {t("knowledge.main.space.settings")}
              </Link>
            )}
          </div>
        </header>
        {v?.space.archived && (
          <p role="status" className="m-0 border-l-2 border-flag pl-3 text-[13px]" data-testid="spazio-archiviato">
            {t("knowledge.base.archiviato")}
          </p>
        )}
        {transfer === "export" && <ExportDialog space={spaceKey} onClose={() => setTransfer(null)} />}
        {transfer === "import" && <ImportDialog space={spaceKey} onClose={() => setTransfer(null)} />}
        <div role="search" className="flex flex-col gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("knowledge.main.space.search")}</span>
            <input
              className="field"
              type="search"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder={t("knowledge.main.space.searchPh")}
            />
          </label>
          <ErrorNote error={found.error} />
          {debounced.length >= 2 && found.data && (
            <SearchResults hits={found.data.items} more={found.data.more} text={debounced} />
          )}
        </div>
        {debounced.length < 2 && v && (
          <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,16rem),1fr))] gap-8">
            <section className="flex flex-col gap-1">
              <SectionTitle>{t("knowledge.main.space.sections")}</SectionTitle>
              {v.paged ? (
                <>
                  <Pages
                    page={index}
                    more={!!branch.data?.more}
                    busy={branch.isFetching}
                    change={(i) => turn({ key: spaceKey, index: i })}
                  />
                  <ErrorNote error={branch.error} />
                  {branch.isPending && <Loading />}
                </>
              ) : (
                sections.controls
              )}
              {roots.length === 0 && (
                <p className="m-0 text-[12.5px] text-muted">
                  {t("knowledge.main.space.noItems")}{" "}
                  {v.space.rights.write
                    ? t("knowledge.main.space.start", { create: tn.create("page", t("knowledge.main.page.noun")) })
                    : ""}
                </p>
              )}
              <ul className="m-0 flex list-none flex-col p-0">
                {(v.paged ? (branch.data?.pages ?? []) : sections.items).map((p) => (
                  <li key={p.id}>
                    <Link
                      to="/documents/$key"
                      params={{ key: p.key }}
                      className="flex items-baseline gap-2 py-1 text-fg no-underline hover:text-accent"
                    >
                      <span className="min-w-0 break-words">{p.title}</span>
                      <DocState state={p.state} category={p.state_category} controlled={p.controlled} />
                    </Link>
                  </li>
                ))}
              </ul>
            </section>
            {recent.length > 0 && (
              <section className="flex flex-col gap-1">
                <SectionTitle>{t("knowledge.main.space.recent")}</SectionTitle>
                <ul className="m-0 flex list-none flex-col p-0">
                  {recent.map((p) => (
                    <li key={p.id}>
                      <Link
                        to="/documents/$key"
                        params={{ key: p.key }}
                        className="flex items-baseline justify-between gap-2 py-1 text-fg no-underline hover:text-accent"
                      >
                        <span className="min-w-0 break-words">{p.title}</span>
                        <span className="shrink-0 text-[11.5px] text-muted">{ago(p.updated_at)}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </div>
        )}
      </div>
    </SpaceShell>
  );
}

/** Evidenzia nel titolo le parole cercate (prefissi). */
function highlight(title: string, text: string): ReactNode {
  const words = text
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter((w) => w.length > 1)
    .map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (!words.length) return title;
  const re = new RegExp(`(${words.join("|")})`, "giu");
  return title.split(re).map((part, i) =>
    i % 2 ? (
      <mark key={i} className="bg-sel font-semibold text-fg">
        {part}
      </mark>
    ) : (
      part
    ),
  );
}

function SearchResults({ hits, more, text }: { hits: SearchHit[]; more: boolean; text: string }) {
  const t = useT();
  if (hits.length === 0) return <p className="m-0 text-muted">{t("knowledge.main.search.none", { text })}</p>;
  return (
    <>
      <ol className="m-0 flex list-none flex-col p-0" aria-label={t("knowledge.main.search.results")}>
        {hits.map((h) => (
          <li key={h.key} className="border-b border-hair">
            <Link
              to="/documents/$key"
              params={{ key: h.key }}
              className="flex flex-col gap-0.5 py-2 text-fg no-underline hover:text-accent"
            >
              <span className="flex items-baseline gap-2">
                <span className="font-semibold">{highlight(h.title, text)}</span>
                <span className="font-mono text-[11px] text-muted">{h.key}</span>
              </span>
              {h.excerpt.length > 0 && (
                <span className="text-[12.5px] text-muted">
                  {h.excerpt.map((s, i) =>
                    s.hit ? (
                      <mark key={i} className="bg-sel font-semibold text-fg">
                        {s.t}
                      </mark>
                    ) : (
                      <span key={i}>{s.t}</span>
                    ),
                  )}
                </span>
              )}
            </Link>
          </li>
        ))}
      </ol>
      {more && <p className="m-0 text-[12.5px] text-muted">{t("knowledge.main.search.cut", { count: hits.length })}</p>}
    </>
  );
}

export function SpaceSettings({ spaceKey }: { spaceKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const view = useBrowse(spaceKey);
  const access = useQuery({ queryKey: ["kb", "access", spaceKey], queryFn: () => kb.access(spaceKey) });
  const templates = useQuery({ queryKey: ["kb", "templates", spaceKey], queryFn: () => kb.templates(spaceKey) });
  const members = useQuery({ queryKey: ["members"], queryFn: api.members, staleTime: 300_000 });
  const groups = useQuery({
    queryKey: ["groups"],
    queryFn: () => import("../../api/fieldsApi").then((m) => m.fieldsApi.groups()),
    staleTime: 300_000,
  });
  const sp = view.data?.space;
  const [name, setName] = useState<string | null>(null);
  const [description, setDescription] = useState<string | null>(null);
  const update = useMutation({
    mutationFn: (s: { name?: string; description?: string; access?: string; archived?: boolean }) =>
      kb.updateSpace(spaceKey, s),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["kb"] });
      qc.invalidateQueries({ queryKey: ["kb-spaces"] });
    },
  });
  const [confirmArchive, setConfirmArchive] = useState(false);
  const [who, setWho] = useState("");
  const [role, setRole] = useState("viewer");
  const grant = useMutation({
    mutationFn: () =>
      kb.grant(spaceKey, who.startsWith("g:") ? { role, group_id: who.slice(2) } : { role, member_id: who.slice(2) }),
    onSuccess: (r) => {
      qc.setQueryData(["kb", "access", spaceKey], r);
      setWho("");
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) => kb.revoke(spaceKey, id),
    onSuccess: (r) => qc.setQueryData(["kb", "access", spaceKey], r),
  });
  if (view.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={view.error} />
      </div>
    );
  if (!sp) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  return (
    <>
      <PageHeader
        path={t("knowledge.main.settings.path", { space: spaceKey })}
        title={t("knowledge.main.settings.title", { name: sp.name })}
        actions={
          <Link to="/documents/spaces/$space" params={{ space: spaceKey }} className="btn no-underline">
            {t("knowledge.main.settings.back")}
          </Link>
        }
      />
      <div className="flex max-w-[860px] flex-col gap-8 px-4 pb-10 md:px-7">
        {!sp.rights.manage && <p className="m-0 text-muted">{t("knowledge.main.settings.managerOnly")}</p>}
        <section className="flex flex-col gap-3">
          <SectionTitle>{t("knowledge.main.settings.space")}</SectionTitle>
          <form
            className="grid grid-cols-1 gap-3 md:grid-cols-2"
            onSubmit={(e) => {
              e.preventDefault();
              update.mutate({ name: name ?? undefined, description: description ?? undefined });
            }}
          >
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.newSpace.name")}</span>
              <input
                className="field"
                value={name ?? sp.name}
                onChange={(e) => setName(e.target.value)}
                disabled={!sp.rights.manage}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.newSpace.description")}</span>
              <input
                className="field"
                value={description ?? sp.description}
                onChange={(e) => setDescription(e.target.value)}
                disabled={!sp.rights.manage}
              />
            </label>
            <div className="flex flex-wrap items-center gap-3 md:col-span-2">
              <span className="label">{t("knowledge.main.newSpace.access")}</span>
              <div
                role="radiogroup"
                aria-label={t("knowledge.main.newSpace.access")}
                className="flex border border-hair text-[12.5px]"
              >
                {(["open", "restricted"] as const).map((a) => (
                  <button
                    key={a}
                    type="button"
                    role="radio"
                    aria-checked={sp.access === a}
                    disabled={!sp.rights.manage || update.isPending}
                    className={`px-3 py-1 ${sp.access === a ? "bg-fg text-bg" : "text-muted hover:text-fg"}`}
                    onClick={() => sp.access !== a && update.mutate({ access: a })}
                  >
                    {a === "open" ? t("knowledge.main.newSpace.open") : t("knowledge.main.newSpace.restricted")}
                  </button>
                ))}
              </div>
              <span className="text-[12.5px] text-muted">
                {sp.access === "open"
                  ? t("knowledge.main.settings.openHelp")
                  : t("knowledge.main.settings.restrictedHelp")}
              </span>
              {sp.rights.manage && (
                <button className="btn ml-auto" disabled={update.isPending || (name === null && description === null)}>
                  {t("knowledge.main.save")}
                </button>
              )}
            </div>
            <div className="md:col-span-2">
              <ErrorNote error={update.error} />
            </div>
          </form>
        </section>
        <section className="flex flex-col gap-2">
          <SectionTitle>{t("knowledge.main.settings.roles")}</SectionTitle>
          <ErrorNote error={access.error ?? revoke.error} />
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr>
                <th scope="col" className="label border-b-2 border-rule py-1.5 text-left">
                  {t("knowledge.main.settings.who")}
                </th>
                <th scope="col" className="label border-b-2 border-rule py-1.5 text-left">
                  {t("knowledge.main.settings.role")}
                </th>
                <th scope="col" className="label border-b-2 border-rule py-1.5 text-left">
                  {t("knowledge.main.settings.can")}
                </th>
                <th scope="col" className="border-b-2 border-rule">
                  <span className="sr-only">{t("knowledge.main.settings.actions")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {(access.data?.items ?? []).map((a) => (
                <tr key={a.id}>
                  <td className="border-b border-hair py-1.5">
                    {a.name}
                    {a.group_id && <span className="text-muted">{t("knowledge.main.settings.group")}</span>}
                  </td>
                  <td className="border-b border-hair py-1.5">{a.role_name}</td>
                  <td className="border-b border-hair py-1.5">
                    {a.level === "write"
                      ? t("knowledge.main.settings.readWrite")
                      : a.level === "read"
                        ? t("knowledge.main.settings.read")
                        : "—"}
                  </td>
                  <td className="border-b border-hair py-1.5 text-right">
                    {sp.rights.manage && (
                      <button
                        className="text-[12px] text-muted underline hover:text-danger"
                        onClick={() => revoke.mutate(a.id)}
                      >
                        {t("knowledge.main.settings.remove")}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
              {access.data && access.data.items.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-2 text-muted">
                    {t("knowledge.main.settings.noRoles")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
          {sp.rights.manage && (
            <form
              className="flex flex-wrap items-end gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                if (who) grant.mutate();
              }}
            >
              <label className="flex min-w-[220px] flex-1 flex-col gap-1">
                <span className="label">{t("knowledge.main.settings.who")}</span>
                <Select className="field" value={who} onChange={(e) => setWho(e.target.value)}>
                  <option value="">{t("knowledge.main.settings.choose")}</option>
                  <optgroup label={t("knowledge.main.settings.groups")}>
                    {(groups.data?.items ?? []).map((g) => (
                      <option key={g.id} value={`g:${g.id}`}>
                        {g.name}
                      </option>
                    ))}
                  </optgroup>
                  <optgroup label={t("knowledge.main.settings.people")}>
                    {(members.data?.items ?? [])
                      .filter((m) => m.member_type !== "requester")
                      .map((m) => (
                        <option key={m.id} value={`m:${m.id}`}>
                          {m.display_name}
                        </option>
                      ))}
                  </optgroup>
                </Select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{t("knowledge.main.settings.role")}</span>
                <Select className="field" value={role} onChange={(e) => setRole(e.target.value)}>
                  <option value="viewer">{t("knowledge.main.settings.viewer")}</option>
                  <option value="editor">{t("knowledge.main.settings.editor")}</option>
                </Select>
              </label>
              <button className="btn btn-primary" disabled={!who || grant.isPending}>
                {t("knowledge.main.settings.add")}
              </button>
              <div className="w-full">
                <ErrorNote error={grant.error} />
              </div>
            </form>
          )}
        </section>
        <TemplatesSection
          spaceKey={spaceKey}
          items={templates.data?.items ?? []}
          canCreate={sp.rights.manage}
          error={templates.error}
        />
        {/* Archiviare lo spazio: esce dall'elenco, le pagine restano. */}
        {sp.rights.manage && (
          <section
            className="flex flex-col gap-2"
            aria-label={t("knowledge.base.archiveHeading")}
            data-testid="archivia-spazio"
          >
            <SectionTitle>{t("knowledge.base.archiveHeading")}</SectionTitle>
            {sp.archived ? (
              <>
                <p className="m-0 text-[13px]">{t("knowledge.base.archiviato")}</p>
                <div>
                  <button
                    className="btn"
                    disabled={update.isPending}
                    onClick={() => update.mutate({ archived: false })}
                  >
                    {t("knowledge.base.ripristina")}
                  </button>
                </div>
              </>
            ) : (
              <>
                <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("knowledge.base.archiveHelp")}</p>
                {confirmArchive ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[13px]">{t("knowledge.base.archiveConfirm", { name: sp.name })}</span>
                    <button
                      className="btn btn-danger"
                      disabled={update.isPending}
                      onClick={() => update.mutate({ archived: true }, { onSuccess: () => setConfirmArchive(false) })}
                    >
                      {t("knowledge.base.archive")}
                    </button>
                    <button className="btn" onClick={() => setConfirmArchive(false)}>
                      {t("knowledge.main.cancel")}
                    </button>
                  </div>
                ) : (
                  <div>
                    <button className="btn" onClick={() => setConfirmArchive(true)}>
                      {t("knowledge.base.archive")}
                    </button>
                  </div>
                )}
              </>
            )}
          </section>
        )}
        <section className="flex min-w-0 flex-col gap-3" aria-label={t("whoApproves.approva.tab")}>
          <SectionTitle>{t("whoApproves.approva.tab")}</SectionTitle>
          <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("whoApproves.approva.nota.documenti")}</p>
          <WhoApproves area="kb_document" />
        </section>
      </div>
    </>
  );
}

/** Gli spazi archiviati che chi guarda amministra: si riaprono dalle impostazioni. */
function ArchivedSpaces() {
  const t = useT();
  const q = useQuery({ queryKey: ["kb", "archived-spaces"], queryFn: kb.archivedSpaces, staleTime: 60_000 });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <details className="mt-2" data-testid="spazi-archiviati">
      <summary className="cursor-pointer text-[12.5px] text-muted">
        {t("knowledge.base.archived_pl", { count: items.length })}
      </summary>
      <ul className="m-0 mt-1 flex list-none flex-col p-0">
        {items.map((s) => (
          <li key={s.id} className="flex items-baseline gap-3 border-b border-hair py-1.5 text-[13px]">
            <span className="w-14 shrink-0 font-mono text-[12.5px] text-muted">{s.key}</span>
            <span className="min-w-0 flex-1">{s.name}</span>
            <Link
              to="/documents/spaces/$space/settings"
              params={{ space: s.key }}
              className="text-[12.5px] text-accent"
            >
              {t("knowledge.base.openSettings")}
            </Link>
          </li>
        ))}
      </ul>
    </details>
  );
}

/**
 * I modelli di pagina: quelli di uno spazio (impostazioni dello spazio) o, con spaceKey null, quelli
 * comuni a tutti gli spazi (pagina «Modelli comuni dei documenti» delle impostazioni).
 */
export function TemplatesSection({
  spaceKey,
  items,
  canCreate,
  error,
}: {
  spaceKey: string | null;
  items: import("../../api/knowledgeApi").Template[];
  canCreate: boolean;
  error: unknown;
}) {
  const t = useT();
  const qc = useQueryClient();
  // Revisione periodica in mesi (0 = nessuna) e archiviazione.
  const [edit, setEdit] = useState<{
    id?: string;
    key: string;
    name: string;
    description: string;
    body: string;
    controlled: boolean;
    review: number;
    archived: boolean;
  } | null>(null);
  const save = useMutation({
    mutationFn: () =>
      edit!.id
        ? kb.updateTemplate(edit!.id, {
            name: edit!.name,
            description: edit!.description,
            body: edit!.body,
            controlled: edit!.controlled,
            review_months: edit!.review,
            archived: edit!.archived,
          })
        : spaceKey === null
          ? kb.createCommonTemplate({
              key: edit!.key,
              name: edit!.name,
              description: edit!.description,
              body: edit!.body,
              controlled: edit!.controlled,
              review_months: edit!.review || null,
            })
          : kb.createTemplate(spaceKey, {
              key: edit!.key,
              name: edit!.name,
              description: edit!.description,
              body: edit!.body,
              controlled: edit!.controlled,
              review_months: edit!.review || null,
            }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["kb", "templates"] });
      setEdit(null);
    },
  });
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={
          canCreate && (
            <button
              className="text-[12px] text-accent underline"
              onClick={() =>
                setEdit({
                  key: "",
                  name: "",
                  description: "",
                  body: t("knowledge.main.tpl.defaultBody"),
                  controlled: false,
                  review: 0,
                  archived: false,
                })
              }
            >
              {t("knowledge.main.tpl.new")}
            </button>
          )
        }
      >
        {t("knowledge.main.tpl.title")}
      </SectionTitle>
      <ErrorNote error={error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((tp) => (
          <li key={tp.id} className="flex items-start gap-3 border-b border-hair py-2">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="font-semibold">
                {tp.name}{" "}
                {tp.controlled && (
                  <span className="text-[10.5px] text-flag">{t("knowledge.main.controlledBadge")}</span>
                )}{" "}
                {tp.archived && <span className="text-[10.5px] text-muted">{t("knowledge.main.tpl.archived")}</span>}
              </span>
              <span className="text-[12.5px] text-muted">{tp.description}</span>
              <span className="text-[11.5px] text-muted">
                {tp.space_key
                  ? t("knowledge.main.tpl.onlyIn", { space: tp.space_key })
                  : t("knowledge.main.tpl.allSpaces")}
                {" · "}
                {tp.review_months
                  ? t("knowledge.templates.everyMonths", { count: tp.review_months })
                  : t("knowledge.templates.noReview")}
              </span>
            </span>
            {tp.can_edit && (
              <button
                className="text-[12px] text-muted underline hover:text-fg"
                onClick={() =>
                  setEdit({
                    id: tp.id,
                    key: tp.key,
                    name: tp.name,
                    description: tp.description,
                    body: tp.body,
                    controlled: tp.controlled,
                    review: tp.review_months ?? 0,
                    archived: tp.archived,
                  })
                }
              >
                {t("knowledge.main.tpl.edit")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {edit && (
        <Dialog
          title={edit.id ? t("knowledge.main.tpl.dialog", { name: edit.name }) : t("knowledge.main.tpl.new")}
          onClose={() => setEdit(null)}
          wide
        >
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate();
            }}
          >
            {!edit.id && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("knowledge.main.newSpace.key")}</span>
                <input
                  className="field font-mono"
                  required
                  pattern="[a-z][a-z0-9_]*"
                  value={edit.key}
                  onChange={(e) => setEdit({ ...edit, key: e.target.value.toLowerCase() })}
                />
              </label>
            )}
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.newSpace.name")}</span>
              <input
                className="field"
                required
                value={edit.name}
                onChange={(e) => setEdit({ ...edit, name: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.newSpace.description")}</span>
              <input
                className="field"
                value={edit.description}
                onChange={(e) => setEdit({ ...edit, description: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.tpl.text")}</span>
              <textarea
                className="field min-h-[220px] font-mono text-[12.5px]"
                value={edit.body}
                onChange={(e) => setEdit({ ...edit, body: e.target.value })}
              />
              <span className="text-[12px] text-muted">
                {t("knowledge.main.tpl.vars", { vars: "{{titolo}}, {{data}}, {{autore}}" })}
              </span>
            </label>
            <label className="flex items-center gap-2">
              <input
                type="checkbox"
                checked={edit.controlled}
                onChange={(e) => setEdit({ ...edit, controlled: e.target.checked })}
              />
              {t("knowledge.main.tpl.controlled")}
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.templates.revisione")}</span>
              <Select
                className="field max-w-xs"
                value={edit.review}
                onChange={(e) => setEdit({ ...edit, review: Number(e.target.value) })}
              >
                <option value={0}>{t("knowledge.templates.noReview")}</option>
                {[3, 6, 12, 24, 36].map((m) => (
                  <option key={m} value={m}>
                    {t("knowledge.templates.everyMonths", { count: m })}
                  </option>
                ))}
                {edit.review > 0 && ![3, 6, 12, 24, 36].includes(edit.review) && (
                  <option value={edit.review}>{t("knowledge.templates.everyMonths", { count: edit.review })}</option>
                )}
              </Select>
              <span className="text-[12px] text-muted">{t("knowledge.templates.reviewHelp")}</span>
            </label>
            {edit.id && (
              <label className="flex items-start gap-2">
                <input
                  type="checkbox"
                  className="mt-1"
                  checked={edit.archived}
                  onChange={(e) => setEdit({ ...edit, archived: e.target.checked })}
                />
                <span className="flex flex-col">
                  {t("knowledge.templates.archiviato")}
                  <span className="text-[12px] text-muted">{t("knowledge.templates.archivedHelp")}</span>
                </span>
              </label>
            )}
            <ErrorNote error={save.error} />
            <div className="flex justify-end gap-2">
              <button type="button" className="btn" onClick={() => setEdit(null)}>
                {t("knowledge.main.cancel")}
              </button>
              <button className="btn btn-primary" disabled={save.isPending}>
                {t("knowledge.main.save")}
              </button>
            </div>
          </form>
        </Dialog>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Pagina

export function KnowledgePage({
  pageKey,
  search,
  onSearch,
}: {
  pageKey: string;
  search: PageSearch;
  onSearch: (s: PageSearch) => void;
}) {
  const t = useT();
  const detail = useQuery({
    queryKey: ["kb", "page", pageKey],
    queryFn: () => kb.page(pageKey),
    refetchInterval: 60_000,
  });
  const d = detail.data;
  useEffect(() => {
    if (d) document.title = `${d.page.title} · ${d.page.space_name} · Regia`;
    return () => {
      document.title = "Regia";
    };
  }, [d]);
  if (detail.isPending) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  if (!d) return <PageNotReadable pageKey={pageKey} error={detail.error} />;
  if (search.view === "edit" && d.rights.write) {
    return (
      <Suspense fallback={<p className="px-4 py-6 text-muted md:px-7">{t("knowledge.main.page.loadingEditor")}</p>}>
        <PageEditor key={d.page.id} detail={d} onDone={() => onSearch({})} />
      </Suspense>
    );
  }
  return <PageReader d={d} search={search} onSearch={onSearch} />;
}

/** La pagina non si legge dalla Knowledge: se la persona ne è autrice per il piano documentale, la scrive dal portale. */
function PageNotReadable({ pageKey, error }: { pageKey: string; error: unknown }) {
  const author = useQuery({
    queryKey: ["portale", "documento", pageKey],
    queryFn: () => portalDocumentsApi.get(pageKey),
    retry: false,
  });
  if (author.isPending) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  if (author.data) return <Navigate to="/portal/documents/$key" params={{ key: author.data.doc.key }} replace />;
  return (
    <div className="px-4 py-6 md:px-7">
      <ErrorNote error={error} />
    </div>
  );
}

function ProjectSources({ project }: { project: string }) {
  const t = useT();
  const me = useMe().data;
  const [open, setOpen] = useState(false);
  const tests =
    pathVisible(me, "/test/cycles") && !!me?.active_tenant?.permissions.some((p) => p === "*" || p === "element.read");
  const sources = useQuery({
    queryKey: ["testing", "sources", project],
    queryFn: () => testingApi.cycles({ project }),
    enabled: tests,
    staleTime: 15_000,
  });
  return (
    <section className="rounded border border-hair px-3 py-2 text-sm">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <Link to="/e/$key" params={{ key: project }} search={{ tab: "documents" }}>
          {t("knowledge.source.project", { key: project })}
        </Link>
        <Link to="/projects/$key/dossier" params={{ key: project }}>
          {t("docplan.dossier.title")}
        </Link>
        {!!sources.data?.items.length && (
          <button className="font-semibold text-accent" aria-expanded={open} onClick={() => setOpen(!open)}>
            {t("knowledge.source.tests")} {open ? "−" : "+"}
          </button>
        )}
      </div>
      {open && tests && (
        <>
          <p className="text-xs text-muted">{t("knowledge.source.live")}</p>
          <ErrorNote error={sources.error} />
          {sources.isPending && <Loading />}
          {sources.data?.items.map((c) => (
            <div key={c.id} className="flex flex-wrap gap-2 border-t border-hair py-2">
              <Link to="/test/cycles/$id" params={{ id: c.id }}>
                {c.name}
              </Link>
              <span>{[c.version, c.environment].filter(Boolean).join(" · ")}</span>
              <span>{t("knowledge.source.passed", { n: c.counts.passed, total: c.counts.planned })}</span>
              {c.acceptance_status && c.acceptance_status !== "none" && (
                <strong>{t(`test.acc.status.${c.acceptance_status}`)}</strong>
              )}
              {c.change_number && pathVisible(me, "/releases") && (
                <Link to="/change/$number/certification" params={{ number: c.change_number }}>
                  {t("palette.cert")} · {c.change_number}
                </Link>
              )}
            </div>
          ))}
          <Link to="/test/cycles" search={{ progetto: project, status: "all" }}>
            {t("knowledge.source.all")}
          </Link>
        </>
      )}
    </section>
  );
}

function PageReader({ d, search, onSearch }: { d: PageDetail; search: PageSearch; onSearch: (s: PageSearch) => void }) {
  const t = useT();
  const p = d.page;
  const archVisible = pathVisible(useMe().data, "/architecture");
  const personal = usePersonalPages();
  useEffect(() => {
    personal.update(p.key, false);
  }, [p.key]);
  const favorite = personal.favorites.includes(p.key);
  // Chi legge soltanto vede la versione approvata in vigore; chi scrive la versione di lavoro.
  // Revisori e approvatori di turno leggono la versione in revisione.
  const decider = d.approvals.some((a) => a.status === "pending" && a.steps.some((s) => s.can_decide));
  const discussions = useQuery({
    queryKey: ["kb", "threads", p.key],
    queryFn: () => kb.threads(p.key),
    enabled: decider,
  });
  const openThreads = discussions.data?.items.filter((a) => a.status === "open") ?? [];
  const showApproved = !!d.approved && (search.approved ?? (!d.rights.write && !decider));
  const body = showApproved ? d.approved!.body : p.body;
  const title = showApproved ? d.approved!.title : p.title;
  const history = search.view === "history";
  const toc = useMemo(() => headingsOf(body).filter((h) => h.level <= 3), [body]);
  const keys = useMemo(() => citedKeys(body), [body]);
  const refs = useQuery({
    queryKey: ["kb", "refs", keys.join(",")],
    queryFn: () => kb.refs(keys),
    enabled: keys.length > 0,
    staleTime: 60_000,
  });
  const [dialog, setDialog] = useState<
    "move" | "control" | "delete" | "link" | "export" | "import" | "pdf" | "docx" | null
  >(null);
  const [printing, setPrinting] = useState(false);
  const wide = !useNarrow();
  // un documento del piano documentale di un progetto parte dalle briciole del progetto, da cui si torna all'elenco.
  const owner = useQuery({
    queryKey: ["docplan", "page", p.key],
    enabled: moduleOn(useMe().data, "projects"),
    queryFn: () => plandocApi.print(p.key),
    retry: false,
    staleTime: 60_000,
  });
  const project = owner.data?.project;
  const showingVersion = showApproved ? d.approved!.version : p.version;
  const showVersion = (v: number) => {
    if (v === d.approved?.version) onSearch({ approved: true });
    else if (v === p.version) onSearch({ approved: false });
    else onSearch({ view: "history", v });
  };
  return (
    <SpaceShell
      spaceKey={p.space_key}
      current={p.key}
      aside={
        !history && toc.length > 1 && wide ? (
          <nav
            aria-label={t("knowledge.main.page.onThisPage")}
            className="hidden w-[220px] shrink-0 py-6 pr-4 xl:block"
          >
            <div className="sticky top-6 flex flex-col gap-1">
              <span className="label text-muted">{t("knowledge.main.page.onThisPage")}</span>
              <Toc items={toc} />
            </div>
          </nav>
        ) : undefined
      }
    >
      <article
        className="flex max-w-[880px] min-w-0 flex-col gap-3 px-4 py-4 md:px-5 xl:max-w-[1240px] xl:gap-5 xl:px-8 xl:py-6"
        aria-label={title}
      >
        <header className="flex flex-col gap-2">
          <nav
            aria-label={t("knowledge.main.page.path")}
            className="flex flex-wrap items-center gap-x-1 font-mono text-[11.5px] text-muted"
          >
            {project && (
              <>
                <Link
                  to="/e/$key"
                  params={{ key: project.key }}
                  search={{ tab: "documents" }}
                  className="text-muted no-underline hover:text-accent"
                  title={project.title}
                  data-testid="briciola-progetto"
                >
                  {project.key}
                </Link>
                <span aria-hidden="true">/</span>
                <Link
                  to="/e/$key"
                  params={{ key: project.key }}
                  search={{ tab: "documents" }}
                  className="text-muted no-underline hover:text-accent"
                >
                  {t("knowledge.main.page.projectDocs")}
                </Link>
                <span aria-hidden="true">/</span>
              </>
            )}
            <Link
              to="/documents/spaces/$space"
              params={{ space: p.space_key }}
              className="text-muted no-underline hover:text-accent"
            >
              {p.space_key}
            </Link>
            {d.path.map((c) => (
              <span key={c.key} className="flex items-center gap-1">
                <span aria-hidden="true">/</span>
                <Link
                  to="/documents/$key"
                  params={{ key: c.key }}
                  className="min-w-0 break-words text-muted no-underline hover:text-accent"
                >
                  {c.title}
                </Link>
              </span>
            ))}
            <span aria-hidden="true">/</span>
            <span>{p.key}</span>
            <button
              type="button"
              className="ml-auto text-sm font-semibold text-accent"
              aria-pressed={favorite}
              onClick={() => personal.update(p.key, true)}
            >
              {favorite ? t("knowledge.desk.starred") : t("knowledge.desk.star")}
            </button>
          </nav>
          <div className="flex flex-col gap-2 xl:gap-3">
            {/* Il titolo ha tutta la riga (a capo solo tra le parole, righe bilanciate); i pulsanti stanno sotto. */}
            <h1 className="m-0 w-full min-w-0 text-[25px] md:text-[26px] xl:text-[30px] leading-[1.12] font-bold tracking-[-0.025em] [text-wrap:balance] [overflow-wrap:anywhere] [hyphens:manual]">
              {title}
            </h1>
            <PageActions
              d={d}
              history={history}
              onSearch={onSearch}
              onDialog={setDialog}
              onPrint={() => setPrinting(true)}
            />
          </div>
          <div className="flex flex-wrap items-center gap-2 text-[12.5px] text-muted">
            <strong className={p.controlled && showingVersion !== p.approved_version ? "text-flag" : "text-accent"}>
              {t(
                showingVersion === p.approved_version
                  ? "palette.approved"
                  : p.controlled
                    ? "palette.working"
                    : "palette.shared",
                { n: showingVersion },
              )}
            </strong>
            {showApproved ? (
              <>
                {d.approved!.approved_at && date(d.approved!.approved_at)} {d.approved!.approved_by}
              </>
            ) : (
              <>
                {ago(p.updated_at)}
                {p.updated_by ? t("knowledge.main.page.updatedBy", { name: p.updated_by }) : ""}
                {t("knowledge.main.page.createdBy", { name: p.created_by || "—" })}
              </>
            )}
          </div>
        </header>
        {decider && !history && (
          <section className="flex flex-wrap items-center gap-2 rounded border border-hair bg-sel/30 p-3 text-sm">
            <strong>{t("knowledge.source.review")}</strong>
            {d.approved && (
              <button
                className="btn"
                onClick={() => onSearch({ view: "history", from: d.approved!.version, to: p.version })}
              >
                {t("knowledge.source.compare", { a: d.approved.version, b: p.version })}
              </button>
            )}
            {openThreads.length > 0 && (
              <a href={"#thread-" + openThreads[0].id}>{t("knowledge.source.pending", { n: openThreads.length })}</a>
            )}
          </section>
        )}
        {archVisible && !history && <RelatedDiagrams refKey={p.key} />}
        {project && !history && <ProjectSources project={project.key} />}
        {d.lock && !d.lock.mine && (
          <p role="status" className="m-0 border-l-2 border-flag pl-3 text-[13px]">
            <Trans
              k="knowledge.main.page.lock"
              params={{ from: fmtTime(d.lock.acquired_at), to: fmtTime(d.lock.expires_at) }}
              slots={{
                editing: (
                  <span className="font-semibold">{t("knowledge.main.page.lockEditing", { name: d.lock.name })}</span>
                ),
              }}
            />
          </p>
        )}
        {p.controlled && (
          <ControlledPanel
            d={d}
            showApproved={showApproved}
            onToggle={() => onSearch({ ...search, approved: !showApproved })}
            onControl={() => setDialog("control")}
          />
        )}
        {/* Il documento controllato si sceglie da qui, non solo dal menu «Altro». */}
        {!p.controlled && d.rights.write && !history && (
          <Unchecked pageKey={p.key} onControl={() => setDialog("control")} />
        )}
        {p.controlled && !history && <ReadingsNotice pageKey={p.key} />}
        {history ? (
          <History d={d} search={search} onSearch={onSearch} />
        ) : (
          <>
            {toc.length > 1 && (
              <details className="border-y border-hair py-2 xl:hidden">
                <summary className="label cursor-pointer text-muted">
                  {t("knowledge.main.page.onThisPageCount", { count: toc.length })}
                </summary>
                <div className="pt-2">
                  <Toc items={toc} />
                </div>
              </details>
            )}
            {body.trim() ? (
              <div>
                <InlineLayer pageKey={p.key} body={body}>
                  <PageMarkdown
                    diagramMode={archVisible ? (p.controlled || history || showApproved ? "fixed" : "live") : undefined}
                    text={body}
                    mentions={p.mentions}
                    refs={refs.data?.items}
                  />
                </InlineLayer>
              </div>
            ) : (
              <p className="m-0 text-muted">
                {t("knowledge.main.page.empty")}
                {d.rights.write ? t("knowledge.main.page.emptyHint") : ""}
              </p>
            )}
            {p.controlled && <ReadingsSection d={d} showingVersion={showingVersion} onShowVersion={showVersion} />}
            {d.children.length > 0 && (
              <section className="flex flex-col gap-1" aria-label={t("knowledge.main.page.children")}>
                <SectionTitle
                  aside={<span className="font-mono text-[11.5px] text-muted tabular">{d.children.length}</span>}
                >
                  {t("knowledge.main.page.children")}
                </SectionTitle>
                <ul className="m-0 flex list-none flex-col p-0">
                  {d.children.map((c) => (
                    <li key={c.key}>
                      <Link
                        to="/documents/$key"
                        params={{ key: c.key }}
                        className="block py-1 text-fg no-underline hover:text-accent"
                      >
                        {c.title}
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            )}
            <EvidencePanel d={d} />
            <Attachments refKey={p.key} />
            <Comments refKey={p.key} />
          </>
        )}
      </article>
      {dialog === "move" && <MoveDialog d={d} onClose={() => setDialog(null)} />}
      {dialog === "control" && <ControlDialog d={d} onClose={() => setDialog(null)} />}
      {dialog === "delete" && <DeleteDialog d={d} onClose={() => setDialog(null)} />}
      {dialog === "link" && <LinkDialog d={d} onClose={() => setDialog(null)} />}
      {dialog === "export" && (
        <ExportDialog space={p.space_key} page={{ key: p.key, title: p.title }} onClose={() => setDialog(null)} />
      )}
      {dialog === "import" && (
        <ImportDialog space={p.space_key} parent={{ key: p.key, title: p.title }} onClose={() => setDialog(null)} />
      )}
      {(dialog === "pdf" || dialog === "docx") && <PageDownload d={d} kind={dialog} onClose={() => setDialog(null)} />}
      {printing && (
        <PagePrint
          d={d}
          title={title}
          body={body}
          showApproved={showApproved}
          refs={refs.data?.items}
          onDone={() => setPrinting(false)}
        />
      )}
    </SpaceShell>
  );
}

function Toc({ items }: { items: { level: number; text: string; id: string }[] }) {
  const min = Math.min(...items.map((h) => h.level));
  return (
    <ol className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12.5px]">
      {items.map((h) => (
        <li key={h.id} style={{ paddingLeft: (h.level - min) * 12 }}>
          <a href={`#${h.id}`} className="block break-words py-0.5 text-muted no-underline hover:text-accent">
            {h.text}
          </a>
        </li>
      ))}
    </ol>
  );
}

function PageActions({
  d,
  history,
  onSearch,
  onDialog,
  onPrint,
}: {
  d: PageDetail;
  history: boolean;
  onSearch: (s: PageSearch) => void;
  onDialog: (x: "move" | "control" | "delete" | "link" | "export" | "import" | "pdf" | "docx") => void;
  onPrint: () => void;
}) {
  const t = useT();
  const [menu, setMenu] = useState<"altro" | "esporta" | null>(null);
  const editable =
    d.rights.write &&
    !(d.page.controlled && (d.page.state_category === "in_progress" || d.page.state_category === "cancelled"));
  const items = (list: ReadonlyArray<readonly [string, string]>, run: (k: string) => void) => (
    <div
      role="menu"
      className="absolute top-full right-0 z-30 mt-1 flex w-60 flex-col border border-rule bg-bg py-1 text-[13px]"
      onMouseLeave={() => setMenu(null)}
    >
      {list.map(([k, label]) => (
        <button
          key={k}
          role="menuitem"
          className={`px-3 py-1.5 text-left hover:bg-sel ${k === "delete" ? "text-danger" : ""}`}
          onClick={() => {
            setMenu(null);
            run(k);
          }}
        >
          {label}
        </button>
      ))}
    </div>
  );
  return (
    <div className="relative flex shrink-0 flex-wrap gap-2">
      {editable && !history && (
        <button className="btn btn-primary" onClick={() => onSearch({ view: "edit" })}>
          {t("knowledge.main.actions.edit")}
        </button>
      )}
      <button className="btn" onClick={() => onSearch(history ? {} : { view: "history" })} aria-pressed={history}>
        {history ? t("knowledge.main.actions.backToPage") : t("knowledge.main.actions.history")}
      </button>
      <button
        className="btn"
        aria-haspopup="menu"
        aria-expanded={menu === "esporta"}
        onClick={() => setMenu((m) => (m === "esporta" ? null : "esporta"))}
      >
        {t("knowledge.main.actions.export")}
      </button>
      {d.rights.write && (
        <button
          className="btn"
          aria-haspopup="menu"
          aria-expanded={menu === "altro"}
          onClick={() => setMenu((m) => (m === "altro" ? null : "altro"))}
        >
          {t("knowledge.main.actions.more")}
        </button>
      )}
      {menu === "esporta" &&
        items(
          [
            ["pdf", t("knowledge.file.pdf")],
            ["docx", t("knowledge.file.docx")],
            ["print", t("knowledge.main.actions.print")],
            ["export", t("knowledge.main.actions.markdownZip")],
          ],
          (k) => (k === "print" ? onPrint() : onDialog(k === "pdf" || k === "docx" ? k : "export")),
        )}
      {menu === "altro" &&
        items(
          [
            ["move", t("knowledge.main.actions.move")],
            ["link", t("knowledge.main.actions.link")],
            ["import", t("knowledge.main.actions.importUnder")],
            [
              "control",
              d.page.controlled ? t("knowledge.main.actions.controlled") : t("knowledge.main.actions.makeControlled"),
            ],
            ["delete", t("knowledge.main.actions.delete")],
          ],
          (k) => onDialog(k as "move" | "link" | "import" | "control" | "delete"),
        )}
    </div>
  );
}

function ControlledPanel({
  d,
  showApproved,
  onToggle,
  onControl,
}: {
  d: PageDetail;
  showApproved: boolean;
  onToggle: () => void;
  onControl: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const p = d.page;
  const [pending, setPending] = useState<{ to: string; label: string } | null>(null);
  const [comment, setComment] = useState("");
  // «Invia in revisione» chiede conferma con chi lo riceve (e avvisa se il documento è vuoto); dopo, resta scritto
  // a chi è andato, in vista.
  const [askSend, setAskSend] = useState<{ to: string; label: string } | null>(null);
  const [sentTo, setSentTo] = useState<string | null>(null);
  const panel = useRef<HTMLElement>(null);
  const receivers = [...d.reviewers, ...d.approvers]
    .map((r) => r.name)
    .filter((n, i, a) => a.indexOf(n) === i)
    .join(", ");
  // I soli titoli contano come vuoto. Un documento del piano nasce con la traccia del modello: finché nessuno lo salva
  // (versione 1) non c'è niente di scritto, anche se la pagina non è bianca.
  const empty = !p.body
    .replace(/^#.*$/gm, "")
    .replace(/[#>*_`\-\s|]/g, "")
    .trim();
  const plan = useQuery({
    queryKey: ["docplan", "page", p.key],
    enabled: moduleOn(useMe().data, "projects"),
    queryFn: () => plandocApi.print(p.key),
    retry: false,
    staleTime: 60_000,
  });
  const untouched = !empty && p.version === 1 && !!plan.data?.project;
  const refresh = () => qc.invalidateQueries({ queryKey: ["kb"] });
  const move = useMutation({
    mutationFn: (x: { to: string; comment?: string }) => api.transition(p.id, x.to, x.comment),
    onSuccess: (_r, x) => {
      if (x.to === "In revisione") {
        setSentTo(receivers || t("knowledge.send.chiApprova"));
        panel.current?.scrollIntoView({ block: "start", behavior: "smooth" });
      } else setSentTo(null);
      setAskSend(null);
      setPending(null);
      setComment("");
      refresh();
      qc.invalidateQueries({ queryKey: ["inbox"] });
    },
  });
  const reviewed = useMutation({ mutationFn: () => kb.reviewed(p.key), onSuccess: refresh });
  const due = p.next_review ? new Date(p.next_review + "T00:00:00") : null;
  const late = due && due.getTime() < Date.now();
  const soon = due && !late && due.getTime() - Date.now() < 30 * 86_400_000;
  const active = d.approvals.find((a) => a.status === "pending");
  return (
    <section
      ref={panel}
      aria-label={t("knowledge.main.panel.label")}
      className="flex flex-col gap-2 border-y border-hair py-2.5"
    >
      {sentTo && (
        <p role="status" className="m-0 border-l-[3px] border-ok pl-3 text-[14px]" data-testid="documento-inviato">
          {t("knowledge.send.done", { who: sentTo })}
        </p>
      )}
      {/* Striscia compatta: stato, versione in vigore, revisione e quale versione si sta leggendo. */}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-[12.5px]">
        <span className="label text-flag">{t("knowledge.main.panel.controlled")}</span>
        {(d.phases ?? []).length > 0 && (
          <span className="flex flex-wrap items-center gap-x-1.5">
            <span className="text-muted">{t("knowledge.documentsEmpty.workingVersion", { version: p.version })}</span>
            <StageGate states={d.phases} current={p.state} />
          </span>
        )}
        <span>
          <span className="text-muted">{t("knowledge.main.panel.inForce")}</span>
          {p.approved_version ? (
            <span className="font-semibold">v{p.approved_version}</span>
          ) : (
            <span className="text-muted">{t("knowledge.main.panel.noApproved")}</span>
          )}
        </span>
        <span>
          <span className="text-muted">{t("knowledge.main.panel.nextReview")}</span>
          {due ? (
            <span className={late ? "font-semibold text-danger" : soon ? "font-semibold text-flag" : ""}>
              {fmtDate(due)}
            </span>
          ) : (
            <span className="text-muted">—</span>
          )}
          {p.review_months && (
            <span className="text-muted">{t("knowledge.main.panel.every", { count: p.review_months })}</span>
          )}
        </span>
        {d.approved && (
          <span>
            <span className="text-muted">
              {showApproved
                ? t("knowledge.main.panel.readApproved", { version: d.approved.version })
                : t("knowledge.main.panel.readWorking", { version: p.version })}{" "}
              ·{" "}
            </span>
            <button className="touch-44 text-accent underline" onClick={onToggle}>
              {showApproved
                ? t("knowledge.main.panel.toWorking", { version: p.version })
                : t("knowledge.main.panel.toApproved", { version: d.approved.version })}
            </button>
          </span>
        )}
      </div>
      {/* chi firma e perché, sempre in vista: i nomi, la regola che li decide e (a chi può) il collegamento. */}
      <div className="flex flex-col gap-1 text-[13px]" data-testid="chi-firma-e-perche">
        {d.reviewers.some((r) => d.approvers.some((s) => s.id === r.id)) && (
          <p className="m-0 text-flag">{t("projects.governance.docs")}</p>
        )}
        <dl className="m-0 flex flex-wrap gap-x-5 gap-y-1">
          <div className="flex min-w-0 gap-2">
            <dt className="text-muted">{t("knowledge.main.panel.reviewers")}</dt>
            <dd className="m-0 min-w-0 [overflow-wrap:anywhere]">
              {d.reviewers.map((r) => r.name).join(", ") || (
                <span className="text-muted">{t("knowledge.main.panel.tbd")}</span>
              )}
            </dd>
          </div>
          <div className="flex min-w-0 gap-2">
            <dt className="text-muted">{t("knowledge.main.panel.sign")}</dt>
            <dd className="m-0 min-w-0 font-semibold [overflow-wrap:anywhere]">
              {d.approvers.map((r) => r.name).join(", ") || (
                <span className="font-normal text-muted">{t("knowledge.main.panel.tbd")}</span>
              )}
            </dd>
          </div>
        </dl>
        <ChiFirmaDaDove pageKey={p.key} />
        <ComeSiFirma />
      </div>
      {active && <ApprovalSteps steps={active.steps} onDone={refresh} />}
      {/* Chi aspetta le firme: da quando, entro quando, sollecito, scala e ritira. */}
      {active && <WaitingSignature request={active as ApprovalRequestMore} onDone={refresh} />}
      {!active &&
        p.state_category === "todo" &&
        d.approvals[0] &&
        (d.approvals[0].status === "rejected" || d.approvals[0].status === "deferred") && (
          <p className="m-0 border-l-2 border-flag pl-3 text-[13px]">
            <span className="font-semibold">{t("knowledge.main.panel.sentBack")}</span>
            {d.approvals[0].steps
              .filter((s) => s.decision === "rejected" || s.decision === "deferred")
              .map((s) => (
                <span key={s.id}>
                  {t("knowledge.main.panel.sentBackBy", { name: s.decided_by ?? s.approver })}
                  {s.comment ? t("knowledge.main.panel.quote", { comment: s.comment }) : ""}
                </span>
              ))}
          </p>
        )}
      <div className="flex flex-wrap gap-2">
        {d.transitions.map((tx) => (
          <button
            key={tx.to}
            className={`btn ${tx.to === "In revisione" ? "btn-primary" : ""}`}
            disabled={tx.blocked.length > 0 || move.isPending}
            title={tx.blocked.join("; ") || undefined}
            onClick={() =>
              tx.comment_required
                ? setPending({ to: tx.to, label: tx.label })
                : tx.to === "In revisione"
                  ? setAskSend({ to: tx.to, label: tx.label })
                  : move.mutate({ to: tx.to })
            }
          >
            {tx.label}
          </button>
        ))}
        {p.state_category === "done" && p.review_months && (
          <button
            className="btn"
            onClick={() => reviewed.mutate()}
            disabled={reviewed.isPending}
            title={t("knowledge.main.panel.reviewedTitle")}
          >
            {t("knowledge.main.panel.reviewed")}
          </button>
        )}
      </div>
      {d.transitions.some((tx) => tx.blocked.length) && (
        <ul className="m-0 pl-5 text-[12.5px] text-muted">
          {d.transitions.flatMap((tx) =>
            tx.blocked.map((b) => (
              <li key={tx.to + b}>
                {tx.label}: {b}
              </li>
            )),
          )}
        </ul>
      )}
      {askSend && (
        <div
          role="alertdialog"
          aria-labelledby="invia-revisione"
          className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="conferma-invio-revisione"
        >
          <p id="invia-revisione" className="m-0 font-semibold">
            {t("knowledge.send.title", { label: askSend.label })}
          </p>
          {(empty || untouched) && (
            <p className="m-0 text-[13px] font-semibold text-danger" data-testid="invio-vuoto">
              {t(empty ? "knowledge.send.empty" : "knowledge.send.untouched")}
            </p>
          )}
          <p className="m-0 text-[13px]">
            {receivers ? t("knowledge.send.who", { who: receivers }) : t("knowledge.send.whoRule")}
          </p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary"
              disabled={move.isPending}
              onClick={() => move.mutate({ to: askSend.to })}
            >
              {t("knowledge.send.go")}
            </button>
            <button type="button" className="btn" onClick={() => setAskSend(null)}>
              {t("knowledge.main.cancel")}
            </button>
          </div>
        </div>
      )}
      {pending && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            move.mutate({ to: pending.to, comment });
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("knowledge.main.panel.reason", { label: pending.label })}</span>
            <textarea
              className="field min-h-[64px]"
              required
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={move.isPending}>
              {t("knowledge.main.panel.confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setPending(null)}>
              {t("knowledge.main.cancel")}
            </button>
          </div>
        </form>
      )}
      {p.state && <ProcessProposals refKey={p.key} phase={p.state} />}
      <ErrorNote error={move.error ?? reviewed.error} />
      {/* l'errore dice cosa manca; qui c'è il punto dove si rimedia davvero per un documento. */}
      {move.error instanceof ApiError && move.error.code === "validation.approval.role_missing_control" && (
        <button type="button" className="touch-44 self-start text-[13px] text-accent underline" onClick={onControl}>
          {t("knowledge.main.panel.label")}
        </button>
      )}
      {move.error instanceof ApiError && move.error.code === "validation.approval.role_unassignable" && (
        <Link
          to="/settings/who-approves"
          className="touch-44 inline-flex items-center self-start text-[13px] text-accent underline"
        >
          {t("knowledge.passo.goToWhoApproves")}
        </Link>
      )}
    </section>
  );
}

/** Da dove vengono revisori e approvatori: la riga del piano documentale del progetto, con il collegamento
 * alla regola; altrimenti la scelta fatta in «Documento controllato». */
function ChiFirmaDaDove({ pageKey }: { pageKey: string }) {
  const t = useT();
  const doc = useQuery({
    queryKey: ["docplan", "page", pageKey],
    enabled: moduleOn(useMe().data, "projects"),
    queryFn: () => plandocApi.print(pageKey),
    retry: false,
    staleTime: 60_000,
  });
  if (doc.isLoading) return null;
  // Senza permesso di leggere il piano non si sa da dove vengono: meglio non dire niente che dire il falso.
  if (doc.error && !(doc.error instanceof ApiError && doc.error.status === 404)) return null;
  if (!doc.data?.project) return <p className="m-0 pt-1 text-[12.5px] text-muted">{t("knowledge.whoSigns.manual")}</p>;
  return (
    <p className="m-0 pt-1 text-[12.5px] text-muted" data-testid="chi-firma-da-dove">
      {t("knowledge.whoSigns.fromPlan", { project: doc.data.project.key, row: doc.data.name })}{" "}
      <Link to="/settings/document-plan" className="text-accent underline">
        {t("knowledge.whoSigns.rule")}
      </Link>
    </p>
  );
}

function ApprovalSteps({ steps, onDone }: { steps: Step[]; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [reject, setReject] = useState<string | null>(null);
  // Decisione d'ufficio dell'amministratore (engine/approval/by_admin.go): anche per approvare serve la motivazione.
  const [office, setOffice] = useState<string | null>(null);
  const [comment, setComment] = useState("");
  const decide = useMutation({
    mutationFn: (x: { id: string; decision: string; comment?: string }) => api.decide(x.id, x.decision, x.comment),
    onSuccess: () => {
      setReject(null);
      setOffice(null);
      setComment("");
      qc.invalidateQueries({ queryKey: ["inbox"] });
      onDone();
    },
  });
  return (
    <div className="flex flex-col gap-1.5">
      <span className="label text-muted">{t("knowledge.main.steps.title")}</span>
      <ol className="m-0 flex list-none flex-col p-0 text-[13px]">
        {steps.map((s, i) => (
          <li key={s.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-1.5">
            <span className="font-mono text-[11.5px] text-muted tabular">{String(i + 1).padStart(2, "0")}</span>
            <span className="min-w-0 flex-1">
              {s.ordinal === 1 ? t("knowledge.main.steps.review") : t("knowledge.main.steps.approval")}: {s.approver}
            </span>
            <span
              className={
                s.decision === "pending" ? "text-muted" : s.decision === "rejected" ? "text-danger" : "text-ok"
              }
            >
              {DECISIONS[s.decision] ?? s.decision}
              {s.decided_by ? ` · ${s.decided_by}` : ""}
            </span>
            {/* un passo «devono firmare tutti» dice chi ha già firmato e quante firme mancano. */}
            {s.everyone && s.decision === "pending" && (
              <span className="basis-full pl-8 text-[12.5px] text-muted" data-testid="passo-firme">
                {(s.signed ?? []).length > 0
                  ? t("knowledge.passo.firmato", {
                      names: (s.signed ?? []).join(", "),
                      missing: s.missing ?? 0,
                      count: s.missing ?? 0,
                    })
                  : t("knowledge.passo.noSignature", { missing: s.missing ?? 0, count: s.missing ?? 0 })}
                {s.you_signed ? ` ${t("knowledge.passo.youSigned")}` : ""}
              </span>
            )}
            {s.can_decide && s.decision === "pending" && (
              <span className="flex gap-2">
                <button
                  className="btn btn-primary py-1"
                  disabled={decide.isPending}
                  onClick={() =>
                    s.by_admin ? (setReject(null), setOffice(s.id)) : decide.mutate({ id: s.id, decision: "approved" })
                  }
                >
                  {t("knowledge.main.steps.approve")}
                </button>
                <button
                  className="btn py-1"
                  onClick={() => {
                    setOffice(null);
                    setReject(s.id);
                  }}
                >
                  {t("knowledge.main.steps.sendBack")}
                </button>
              </span>
            )}
          </li>
        ))}
      </ol>
      {office && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            decide.mutate({ id: office, decision: "approved", comment });
          }}
        >
          <p className="m-0 max-w-2xl text-[12.5px] font-semibold text-flag">{t("separation.byAdmin")}</p>
          <label className="flex flex-col gap-1">
            <span className="label">{t("separation.byAdmin.reason")}</span>
            <textarea
              className="field min-h-[64px]"
              required
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={decide.isPending}>
              {t("knowledge.main.steps.approve")}
            </button>
            <button type="button" className="btn" onClick={() => setOffice(null)}>
              {t("knowledge.main.cancel")}
            </button>
          </div>
        </form>
      )}
      {reject && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            decide.mutate({ id: reject, decision: "rejected", comment });
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("knowledge.main.steps.whatToChange")}</span>
            <textarea
              className="field min-h-[64px]"
              required
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-danger" disabled={decide.isPending}>
              {t("knowledge.main.steps.sendBack")}
            </button>
            <button type="button" className="btn" onClick={() => setReject(null)}>
              {t("knowledge.main.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={decide.error} />
    </div>
  );
}

function LinkDialog({ d, onClose }: { d: PageDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const debounced = useDebounced(text.trim(), 250);
  const found = useQuery({
    queryKey: ["kb", "link-search", debounced],
    queryFn: () => api.search(debounced, undefined, 10),
    enabled: debounced.length >= 2,
  });
  const link = useMutation({
    mutationFn: (key: string) => kb.link(d.page.key, key),
    onSuccess: (r) => {
      qc.setQueryData(["kb", "page", d.page.key], r);
      onClose();
    },
  });
  return (
    <Dialog title={t("knowledge.main.link.title")} onClose={onClose}>
      <label className="flex flex-col gap-1">
        <span className="label">{t("knowledge.main.link.field")}</span>
        <input
          className="field"
          autoFocus
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder={t("knowledge.main.link.placeholder")}
        />
      </label>
      <ErrorNote error={found.error ?? link.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {(found.data?.items ?? [])
          .filter((e) => e.id !== d.page.id)
          .map((e) => (
            <li key={e.id}>
              <button
                className="flex w-full min-w-0 items-baseline gap-2 py-1.5 text-left hover:text-accent"
                onClick={() => link.mutate(e.key)}
              >
                <span className="shrink-0 font-mono text-[12px] text-accent">{e.key}</span>
                <span className="min-w-0 flex-1 break-words">{e.title}</span>
                <span className="shrink-0 text-[11.5px] text-muted">{e.type_name}</span>
              </button>
            </li>
          ))}
      </ul>
    </Dialog>
  );
}

function MoveDialog({ d, onClose }: { d: PageDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  // Lo spazio di destinazione: di partenza quello della pagina; si scelgono solo gli spazi in cui si può scrivere.
  const [dest, setDest] = useState(d.page.space_key);
  const cross = dest !== d.page.space_key;
  const spaces = useQuery({ queryKey: ["kb-spaces"], queryFn: kb.spaces });
  const writable = (spaces.data?.items ?? []).filter((x) => x.rights.write && !x.archived);
  const here = useQuery({ queryKey: ["kb", "tree", d.page.space_key], queryFn: () => kb.tree(d.page.space_key) });
  const view = useQuery({ queryKey: ["kb", "tree", dest], queryFn: () => kb.tree(dest) });
  const idx = useMemo(() => indexTree(view.data?.pages ?? []), [view.data]);
  const idxHere = useMemo(() => indexTree(here.data?.pages ?? []), [here.data]);
  const self = idxHere.byKey.get(d.page.key);
  const blocked = self ? descendants(idxHere, self.id) : new Set<string>();
  const moving = Math.max(1, blocked.size);
  const [parent, setParent] = useState(() => (d.page.parent_id ? (idxHere.byId.get(d.page.parent_id)?.key ?? "") : ""));
  const [position, setPosition] = useState("");
  const [ask, setAsk] = useState(false);
  useEffect(() => {
    if (!cross && d.page.parent_id) setParent(idxHere.byId.get(d.page.parent_id)?.key ?? "");
  }, [idxHere, d.page.parent_id, cross]);
  const options: { key: string; title: string; depth: number }[] = [];
  const walk = (pid: string, depth: number) => {
    for (const p of idx.byParent.get(pid) ?? []) {
      if (!cross && blocked.has(p.id)) continue;
      options.push({ key: p.key, title: p.title, depth });
      walk(p.id, depth + 1);
    }
  };
  walk("", 0);
  const parentNode = parent ? idx.byKey.get(parent) : undefined;
  const siblings = (idx.byParent.get(parentNode?.id ?? "") ?? []).filter((p) => p.key !== d.page.key);
  const move = useMutation({
    mutationFn: () => kb.move(d.page.key, { space: cross ? dest : undefined, parent, before: position || undefined }),
    onSuccess: (r) => {
      qc.setQueryData(["kb", "page", d.page.key], r);
      qc.setQueryData(["kb", "page", r.page.key], r);
      qc.invalidateQueries({ queryKey: ["kb"] });
      qc.invalidateQueries({ queryKey: ["kb-spaces"] });
      onClose();
    },
  });
  const destName = writable.find((x) => x.key === dest)?.name ?? dest;
  return (
    <Dialog title={t("knowledge.main.move.title", { title: d.page.title })} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (cross && !ask) setAsk(true);
          else move.mutate();
        }}
      >
        {writable.length > 1 && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("knowledge.move.space")}</span>
            <Select
              className="field"
              value={dest}
              onChange={(e) => {
                setDest(e.target.value);
                setParent("");
                setPosition("");
                setAsk(false);
              }}
              data-testid="sposta-spazio"
            >
              {writable.map((x) => (
                <option key={x.key} value={x.key}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.move.inside")}</span>
          <Select
            className="field"
            value={parent}
            onChange={(e) => {
              setParent(e.target.value);
              setPosition("");
              setAsk(false);
            }}
          >
            <option value="">{t("knowledge.main.move.root")}</option>
            {options.map((o) => (
              <option key={o.key} value={o.key}>
                {" ".repeat(o.depth)}
                {o.title}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("knowledge.main.move.position")}</span>
          <Select className="field" value={position} onChange={(e) => setPosition(e.target.value)}>
            <option value="">{t("knowledge.main.move.end")}</option>
            {siblings.map((s) => (
              <option key={s.key} value={s.key}>
                {t("knowledge.main.move.before", { title: s.title })}
              </option>
            ))}
          </Select>
        </label>
        {cross && (
          <p className="m-0 text-[12.5px] text-muted" data-testid="sposta-avviso">
            {t("knowledge.move.avviso", { count: moving, space: destName })}
          </p>
        )}
        {cross && ask && (
          <div
            role="alertdialog"
            aria-labelledby="sposta-conferma"
            className="flex flex-col gap-1 border-l-[3px] border-flag pl-3"
            data-testid="sposta-conferma"
          >
            <p id="sposta-conferma" className="m-0 font-semibold">
              {t("knowledge.move.conferma", { title: d.page.title, space: destName })}
            </p>
            <p className="m-0 text-[13px]">{t("knowledge.move.confirm2", { key: d.page.key })}</p>
          </div>
        )}
        <ErrorNote error={move.error} />
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {t("knowledge.main.cancel")}
          </button>
          <button className="btn btn-primary" disabled={move.isPending}>
            {cross && ask ? t("knowledge.move.si") : t("knowledge.main.move.submit")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function ControlDialog({ d, onClose }: { d: PageDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  // la finestra si apre con la periodicità che il documento ha già; se non ne ha, «Nessuna»: chi salva non
  // attiva una revisione periodica senza saperlo.
  const [controlled, setControlled] = useState(true);
  const [months, setMonths] = useState<string>(d.page.review_months ? String(d.page.review_months) : "");
  const [reviewers, setReviewers] = useState<string[]>(d.reviewers.map((r) => r.id));
  const [approvers, setApprovers] = useState<string[]>(d.approvers.map((r) => r.id));
  // Dopo il salvataggio di un documento già approvato: la proposta di avviare subito la nuova revisione.
  const [after, setAfter] = useState<PageDetail | null>(null);
  const hints = Object.fromEntries([...d.reviewers, ...d.approvers].map((r) => [r.id, r.name]));
  const same = (a: string[], b: { id: string }[]) => a.length === b.length && a.every((x) => b.some((y) => y.id === x));
  const save = useMutation({
    mutationFn: () =>
      kb.control(d.page.key, {
        controlled,
        review_months: controlled && months ? Number(months) : null,
        reviewers,
        approvers,
      }),
    onSuccess: (r) => {
      qc.setQueryData(["kb", "page", d.page.key], r);
      qc.invalidateQueries({ queryKey: ["kb", "tree"] });
      const changed = !same(reviewers, d.reviewers) || !same(approvers, d.approvers);
      if (changed && r.page.controlled && r.page.state_category === "done") setAfter(r);
      else onClose();
    },
  });
  // «Avvia una nuova revisione» e «Invia in revisione» in un solo gesto.
  const reopen = useMutation({
    mutationFn: async () => {
      const first = after!.transitions.find((x) => x.to !== "In revisione" && x.blocked.length === 0);
      if (!first) throw new Error(t("knowledge.control.cannotBeDone"));
      await api.transition(after!.page.id, first.to);
      await api.transition(after!.page.id, "In revisione");
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["kb"] });
      qc.invalidateQueries({ queryKey: ["inbox"] });
      onClose();
    },
  });
  const picker = (label: string, value: string[], set: (v: string[]) => void) => (
    <label className="flex min-w-0 flex-col gap-1">
      <span className="label">{label}</span>
      <EntitySelect
        kind="member"
        multiple
        value={value}
        hints={hints}
        filter={(o) => !o.requester}
        onChange={(v) => set(v as string[])}
        aria-label={label}
      />
    </label>
  );
  const locked =
    d.page.controlled &&
    (d.page.approved_version != null || (d.page.state_category !== "" && d.page.state_category !== "todo"));
  const missingPeople = controlled && (reviewers.length === 0 || approvers.length === 0);
  if (after) {
    return (
      <Dialog title={t("knowledge.main.panel.label")} onClose={onClose} wide>
        <div className="flex flex-col gap-3" data-testid="controllo-nuova-revisione">
          <p role="status" className="m-0">
            {t("knowledge.control.salvato")}
          </p>
          <p className="m-0 text-[13px]">
            {t("knowledge.control.neededToSign", { version: after.page.approved_version ?? after.page.version })}
          </p>
          <ErrorNote error={reopen.error} />
          <div className="flex justify-end gap-2">
            <button type="button" className="btn" onClick={onClose}>
              {t("knowledge.control.later")}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={reopen.isPending}
              onClick={() => reopen.mutate()}
            >
              {t("knowledge.control.start")}
            </button>
          </div>
        </div>
      </Dialog>
    );
  }
  return (
    <Dialog title={t("knowledge.main.panel.label")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{t("knowledge.main.control.help")}</p>
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={controlled}
            disabled={locked}
            onChange={(e) => setControlled(e.target.checked)}
          />
          {t("knowledge.main.control.page")}
        </label>
        {controlled && (
          <>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.control.periodic")}</span>
              <Select className="field" value={months} onChange={(e) => setMonths(e.target.value)}>
                <option value="">{t("knowledge.main.control.none")}</option>
                {[3, 6, 12, 24, 36].map((n) => (
                  <option key={n} value={n}>
                    {t("knowledge.main.control.everyMonths", { count: n })}
                  </option>
                ))}
                {months && ![3, 6, 12, 24, 36].includes(Number(months)) && (
                  <option value={months}>{t("knowledge.main.control.everyMonths", { count: Number(months) })}</option>
                )}
              </Select>
            </label>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {picker(t("knowledge.main.panel.reviewers"), reviewers, setReviewers)}
              {picker(t("knowledge.main.panel.approvers"), approvers, setApprovers)}
              {reviewers.some((id) => approvers.includes(id)) && (
                <p role="status" className="text-sm text-flag">
                  {t("projects.governance.docs")}
                </p>
              )}
            </div>
            <ComeSiFirma />
          </>
        )}
        {/* Senza revisori e approvatori «Invia in revisione» resta bloccato: si chiedono qui. */}
        {missingPeople && (
          <p role="status" className="m-0 text-[12.5px] font-semibold text-flag" data-testid="controllo-servono">
            {t("knowledge.newDocument.control.needed")}
          </p>
        )}
        <ErrorNote error={save.error} />
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {t("knowledge.main.cancel")}
          </button>
          <button className="btn btn-primary" disabled={save.isPending || missingPeople}>
            {t("knowledge.main.save")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Pagina non controllata: «Bozza · non controllato». Se il piano documentale del progetto l'ha segnata completa (l'autore
 * l'ha consegnata, senza approvatori), lo dice con le parole del piano: le due pagine non si contraddicono. */
function Unchecked({ pageKey, onControl }: { pageKey: string; onControl: () => void }) {
  const t = useT();
  const doc = useQuery({
    queryKey: ["docplan", "page", pageKey],
    enabled: moduleOn(useMe().data, "projects"),
    queryFn: () => plandocApi.print(pageKey),
    retry: false,
    staleTime: 60_000,
  });
  const completo = doc.data?.status === "accepted" && !doc.data.has_approver;
  return (
    <section
      aria-label={t(completo ? "knowledge.notChecked.completo.titolo" : "knowledge.newDocument.bozza.titolo")}
      className="flex flex-wrap items-center gap-x-4 gap-y-2 border-y border-hair py-2.5 text-[12.5px]"
      data-testid="non-controllato"
    >
      <span className="flex min-w-0 flex-[1_1_320px] flex-col gap-0.5">
        <span className="label">
          {t(completo ? "knowledge.notChecked.completo.titolo" : "knowledge.newDocument.bozza.titolo")}
        </span>
        <details className="text-muted">
          <summary className="cursor-pointer">{t("knowledge.source.rules")}</summary>
          {t(completo ? "knowledge.notChecked.completo.testo" : "knowledge.newDocument.bozza.testo")}
        </details>
        {/* se il piano documentale indica già chi firma, lo si dice prima di controllare il documento. */}
        {doc.data?.project && doc.data.approvers.length > 0 && (
          <span className="text-muted" data-testid="non-controllato-firmano">
            {t("knowledge.notChecked.sign", { names: doc.data.approvers.join(", ") })}
          </span>
        )}
      </span>
      <button type="button" className="btn" onClick={onControl}>
        {t("knowledge.newDocument.bozza.azione")}
      </button>
    </section>
  );
}

/** come si firma un documento controllato (tutti o uno) secondo la regola vigente, con il collegamento alla regola
 * solo per chi può cambiarla. */
function ComeSiFirma() {
  const t = useT();
  const regola = useDocumentRule();
  const r = regola.data;
  if (!r) return null;
  const frase =
    r.mode === "any"
      ? t("knowledge.control.firma.uno")
      : r.mode === "all"
        ? t("knowledge.control.firma.tutti")
        : t("knowledge.control.firma.mixed");
  return (
    <p className="m-0 text-[12.5px]" data-testid="controllo-come-si-firma">
      <span className="font-semibold">{frase}</span>{" "}
      <span className="text-muted">{t("knowledge.control.firma.regola")}</span>{" "}
      {r.canEdit && (
        <Link
          to="/settings/who-approves"
          hash={`chi-approva-${r.id}`}
          className="touch-44 inline-flex items-center text-accent underline md:min-h-0"
          data-testid="controllo-cambia-chi-approva"
        >
          {t("knowledge.control.firma.cambia")}
        </Link>
      )}
    </p>
  );
}

function DeleteDialog({ d, onClose }: { d: PageDetail; onClose: () => void }) {
  const t = useT();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const remove = useMutation({
    mutationFn: () => kb.remove(d.page.key),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["kb"] });
      navigate({ to: "/documents/spaces/$space", params: { space: d.page.space_key } });
    },
  });
  return (
    <Dialog title={t("knowledge.main.delete.title")} onClose={onClose}>
      <p className="m-0">
        {t("knowledge.main.delete.body", {
          title: d.page.title,
          children: d.children.length > 0 ? t("knowledge.main.delete.children", { count: d.children.length }) : "",
        })}
      </p>
      <ErrorNote error={remove.error} />
      <div className="flex justify-end gap-2">
        <button className="btn" onClick={onClose}>
          {t("knowledge.main.cancel")}
        </button>
        <button className="btn btn-danger" disabled={remove.isPending} onClick={() => remove.mutate()}>
          {t("knowledge.main.delete.submit")}
        </button>
      </div>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Storia: versioni, confronto, ripristino

function History({ d, search, onSearch }: { d: PageDetail; search: PageSearch; onSearch: (s: PageSearch) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const key = d.page.key;
  const list = useQuery({ queryKey: ["kb", "versions", key, d.page.version], queryFn: () => kb.versions(key) });
  const items = list.data?.items ?? [];
  const to = search.to ?? d.page.version;
  const from = search.from ?? Math.max(1, to - 1);
  const comparing = search.from !== undefined || search.to !== undefined;
  const view = search.v;
  const diff = useQuery({
    queryKey: ["kb", "diff", key, from, to],
    queryFn: () => kb.diff(key, from, to),
    enabled: comparing && from !== to,
  });
  const version = useQuery({
    queryKey: ["kb", "version", key, view],
    queryFn: () => kb.version(key, view!),
    enabled: !!view,
  });
  const restore = useMutation({
    mutationFn: (n: number) => kb.restore(key, n),
    onSuccess: (r) => {
      qc.setQueryData(["kb", "page", key], r);
      qc.invalidateQueries({ queryKey: ["kb", "versions", key] });
      onSearch({ view: "history" });
    },
  });
  return (
    <div className="flex flex-col gap-5">
      <section className="flex flex-col gap-2">
        <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>}>
          {t("knowledge.main.history.versions")}
        </SectionTitle>
        <ErrorNote error={list.error ?? restore.error} />
        <div className="max-w-full overflow-x-auto">
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr>
                {[
                  t("knowledge.main.history.colVersion"),
                  t("knowledge.main.history.colWhen"),
                  t("knowledge.main.history.colWho"),
                  t("knowledge.main.history.colNote"),
                  "",
                ].map((h, i) => (
                  <th
                    key={i}
                    scope="col"
                    className={`label border-b-2 border-rule py-1.5 pr-3 text-left ${i === 1 ? "hidden sm:table-cell" : ""}`}
                  >
                    {h || <span className="sr-only">{t("knowledge.main.settings.actions")}</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {items.map((v) => (
                <VersionRow
                  key={v.version}
                  v={v}
                  canRestore={d.rights.write && !v.current}
                  active={view === v.version}
                  onView={() => onSearch({ view: "history", v: v.version })}
                  onCompare={() => onSearch({ view: "history", from: Math.max(1, v.version - 1), to: v.version })}
                  onRestore={() => restore.mutate(v.version)}
                />
              ))}
            </tbody>
          </table>
        </div>
      </section>
      {items.length > 1 && (
        <section className="flex flex-col gap-2" aria-label={t("knowledge.main.history.compareLabel")}>
          <SectionTitle>{t("knowledge.main.history.compare")}</SectionTitle>
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.history.from")}</span>
              <Select
                className="field py-1"
                value={from}
                onChange={(e) => onSearch({ view: "history", from: Number(e.target.value), to: to })}
              >
                {items.map((v) => (
                  <option key={v.version} value={v.version}>
                    v{v.version}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("knowledge.main.history.to")}</span>
              <Select
                className="field py-1"
                value={to}
                onChange={(e) => onSearch({ view: "history", from: from, to: Number(e.target.value) })}
              >
                {items.map((v) => (
                  <option key={v.version} value={v.version}>
                    v{v.version}
                  </option>
                ))}
              </Select>
            </label>
            {!comparing && (
              <button className="btn" onClick={() => onSearch({ view: "history", from: from, to: to })}>
                {t("knowledge.main.history.compare")}
              </button>
            )}
          </div>
          <ErrorNote error={diff.error} />
          {comparing && from === to && <p className="m-0 text-muted">{t("knowledge.main.history.pickTwo")}</p>}
          {comparing && diff.data && <DiffView c={diff.data} />}
        </section>
      )}
      {view && (
        <section className="flex flex-col gap-2" aria-label={t("knowledge.main.history.version", { version: view })}>
          <SectionTitle
            aside={
              <button className="text-[12px] text-muted underline" onClick={() => onSearch({ view: "history" })}>
                {t("knowledge.main.close")}
              </button>
            }
          >
            {t("knowledge.main.history.version", { version: view })}
          </SectionTitle>
          <ErrorNote error={version.error} />
          {version.data && (
            <>
              <h2 className="m-0 text-[22px] font-bold">{version.data.title}</h2>
              <PageMarkdown text={version.data.body} />
            </>
          )}
        </section>
      )}
    </div>
  );
}

function VersionRow({
  v,
  canRestore,
  active,
  onView,
  onCompare,
  onRestore,
}: {
  v: VersionInfo;
  canRestore: boolean;
  active: boolean;
  onView: () => void;
  onCompare: () => void;
  onRestore: () => void;
}) {
  const t = useT();
  const [confirm, setConfirm] = useState(false);
  return (
    <tr className={active ? "bg-sel" : undefined}>
      <td className="border-b border-hair py-1.5 pr-3 align-top whitespace-nowrap">
        <span className="font-mono tabular">v{v.version}</span>
        {v.current && (
          <span className="ml-1.5 text-[10.5px] font-semibold text-accent">{t("knowledge.main.row.current")}</span>
        )}
        {v.in_force && (
          <span className="ml-1.5 text-[10.5px] font-semibold text-ok">{t("knowledge.main.row.inForce")}</span>
        )}
        {v.approved_at && !v.in_force && (
          <span className="ml-1.5 text-[10.5px] text-muted">{t("knowledge.main.row.approved")}</span>
        )}
      </td>
      <td
        className="hidden border-b border-hair py-1.5 pr-3 align-top whitespace-nowrap sm:table-cell"
        title={fmtDateTime(v.created_at, {})}
      >
        {fmtDateTime(v.created_at)}
      </td>
      <td className="border-b border-hair py-1.5 pr-3 align-top">{v.author || "—"}</td>
      <td className="border-b border-hair py-1.5 pr-3 align-top">
        {v.note || <span className="text-muted">—</span>}
        {v.approved_by && (
          <span className="block text-[11.5px] text-muted">
            {t("knowledge.main.row.approvedBy", { name: v.approved_by })}
          </span>
        )}
      </td>
      <td className="border-b border-hair py-1.5 text-right align-top whitespace-nowrap">
        <span className="flex flex-wrap justify-end gap-x-2 text-[12px]">
          <button className="text-accent underline" onClick={onView}>
            {t("knowledge.main.row.view")}
          </button>
          {v.version > 1 && (
            <button className="text-accent underline" onClick={onCompare}>
              {t("knowledge.main.row.diff")}
            </button>
          )}
          {canRestore && !confirm && (
            <button className="text-muted underline hover:text-fg" onClick={() => setConfirm(true)}>
              {t("knowledge.main.row.restore")}
            </button>
          )}
          {confirm && (
            <>
              <button className="font-semibold text-danger underline" onClick={onRestore}>
                {t("knowledge.main.row.confirmRestore")}
              </button>
              <button className="text-muted underline" onClick={() => setConfirm(false)}>
                {t("knowledge.main.row.no")}
              </button>
            </>
          )}
        </span>
      </td>
    </tr>
  );
}

function DiffView({ c }: { c: Comparison }) {
  const t = useT();
  const [onlyChanges, setOnlyChanges] = useState(true);
  // Con «solo le modifiche» restano 2 righe di contesto attorno a ogni cambiamento.
  const keep = useMemo(() => {
    const k = new Set<number>();
    c.lines.forEach((l, i) => {
      if (l.op !== "eq") for (let j = i - 2; j <= i + 2; j++) k.add(j);
    });
    return k;
  }, [c]);
  const st = c.stats;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12.5px]">
        <span>
          v{c.from.version} ({c.from.author}) → v{c.to.version} ({c.to.author})
        </span>
        <span className="text-ok">{t("knowledge.main.diff.added", { count: st.added })}</span>
        <span className="text-danger">{t("knowledge.main.diff.removed", { count: st.removed })}</span>
        <span className="text-accent">{t("knowledge.main.diff.changed", { count: st.changed })}</span>
        {c.title_changed && <span>{t("knowledge.main.diff.title", { from: c.from.title, to: c.to.title })}</span>}
        <label className="ml-auto flex items-center gap-1.5">
          <input type="checkbox" checked={onlyChanges} onChange={(e) => setOnlyChanges(e.target.checked)} />
          {t("knowledge.main.diff.onlyChanges")}
        </label>
      </div>
      {st.added + st.removed + st.changed === 0 ? (
        <p className="m-0 text-muted">{t("knowledge.main.diff.same")}</p>
      ) : (
        <div className="max-w-full overflow-x-auto border-y border-hair font-mono text-[12.5px] leading-relaxed">
          {c.lines.map((l, i) => {
            if (onlyChanges && !keep.has(i)) {
              return keep.has(i - 1) ? (
                <div key={i} className="px-2 text-muted">
                  ⋯
                </div>
              ) : null;
            }
            const mark = l.op === "add" ? "+" : l.op === "del" ? "−" : l.op === "mod" ? "~" : " ";
            // i18n-ok: classi CSS
            const cls =
              l.op === "add"
                ? "bg-ok/10 border-ok"
                : l.op === "del"
                  ? "bg-danger/10 border-danger"
                  : l.op === "mod"
                    ? "bg-sel border-accent"
                    : "border-transparent";
            return (
              <div key={i} className={`flex min-w-0 gap-2 border-l-2 px-2 ${cls}`}>
                <span
                  className="w-16 shrink-0 text-right text-[11px] text-muted tabular select-none"
                  aria-hidden="true"
                >
                  {l.a ?? ""}
                  {l.a && l.b ? ":" : ""}
                  {l.b ?? ""}
                </span>
                <span className="w-3 shrink-0 select-none" aria-hidden="true">
                  {mark}
                </span>
                <span className="sr-only">
                  {l.op === "add"
                    ? t("knowledge.main.diff.opAdd")
                    : l.op === "del"
                      ? t("knowledge.main.diff.opDel")
                      : l.op === "mod"
                        ? t("knowledge.main.diff.opMod")
                        : ""}
                </span>
                <span className="min-w-0 flex-1 break-words whitespace-pre-wrap">
                  {l.op === "mod" && l.parts
                    ? l.parts.map((p, j) =>
                        p.op === "eq" ? (
                          <span key={j}>{p.text}</span>
                        ) : p.op === "add" ? (
                          <ins key={j} className="bg-ok/20 text-fg no-underline">
                            {p.text}
                          </ins>
                        ) : (
                          <del key={j} className="bg-danger/15 text-muted">
                            {p.text}
                          </del>
                        ),
                      )
                    : l.text || " "}
                </span>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function isApiError(e: unknown, code: string): boolean {
  return e instanceof ApiError && e.code === code;
}
