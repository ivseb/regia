// Portale del fornitore (/supplier): l'interfaccia delle persone dei fornitori delegati
// (member_type «supplier», internal/api/suppliers/suppliers.go). Il server lascia loro solo un elenco chiuso
// di API (accesso, profilo, notifiche, /supplier-portal): questo guscio e le sue pagine non ne
// chiamano altre. Niente menu interni, ricerca, contatori di «Da fare» né aggiornamenti in tempo
// reale (/events): i dati si ricaricano a intervalli. Qualsiasi altro indirizzo riporta qui.
//
// Il linguaggio è per chi corregge, non per chi fa sicurezza: tempo rimasto in parole, chi ci
// lavora, tre azioni (Prendo io, Inizio, Risolta). I dettagli tecnici ci sono, ma dopo.
import { Suspense, lazy, useEffect, useId, useState, type ReactNode } from "react";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { collab, type Me, type Notification } from "../../api";
import { providersApi, type PortalAction, type PortalApp } from "../../api/suppliersApi";
import { actionsFor, tempoRimasto } from "./suppliersModel";
import type { BulkResult, Item } from "../../api/vulnApi";
import { Logo, SourceLink } from "../../components/brand";
import { ThemeSwitch, useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { signOut } from "../../lib/signOut";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import type { Key } from "../../i18n/core";
import { Describe } from "../todo/Notifications";
import { dayText } from "./parts";
import { nextOffset, problemsOf } from "./problemPages";
import { SupplierWork } from "./ExternalWork";
import { AppWork } from "./AppWork";

// Profilo: secondo fattore e lingua (API consentite ai fornitori: /me/mfa, /me/language). Niente sezione
// «Aspetto»: la sua anteprima legge i nomi delle fasi (/state-labels), fuori dal perimetro; chiaro e
// scuro si scelgono dal menu.
const MfaSection = lazy(() => import("../auth/Mfa").then((m) => ({ default: m.MfaSection })));
const LanguageSection = lazy(() => import("../auth/LanguageSettings").then((m) => ({ default: m.LanguageSection })));

const BASE = "/supplier";
const REFRESH = 120_000;

type T = ReturnType<typeof useT>;

const usePortal = (enabled = true) =>
  useQuery({ queryKey: ["supplier-portal"], queryFn: providersApi.portal, enabled, refetchInterval: REFRESH });

// ---------------------------------------------------------------------------
// Guscio

export function SupplierShell({ me, children }: { me: Me; children: ReactNode }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const path = useRouterState({ select: (s) => s.location.pathname });
  // La pagina disegnata è quella delle corrispondenze caricate, non dell'indirizzo: durante il ritorno
  // al portale l'indirizzo è già /supplier ma la pagina interna di prima è ancora lì (e chiamerebbe
  // le sue API). Si mostra solo una pagina del portale.
  const shown = useRouterState({ select: (s) => s.matches[s.matches.length - 1]?.routeId ?? "" });
  const under = (p: string) => p === BASE || p.startsWith(BASE + "/");
  const allowed = under(path);
  const ready = allowed && under(shown);
  useEffect(() => {
    if (allowed) return;
    // Il link a un'applicazione (per esempio da un'email) apre i suoi problemi; il resto la pagina iniziale.
    const m = /^\/e\/([A-Za-z][A-Za-z0-9_]*-\d+)/.exec(path);
    void navigate({ to: BASE, search: m ? { app: m[1].toUpperCase() } : {}, replace: true });
  }, [allowed, path, navigate]);
  const on = !!me.active_tenant;
  const portal = usePortal(on);
  const unread = useQuery({
    queryKey: ["notifications", "count"],
    queryFn: collab.unread,
    enabled: on,
    refetchInterval: REFRESH,
  });
  const logout = useMutation({
    mutationFn: signOut,
    onSuccess: () => {
      qc.clear();
      window.location.assign("/");
    },
  });
  useEffect(() => {
    document.title = `${t("suppliers.portal.title")} · Regia`;
  }, [t, path]);
  const tenantName = me.tenants.find((x) => x.tenant_id === me.active_tenant?.tenant_id)?.name ?? "Regia";
  const supplier = portal.data?.supplier;
  const n = unread.data?.unread ?? 0;
  const voce = "nav-voce flex min-h-11 items-center gap-2 px-3 py-1.5 text-fg no-underline md:min-h-0 md:pl-[30px]";
  const links: { to: string; label: string; count?: number }[] = [
    { to: BASE, label: t("suppliers.portal.nav.todo") },
    { to: `${BASE}/notices`, label: t("suppliers.portal.nav.notices"), count: n },
    { to: `${BASE}/profile`, label: t("suppliers.portal.nav.profile") },
  ];
  const account = (
    <>
      <ThemeSwitch />
      <div className="flex items-center gap-2.5">
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="font-semibold [overflow-wrap:anywhere]">{me.display_name}</span>
          <span className="text-[12px] [overflow-wrap:anywhere] text-muted">{me.email}</span>
        </span>
        <button
          className="min-h-11 text-[12px] text-muted underline hover:text-fg md:min-h-0"
          onClick={() => logout.mutate()}
        >
          {t("shell.logout")}
        </button>
      </div>
      <SourceLink className="text-muted" />
    </>
  );
  const active = (to: string) =>
    to === BASE ? path === BASE || path.startsWith(`${BASE}/problems/`) : path === to || path.startsWith(to + "/");
  return (
    <div className="m-devsecops flex min-h-screen flex-col md:flex-row">
      <a href="#contenuto" className="skip-link">
        {t("shell.skip")}
      </a>
      <nav
        aria-label={t("suppliers.portal.nav.label")}
        className="flex flex-col gap-4 border-b border-hair bg-side px-4 py-4 md:sticky md:top-0 md:h-screen md:w-[248px] md:shrink-0 md:border-r md:border-b-0 md:px-3"
      >
        <div className="flex items-center gap-2.5">
          <Logo />
          <span className="min-w-0 truncate text-[15px] font-bold" title={tenantName}>
            {tenantName}
          </span>
        </div>
        <span className="label text-muted">
          {supplier ? t("suppliers.portal.supplierNamed", { name: supplier }) : t("suppliers.portal.supplier")}
        </span>
        <ul className="m-0 flex list-none flex-wrap gap-1 p-0 md:flex-col md:gap-0.5">
          {links.map((l) => (
            <li key={l.to}>
              <Link
                to={l.to as never}
                aria-current={active(l.to) ? "page" : undefined}
                className={`${voce} ${active(l.to) ? "nav-attiva" : ""}`}
              >
                <span className="flex-1">{l.label}</span>
                {!!l.count && (
                  <span className="nav-conta urgente tabular">
                    {l.count}
                    <span className="sr-only"> {t("suppliers.portal.unreadSr")}</span>
                  </span>
                )}
              </Link>
            </li>
          ))}
        </ul>
        <div className="mt-auto hidden flex-col gap-3 border-t border-hair pt-4 md:flex">{account}</div>
      </nav>
      <main id="contenuto" tabIndex={-1} className="flex min-w-0 flex-1 flex-col outline-none">
        {ready && on ? children : null}
      </main>
      {/* Sul telefono persona, tema e uscita stanno in fondo: in cima resterebbero prima del lavoro. */}
      <footer className="flex flex-col gap-3 border-t border-hair px-4 py-4 md:hidden">{account}</footer>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Parole: tempo rimasto, gravità, chi ci lavora

const SEV_KEY: Record<string, Key> = {
  critical: "suppliers.sev.critical",
  high: "suppliers.sev.high",
  medium: "suppliers.sev.medium",
  low: "suppliers.sev.low",
};
const SEV_TONE: Record<string, string> = {
  critical: "text-danger",
  high: "text-flag",
  medium: "text-fg",
  low: "text-muted",
};

function sevText(t: T, severity: string): string {
  return SEV_KEY[severity] ? t(SEV_KEY[severity]) : t("suppliers.sev.other");
}

/** «Falla critica in lodash» oppure «Falla critica». */
function problemTitle(t: T, v: Pick<Item, "severity" | "package">): string {
  return v.package
    ? t("suppliers.problem.inPackage", { severity: sevText(t, v.severity), package: v.package })
    : sevText(t, v.severity);
}

function dueText(t: T, due: string | null): string {
  const r = tempoRimasto(due);
  if (r.kind === "none") return t("suppliers.due.none");
  if (r.kind === "overdue")
    return r.unit === "now"
      ? t("suppliers.due.overdueNow")
      : r.unit === "hours"
        ? t("suppliers.due.overdueHours", { count: r.n })
        : t("suppliers.due.overdueDays", { count: r.n });
  return r.unit === "now"
    ? t("suppliers.due.leftNow")
    : r.unit === "hours"
      ? t("suppliers.due.leftHours", { count: r.n })
      : t("suppliers.due.leftDays", { count: r.n });
}

/** Il tempo rimasto con il suo segno: quadrato rosso se scaduto, cerchio arancio entro due giorni, verde oltre. */
function Due({ due, className = "" }: { due: string | null; className?: string }) {
  const t = useT();
  const r = tempoRimasto(due);
  const tone =
    r.kind === "none"
      ? "text-muted"
      : r.kind === "overdue"
        ? "text-danger"
        : r.unit === "days"
          ? "text-ok"
          : "text-flag";
  const mark = r.kind === "overdue" ? "■" : "●";
  return (
    <span
      className={`inline-flex items-baseline gap-1.5 font-semibold whitespace-nowrap ${tone} ${className}`}
      title={due ? t("suppliers.due.at", { when: fmtDateTime(due) }) : undefined}
    >
      <span aria-hidden="true">{mark}</span>
      {dueText(t, due)}
    </span>
  );
}

function whoText(t: T, v: Pick<Item, "stage" | "assignee">): string {
  if (v.stage === "in_progress")
    return v.assignee ? t("suppliers.who.working", { name: v.assignee }) : t("suppliers.who.workingAnon");
  if (v.stage === "taken")
    return v.assignee ? t("suppliers.who.taken", { name: v.assignee }) : t("suppliers.who.takenAnon");
  return v.assignee ? t("suppliers.who.assigned", { name: v.assignee }) : t("suppliers.who.nobody");
}

const ACTION_KEY: Record<PortalAction, Key> = {
  take: "suppliers.action.take",
  start: "suppliers.action.start",
  resolve: "suppliers.action.resolve",
};

/** Esito di un'azione in una frase: cambiata, riservata (critica) o già spostata da altri. */
function resultText(t: T, action: PortalAction, r: BulkResult): string {
  if (r.reserved) return t("suppliers.result.reserved");
  if (r.changed > 0)
    return t(
      action === "take"
        ? "suppliers.result.take"
        : action === "start"
          ? "suppliers.result.start"
          : "suppliers.result.resolve",
    );
  return t("suppliers.result.none");
}

/** Le azioni su una vulnerabilità; per le critiche, la frase su chi le chiude. */
function Actions({
  v,
  describedBy,
  pending,
  onAct,
}: {
  v: Item;
  describedBy?: string;
  pending: boolean;
  onAct: (a: PortalAction) => void;
}) {
  const t = useT();
  const acts = actionsFor(v.stage, v.severity);
  return (
    <div className="flex flex-col items-start gap-1.5">
      {acts.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {acts.map((a, i) => (
            <button
              key={a}
              type="button"
              className={`btn ${i === 0 ? "btn-primary" : ""}`}
              aria-describedby={describedBy}
              disabled={pending}
              onClick={() => onAct(a)}
            >
              {t(ACTION_KEY[a])}
            </button>
          ))}
        </div>
      )}
      {v.severity === "critical" && (
        <span className="max-w-[34ch] text-[12.5px] text-muted">{t("suppliers.criticalNote")}</span>
      )}
    </div>
  );
}

/** Azione con l'esito detto in una frase (regione «status»); ricarica portale ed elenco. */
function useAct() {
  const t = useT();
  const qc = useQueryClient();
  const [said, setSaid] = useState("");
  const act = useMutation({
    mutationFn: ({ id, action }: { id: string; action: PortalAction }) => providersApi.act([id], action),
    onSuccess: (r, { action }) => {
      setSaid(resultText(t, action, r));
      void qc.invalidateQueries({ queryKey: ["supplier-portal"] });
      void qc.invalidateQueries({ queryKey: ["supplier-vulns"] });
      void qc.invalidateQueries({ queryKey: ["supplier-vuln"] });
    },
    onError: () => setSaid(""),
  });
  return { act, said };
}

// ---------------------------------------------------------------------------
// Pagina iniziale: problemi da correggere e applicazioni affidate

export function FornitoreHome({ app }: { app?: string }) {
  const t = useT();
  const me = useMe().data;
  const portal = usePortal();
  const apps = portal.data?.applications ?? [];
  const chosen = app ? apps.find((a) => a.key === app) : undefined;
  return (
    <div className="flex flex-col gap-8 pb-12">
      <header className="flex flex-col gap-1 px-4 pt-6 md:px-7">
        <span className="label text-muted">{me ? t("suppliers.portal.who", { name: me.display_name }) : ""}</span>
        <h1 className="m-0 text-[34px] leading-[1.05] font-bold tracking-[-0.025em]">
          {portal.data?.supplier ?? t("suppliers.portal.title")}
        </h1>
        <span className="mt-2 block h-1 w-14 bg-mc" aria-hidden="true" />
        <p className="mt-3 mb-0 max-w-[70ch]">
          {t("suppliers.portal.scope")}{" "}
          {portal.data && <span className="text-muted">{t("suppliers.portal.count", { count: apps.length })}</span>}
        </p>
        <p className="m-0 max-w-[70ch] text-muted">{t("suppliers.portal.responsibility")}</p>
      </header>
      {me?.active_tenant && <SupplierWork member={me.active_tenant.member_id} />}
      <AppWork apps={apps} />
      <ErrorNote error={portal.error} />
      {portal.isPending ? (
        <Loading className="px-4 md:px-7" />
      ) : apps.length === 0 ? (
        <p className="m-0 px-4 text-muted md:px-7">{t("suppliers.portal.noApps")}</p>
      ) : (
        <>
          <Problems app={chosen?.key} appTitle={chosen?.title} />
          <Applications apps={apps} chosen={chosen?.key} />
        </>
      )}
    </div>
  );
}

function Problems({ app, appTitle }: { app?: string; appTitle?: string }) {
  const t = useT();
  const list = useInfiniteQuery({
    queryKey: ["supplier-vulns", app ?? ""],
    queryFn: ({ pageParam }) => providersApi.vulns({ application: app, offset: pageParam }),
    initialPageParam: 0,
    getNextPageParam: (_, pages) => nextOffset(pages),
    refetchInterval: REFRESH,
    placeholderData: (p) => p,
  });
  const { act, said } = useAct();
  const { items, total } = problemsOf(list.data?.pages ?? []);
  return (
    <section className="flex flex-col px-4 md:px-7" aria-labelledby="problemi">
      <div className="flex flex-wrap items-baseline gap-x-3 border-b-2 border-rule pb-1.5">
        <h2 id="problemi" className="m-0 text-[20px] font-bold">
          {t("suppliers.problems.title")}
        </h2>
        {list.data && (
          <span className="font-mono text-[11.5px] text-muted tabular">
            {t("suppliers.problems.count", { count: total })}
          </span>
        )}
        {appTitle && (
          <span className="flex flex-wrap items-baseline gap-2 text-[13px]">
            <span>{t("suppliers.problems.onlyApp", { app: appTitle })}</span>
            <Link to="/supplier" search={{}} className="text-accent underline">
              {t("suppliers.problems.all")}
            </Link>
          </span>
        )}
      </div>
      <p className="m-0 mt-2 text-[12.5px] text-muted">{t("suppliers.problems.order")}</p>
      <div role="status" aria-live="polite" className="min-h-0">
        {said && <p className="m-0 mt-3 border-l-2 border-accent bg-sel px-3 py-2 font-semibold">{said}</p>}
      </div>
      <ErrorNote error={list.error ?? act.error} />
      {list.isPending && <Loading className="py-4" />}
      {list.data && items.length === 0 && <p className="m-0 py-6 text-muted">{t("suppliers.problems.none")}</p>}
      <ul className="m-0 list-none p-0">
        {items.map((v) => (
          <ProblemRow key={v.id} v={v} pending={act.isPending} onAct={(action) => act.mutate({ id: v.id, action })} />
        ))}
      </ul>
      {list.hasNextPage && (
        <div className="pt-3">
          <button
            type="button"
            className="btn"
            disabled={list.isFetchingNextPage}
            onClick={() => void list.fetchNextPage()}
          >
            {t("suppliers.problems.more", { count: total - items.length })}
          </button>
        </div>
      )}
    </section>
  );
}

function ProblemRow({ v, pending, onAct }: { v: Item; pending: boolean; onAct: (a: PortalAction) => void }) {
  const t = useT();
  const id = useId();
  return (
    <li className="flex flex-wrap items-start gap-x-5 gap-y-2 border-b border-hair py-3.5" data-testid="problema">
      <Due due={v.due_at} className="min-w-[150px] pt-0.5" />
      <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-0.5">
        <Link id={id} to="/supplier/problems/$id" params={{ id: v.id }} className="font-bold text-fg">
          {v.application ?? "—"} · {problemTitle(t, v)}
        </Link>
        <span className="text-[13px] text-muted">
          {whoText(t, v)}
          {v.fixed_in ? ` · ${t("suppliers.problem.fixedIn", { version: v.fixed_in })}` : ""}
        </span>
        <span className="font-mono text-[12px] text-muted">{v.cve}</span>
      </div>
      <Actions v={v} describedBy={id} pending={pending} onAct={onAct} />
    </li>
  );
}

function Applications({ apps, chosen }: { apps: PortalApp[]; chosen?: string }) {
  const t = useT();
  const th = "border-b-2 border-rule px-2 py-2 text-left align-bottom";
  const td = "border-b border-hair px-2 py-2.5 align-top";
  const num = (n: number, tone: string) => <span className={n > 0 ? `font-semibold ${tone}` : "text-muted"}>{n}</span>;
  return (
    <section className="flex flex-col px-4 md:px-7" aria-labelledby="applicazioni-affidate">
      <div className="border-b-2 border-rule pb-1.5">
        <h2 id="applicazioni-affidate" className="m-0 text-[20px] font-bold">
          {t("suppliers.apps.title")}
        </h2>
      </div>
      <p className="m-0 mt-2 text-[12.5px] text-muted">{t("suppliers.apps.help")}</p>
      <div className="overflow-x-auto">
        <table
          className="w-full min-w-[760px] border-collapse text-[13.5px] tabular"
          data-testid="applicazioni-affidate"
        >
          <thead>
            <tr className="label">
              <th scope="col" className={`${th} pl-0`}>
                {t("suppliers.apps.col.app")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.critical")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.high")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.medium")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.low")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.overdue")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.nextDue")}
              </th>
              <th scope="col" className={th}>
                {t("suppliers.apps.col.team")}
              </th>
              <th scope="col" className={`${th} pr-0`}>
                {t("suppliers.apps.col.until")}
              </th>
            </tr>
          </thead>
          <tbody>
            {apps.map((a) => (
              <tr key={a.id} className={chosen === a.key ? "bg-sel" : ""}>
                <th scope="row" className={`${td} pl-0 text-left font-normal`}>
                  <Link
                    to="/supplier"
                    search={{ app: a.key }}
                    className="font-semibold text-fg"
                    aria-current={chosen === a.key ? "true" : undefined}
                  >
                    {a.title}
                  </Link>
                  <span className="block font-mono text-[11.5px] text-muted">{a.key}</span>
                </th>
                <td className={td}>{num(a.critical, "text-danger")}</td>
                <td className={td}>{num(a.high, "text-flag")}</td>
                <td className={td}>{num(a.medium, "text-fg")}</td>
                <td className={td}>{num(a.low, "text-fg")}</td>
                <td className={td}>{num(a.overdue, "text-danger")}</td>
                <td className={td}>{a.next_due ? <Due due={a.next_due} /> : <span className="text-muted">—</span>}</td>
                <td className={td}>{a.team ?? <span className="text-muted">{t("suppliers.apps.noTeam")}</span>}</td>
                <td className={`${td} pr-0`}>{dayText(a.ends_on)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

// ---------------------------------------------------------------------------
// Dettaglio di una vulnerabilità

export function FornitoreProblema({ id }: { id: string }) {
  const t = useT();
  const d = useQuery({
    queryKey: ["supplier-vuln", id],
    queryFn: () => providersApi.vuln(id),
    refetchInterval: REFRESH,
  });
  const { act, said } = useAct();
  const titleId = useId();
  const v = d.data;
  return (
    <div className="flex max-w-[900px] flex-col gap-6 px-4 pt-6 pb-12 md:px-7">
      <Link to="/supplier" className="self-start text-[13px] text-accent underline">
        {t("suppliers.detail.back")}
      </Link>
      <ErrorNote error={d.error} />
      {d.isPending && <Loading />}
      {v && (
        <>
          <header className="flex flex-col gap-1">
            <span className="label text-muted">{v.application ?? "—"}</span>
            <h1 id={titleId} className="m-0 text-[30px] leading-[1.1] font-bold tracking-[-0.02em]">
              {problemTitle(t, v)}
            </h1>
            <span className="mt-2 block h-1 w-14 bg-mc" aria-hidden="true" />
          </header>
          <dl className="m-0 grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-3">
            <Fact label={t("suppliers.detail.time")}>
              <Due due={v.due_at} />
            </Fact>
            <Fact label={t("suppliers.detail.who")}>{whoText(t, v)}</Fact>
            <Fact label={t("suppliers.detail.severity")}>
              <span className={`font-semibold ${SEV_TONE[v.severity] ?? ""}`}>{sevText(t, v.severity)}</span>
            </Fact>
          </dl>
          <section className="flex flex-col gap-2">
            <SectionTitle>{t("suppliers.detail.what")}</SectionTitle>
            <p className="m-0 max-w-[70ch]">
              {v.fixed_in && v.package
                ? t("suppliers.detail.whatUpdate", { package: v.package, version: v.fixed_in })
                : t("suppliers.detail.whatManual")}
            </p>
            <div role="status" aria-live="polite">
              {said && <p className="m-0 border-l-2 border-accent bg-sel px-3 py-2 font-semibold">{said}</p>}
            </div>
            <ErrorNote error={act.error} />
            <Actions
              v={v}
              describedBy={titleId}
              pending={act.isPending}
              onAct={(action) => act.mutate({ id: v.id, action })}
            />
            {actionsFor(v.stage, v.severity).length === 0 && v.severity !== "critical" && (
              <p className="m-0 text-muted">{t("suppliers.detail.nothingToDo")}</p>
            )}
          </section>
          <section className="flex flex-col">
            <SectionTitle>{t("suppliers.detail.tech")}</SectionTitle>
            <dl className="m-0 grid grid-cols-[minmax(120px,200px)_minmax(0,1fr)] text-[13.5px]">
              <Row label={t("suppliers.detail.id")}>
                <span className="font-mono">{[v.cve, ...v.aliases.filter((a) => a !== v.cve)].join(" · ")}</span>
              </Row>
              <Row label={t("suppliers.detail.package")}>
                {v.package ? <span className="font-mono">{v.package}</span> : "—"}
              </Row>
              <Row label={t("suppliers.detail.version")}>
                {v.version ? <span className="font-mono">{v.version}</span> : "—"}
              </Row>
              <Row label={t("suppliers.detail.fixedIn")}>
                {v.fixed_in ? <span className="font-mono">{v.fixed_in}</span> : t("suppliers.detail.noFix")}
              </Row>
              {v.layer && (
                <Row label={t("suppliers.detail.layer")}>
                  <span className="font-mono [overflow-wrap:anywhere]">{v.layer}</span>
                </Row>
              )}
              <Row label={t("suppliers.detail.service")}>{v.service ?? "—"}</Row>
              <Row label={t("suppliers.detail.firstSeen")}>{fmtDate(v.first_seen)}</Row>
              <Row label={t("suppliers.detail.dueAt")}>
                {v.due_at ? fmtDateTime(v.due_at) : t("suppliers.due.none")}
              </Row>
              <Row label={t("suppliers.detail.team")}>{v.team ?? "—"}</Row>
              {v.url && (
                <Row label={t("suppliers.detail.link")}>
                  <a href={v.url} target="_blank" rel="noopener noreferrer" className="[overflow-wrap:anywhere]">
                    {v.url}
                  </a>
                </Row>
              )}
            </dl>
          </section>
          {v.events.length > 0 && (
            <section className="flex flex-col">
              <SectionTitle>{t("suppliers.detail.history")}</SectionTitle>
              <ol className="m-0 list-none p-0">
                {v.events.map((e, i) => (
                  <li key={i} className="flex flex-wrap gap-x-3 border-b border-hair py-2 text-[13px]">
                    <time dateTime={e.at} className="font-mono text-[12px] text-muted tabular">
                      {fmtDateTime(e.at)}
                    </time>
                    <span className="min-w-0 flex-1">
                      {e.to
                        ? t("suppliers.detail.event", { stage: stageText(t, e.to) })
                        : t("suppliers.detail.eventPlain")}
                      {e.actor && <span className="text-muted"> · {e.actor}</span>}
                      {e.note && <span className="block text-muted [overflow-wrap:anywhere]">{e.note}</span>}
                    </span>
                  </li>
                ))}
              </ol>
            </section>
          )}
          {v.others.length > 0 && (
            <section className="flex flex-col">
              <SectionTitle>{t("suppliers.detail.others")}</SectionTitle>
              <ul className="m-0 list-none p-0">
                {v.others.map((o) => (
                  <li key={o.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-2">
                    <Link to="/supplier/problems/$id" params={{ id: o.id }} className="font-semibold">
                      {o.application ?? "—"}
                    </Link>
                    <Due due={o.due_at} className="text-[12.5px]" />
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </div>
  );
}

const STAGE_KEY: Record<string, Key> = {
  open: "suppliers.stage.open",
  taken: "suppliers.stage.taken",
  in_progress: "suppliers.stage.in_progress",
  resolved: "suppliers.stage.resolved",
  closed: "suppliers.stage.closed",
  false_positive: "suppliers.stage.false_positive",
  exception: "suppliers.stage.exception",
};
const stageText = (t: T, s: string) => (STAGE_KEY[s] ? t(STAGE_KEY[s]) : s);

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5 border-t-2 border-rule pt-2">
      <dt className="label text-muted">{label}</dt>
      <dd className="m-0">{children}</dd>
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="contents">
      <dt className="border-b border-hair py-1.5 pr-3 text-muted">{label}</dt>
      <dd className="m-0 min-w-0 border-b border-hair py-1.5">{children}</dd>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Avvisi

export function FornitoreAvvisi() {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const list = useInfiniteQuery({
    queryKey: ["notifications", "supplier"],
    queryFn: ({ pageParam }) => collab.notifications(false, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next,
    refetchInterval: REFRESH,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["notifications"] });
  };
  const readAll = useMutation({ mutationFn: collab.markAllRead, onSuccess: refresh });
  const read = useMutation({ mutationFn: collab.markRead, onSuccess: refresh });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const open = (n: Notification) => {
    if (!n.read_at) read.mutate(n.id);
    void navigate({ to: "/supplier", search: n.element_key ? { app: n.element_key } : {} });
  };
  return (
    <div className="flex max-w-[900px] flex-col gap-4 px-4 pt-6 pb-12 md:px-7">
      <header className="flex flex-wrap items-end gap-3">
        <div className="flex flex-col gap-1">
          <h1 className="m-0 text-[34px] leading-[1.05] font-bold tracking-[-0.025em]">
            {t("suppliers.notices.title")}
          </h1>
          <span className="mt-2 block h-1 w-14 bg-mc" aria-hidden="true" />
        </div>
        {items.some((n) => !n.read_at) && (
          <button type="button" className="btn ml-auto" disabled={readAll.isPending} onClick={() => readAll.mutate()}>
            {t("suppliers.notices.readAll")}
          </button>
        )}
      </header>
      <p className="m-0 text-muted">{t("suppliers.notices.help")}</p>
      <ErrorNote error={list.error ?? readAll.error} />
      {list.isPending && <Loading />}
      {list.data && items.length === 0 && <p className="m-0 text-muted">{t("suppliers.notices.none")}</p>}
      <ul className="m-0 list-none border-t border-hair p-0">
        {items.map((n) => (
          <li key={n.id} className="border-b border-hair">
            <button
              type="button"
              className="flex w-full items-start gap-3 py-2.5 text-left text-fg hover:bg-sel/60"
              onClick={() => open(n)}
            >
              <span className={`mt-1.5 size-2 shrink-0 ${n.read_at ? "" : "bg-accent"}`} aria-hidden="true" />
              {!n.read_at && <span className="sr-only">{t("suppliers.notices.unreadSr")}</span>}
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className={n.read_at ? "text-muted" : ""}>
                  <Describe n={n} />
                </span>
                {n.title && <span className="text-[12.5px] break-words text-muted">{n.title}</span>}
              </span>
              <time dateTime={n.created_at} className="shrink-0 font-mono text-[11.5px] text-muted tabular">
                {fmtDateTime(n.created_at)}
              </time>
            </button>
          </li>
        ))}
      </ul>
      {list.hasNextPage && (
        <div>
          <button
            type="button"
            className="btn"
            disabled={list.isFetchingNextPage}
            onClick={() => void list.fetchNextPage()}
          >
            {t("suppliers.notices.more")}
          </button>
        </div>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Profilo

export function FornitoreProfilo() {
  const t = useT();
  const me = useMe().data;
  const tenantName = me?.tenants.find((x) => x.tenant_id === me.active_tenant?.tenant_id)?.name ?? "Regia";
  return (
    <div className="flex max-w-[880px] flex-col gap-10 px-4 pt-6 pb-12 md:px-7">
      <header className="flex flex-col gap-1">
        <h1 className="m-0 text-[34px] leading-[1.05] font-bold tracking-[-0.025em]">
          {me?.display_name ?? t("suppliers.profile.title")}
        </h1>
        <span className="mt-2 block h-1 w-14 bg-mc" aria-hidden="true" />
        <span className="mt-2 break-all text-muted">{me?.email}</span>
      </header>
      <p className="m-0 max-w-[70ch] text-muted">{t("suppliers.profile.mfa")}</p>
      <Suspense fallback={null}>
        <MfaSection />
        <LanguageSection tenantName={tenantName} />
      </Suspense>
    </div>
  );
}
