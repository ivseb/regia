// Cruscotto di portafoglio (demand.md §11, passo 13). Numeri grandi, regole
// sottili, un accento: ogni numero porta alla lista delle richieste con la query che lo
// riproduce. Filtri per unità, driver e periodo (nell'indirizzo, così si condivide);
// pannelli scelti e ordinati da ciascuno.
import { EmptyState } from "../../components/emptyState";
import { useDrivers } from "../../components/drivers";
import { Select } from "../../components/select";
import { useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { reportApi, type Dashboard as Dash, type DashFilter, type Num, type PanelPref } from "../../api/reportApi";
import { ConsumptionBar, money, pct } from "../../components/finance-ui";
import { Rag, RagMark } from "../demand/StatusReports";
import { useDropBadSearch } from "../../lib/badSearch";
import { reversedPeriod, withoutGone } from "./dashboardPeriod";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { fmtNumber } from "../../i18n/format";
import type { Params } from "../../i18n/core";
import { MyBudget } from "../budget/MyBudget";
import { OutOfThreshold } from "../indicators/OutOfThreshold";
import { DashboardTabs } from "../../components/DashboardTabs";
import { crumbs } from "../../lib/crumbs";
import { type UiModule } from "../../components/moduleIcon";
import { phaseTint } from "../../lib/tints";

export function Dashboard({ filter }: { filter: DashFilter }) {
  const t = useT();
  const navigate = useNavigate();
  const reversed = reversedPeriod(filter);
  const dash = useQuery({
    queryKey: ["dashboard", filter],
    queryFn: () => reportApi.dashboard(filter),
    placeholderData: (p) => p,
    enabled: !reversed,
  });
  const layout = useQuery({ queryKey: ["dashboard-layout"], queryFn: reportApi.layout });
  useDropBadSearch(dash.error, !!(filter.unit || filter.driver), () =>
    navigate({ to: "/dashboard", search: withoutGone(filter), replace: true }),
  );
  const [editing, setEditing] = useState(false);
  const setFilter = (f: DashFilter) => navigate({ to: "/dashboard", search: { ...filter, ...f } });
  const d = dash.data;
  // Nessuna richiesta e nessun filtro: i riquadri che le contano sarebbero tutti a zero. Restano i soldi e i progetti.
  const none = !!d && d.total.count === 0 && !(filter.unit || filter.driver || filter.from || filter.to);
  const speaks = (k: string) =>
    !none ||
    k === "budget" ||
    (k === "rag" && !!d && [d.rag.red, d.rag.amber, d.rag.green, d.rag.overdue].some((n) => n.count > 0)) ||
    (k === "reviews" && !!d && d.reviews_late_total.count > 0);
  const panels = (layout.data?.panels ?? []).filter((p) => p.visible && speaks(p.key));
  return (
    <>
      <PageHeader
        path={crumbs("demand", "dashboard")}
        title={t("work.dashboard.title")}
        actions={
          !none && (
            <button className="btn" aria-expanded={editing} onClick={() => setEditing((e) => !e)}>
              {editing ? t("work.dashboard.close") : t("work.dashboard.panels")}
            </button>
          )
        }
      />
      <DashboardTabs />
      <div className="flex flex-col gap-6 px-4 pt-5 pb-10 md:px-7">
        {!none && <Filters filter={filter} data={d} onChange={setFilter} />}
        {editing && layout.data && <PanelEditor panels={layout.data.panels} onDone={() => setEditing(false)} />}
        <ErrorNote error={dash.error ?? layout.error} />
        {!d && dash.isLoading && <p className="m-0 text-muted">{t("work.dashboard.calculating")}</p>}
        {d && (
          <>
            {reversed ? null : none ? (
              <EmptyState title={t("work.dashboard.noRequestsTitle")} text={t("work.dashboard.noRequestsText")} />
            ) : (
              <Headline d={d} />
            )}
            <MyBudget />
            <OutOfThreshold />
            <div className={`grid grid-cols-1 gap-x-10 gap-y-9 lg:grid-cols-2 ${dash.isFetching ? "opacity-70" : ""}`}>
              {(reversed ? [] : panels).map((p) => (
                <Panel key={p.key} k={p.key} d={d} />
              ))}
            </div>
            {!none && panels.length === 0 && <p className="m-0 text-muted">{t("work.dashboard.noPanels")}</p>}
            {!none && !reversed && (
              <p className="m-0 font-mono text-[11px] text-muted">
                <Trans
                  k="work.dashboard.asOf"
                  params={{ date: date(d.as_of) }}
                  slots={{ query: <span className="text-fg">{d.base_query}</span> }}
                />
              </p>
            )}
          </>
        )}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------

/** Numero che porta alla lista filtrata con la query corrispondente. */
function Count({
  n,
  size = "lg",
  tone,
  label,
}: {
  n: Num;
  size?: "xl" | "lg" | "md";
  tone?: "flag" | "danger";
  label?: string;
}) {
  const t = useT();
  const cls =
    size === "xl"
      ? "text-[44px] leading-none"
      : size === "lg"
        ? "text-[30px] leading-none"
        : "text-[17px] leading-tight";
  const color =
    n.count > 0 && tone === "flag" ? "text-flag" : n.count > 0 && tone === "danger" ? "text-danger" : "text-fg";
  return (
    <Link
      to="/requests"
      search={{ q: n.query }}
      title={t("work.dashboard.openList", { query: n.query })}
      aria-label={label ? t("work.dashboard.countAria", { label, count: fmtNumber(n.count) }) : undefined}
      className={`font-mono font-semibold tabular no-underline hover:text-accent hover:underline ${cls} ${color}`}
    >
      {fmtNumber(n.count)}
    </Link>
  );
}

function Stat({
  label,
  n,
  note,
  tone,
  size = "lg",
}: {
  label: string;
  n: Num;
  note?: ReactNode;
  tone?: "flag" | "danger";
  size?: "xl" | "lg";
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <span className="label text-muted">{label}</span>
      <Count n={n} size={size} tone={tone} label={label} />
      {note && <span className="text-[12px] text-muted">{note}</span>}
    </div>
  );
}

// Un numero della sintesi: niente riquadro né colore del modulo, solo una linea sottile a sinistra (nuovo aspetto).
function Kpi({
  label,
  n,
  tone,
  note,
}: {
  module: UiModule;
  label: string;
  n: Num;
  tone?: "flag" | "danger";
  note?: ReactNode;
  i: number;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5 border-l border-hair pl-3">
      <span className="text-[12.5px] text-muted">{label}</span>
      <Count n={n} size="xl" tone={tone} label={label} />
      {note && <span className="text-[12px] text-muted">{note}</span>}
    </div>
  );
}

function Headline({ d }: { d: Dash }) {
  const t = useT();
  return (
    <section
      aria-label={t("work.dashboard.summary")}
      className="grid grid-cols-1 gap-3 min-[480px]:grid-cols-2 md:grid-cols-4"
    >
      <Kpi i={0} module="demand" label={t("work.dashboard.inScope")} n={d.total} />
      <Kpi i={1} module="demand" label={t("work.dashboard.open")} n={d.open} />
      <Kpi i={2} module="grc" label={t("work.dashboard.lateDeadline")} n={d.late_deadline} tone="flag" />
      <Kpi
        i={3}
        module="work"
        label={t("work.dashboard.reportsLate")}
        n={d.rag.overdue}
        tone="danger"
        note={t("work.dashboard.reportsLateNote")}
      />
    </section>
  );
}

function Filters({ filter, data, onChange }: { filter: DashFilter; data?: Dash; onChange: (f: DashFilter) => void }) {
  const t = useT();
  const drivers = useDrivers();
  const any = !!(filter.unit || filter.driver || filter.from || filter.to);
  const reversed = reversedPeriod(filter);
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      aria-label={t("work.dashboard.filters")}
      onSubmit={(e) => e.preventDefault()}
    >
      <label className="flex min-w-[150px] flex-col gap-1">
        <span className="label text-muted">{t("work.dashboard.unit")}</span>
        <Select
          className="field py-1.5"
          value={filter.unit ?? ""}
          onChange={(e) => onChange({ unit: e.target.value || undefined })}
        >
          <option value="">{t("work.dashboard.all")}</option>
          {(data?.units ?? []).map((u) => (
            <option key={u.key} value={u.label}>
              {u.label}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex min-w-[150px] flex-col gap-1">
        <span className="label text-muted">{t("work.dashboard.driver")}</span>
        <Select
          className="field py-1.5"
          value={filter.driver ?? ""}
          onChange={(e) => onChange({ driver: e.target.value || undefined })}
        >
          <option value="">{t("work.dashboard.allMasc")}</option>
          {drivers.active.map(({ key: k, name: v }) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("work.dashboard.openedFrom")}</span>
        <input
          type="date"
          className="field py-1.5"
          value={filter.from ?? ""}
          max={filter.to}
          aria-invalid={reversed || undefined}
          onChange={(e) => onChange({ from: e.target.value || undefined })}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("work.dashboard.openedTo")}</span>
        <input
          type="date"
          className="field py-1.5"
          value={filter.to ?? ""}
          min={filter.from}
          aria-invalid={reversed || undefined}
          onChange={(e) => onChange({ to: e.target.value || undefined })}
        />
      </label>
      {any && (
        <button
          type="button"
          className="btn"
          onClick={() => onChange({ unit: undefined, driver: undefined, from: undefined, to: undefined })}
        >
          {t("work.dashboard.reset")}
        </button>
      )}
      {reversed && (
        <p role="alert" className="m-0 w-full text-[12.5px] text-danger">
          {t("work.dashboard.reversed")}
        </p>
      )}
    </form>
  );
}

// ---------------------------------------------------------------------
// Pannelli

function Panel({ k, d }: { k: string; d: Dash }) {
  const drivers = useDrivers();
  const t = useT();
  switch (k) {
    case "phases":
      return <PhasesPanel d={d} />;
    case "late":
      return (
        <Section title={t("work.dashboard.lateRequests")}>
          <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
            <Stat
              label={t("work.dashboard.lateDesired")}
              n={d.late_desired}
              tone="danger"
              note={t("work.dashboard.lateDesiredNote")}
            />
            <Stat
              label={t("work.dashboard.lateDeadline")}
              n={d.late_deadline}
              tone="flag"
              note={t("work.dashboard.lateDeadlineNote")}
            />
            <Stat
              label={t("work.dashboard.deadlineSoon")}
              n={d.deadline_soon}
              tone="flag"
              note={t("work.dashboard.deadlineSoonNote")}
            />
          </div>
        </Section>
      );
    case "regulatory":
      return (
        <Section
          title={t("work.dashboard.regulatory")}
          aside={
            <span className="border border-flag px-1 text-[10.5px] font-semibold text-flag">
              {t("work.dashboard.mandatoryTag")}
            </span>
          }
        >
          <div className="flex flex-wrap gap-x-10 gap-y-5">
            <Stat label={t("work.dashboard.mandatoryOpen")} n={d.mandatory} tone="flag" />
            {d.regulatory.map((r) => (
              <div key={r.label} className="flex flex-col gap-1.5">
                <span className="self-start border border-flag px-1 text-[11px] font-semibold text-flag">
                  {r.label}
                </span>
                <span className="flex items-baseline gap-1">
                  <Count n={r} tone="flag" label={r.label} />
                  {r.more && <span className="font-mono text-muted">+</span>}
                </span>
              </div>
            ))}
          </div>
          {d.regulatory.length === 0 && (
            <p className="m-0 text-[12.5px] text-muted">{t("work.dashboard.noIndicators")}</p>
          )}
        </Section>
      );
    case "budget":
      return <BudgetPanel d={d} />;
    case "rag":
      return <RagPanel d={d} />;
    case "reviews":
      return (
        <Section
          title={t("work.dashboard.reviewsLate")}
          aside={
            <Count n={d.reviews_late_total} size="md" tone="danger" label={t("work.dashboard.reviewsLateShort")} />
          }
        >
          <Note>{t("work.dashboard.reviewsNote")}</Note>
          {d.reviews_late.length === 0 ? (
            <p className="m-0 text-[12.5px] text-muted">{t("work.dashboard.reviewsNone")}</p>
          ) : (
            <Bars
              items={d.reviews_late.map((r) => ({ key: r.team, label: r.team, n: r }))}
              tone="danger"
              module="grc"
            />
          )}
        </Section>
      );
    case "load":
      return <LoadPanel d={d} />;
    case "driver":
      return (
        <Section title={t("work.dashboard.byDriver")}>
          <Bars
            items={d.by_driver.map((s) => ({ key: s.key, label: s.key ? drivers.name(s.key) : s.label, n: s }))}
            module="arch"
          />
        </Section>
      );
    case "units":
      return (
        <Section title={t("work.dashboard.byUnit")}>
          <Bars items={d.by_unit.map((s) => ({ key: s.key || "-", label: s.label, n: s }))} module="platform" />
        </Section>
      );
  }
  return null;
}

function Section({
  title,
  aside,
  children,
  wide,
}: {
  title: string;
  aside?: ReactNode;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <section className={`flex min-w-0 flex-col gap-3 ${wide ? "lg:col-span-2" : ""}`} aria-label={title}>
      <SectionTitle aside={aside}>{title}</SectionTitle>
      {children}
    </section>
  );
}

function Note({ children }: { children: ReactNode }) {
  return <p className="m-0 text-[12px] text-muted">{children}</p>;
}

/** Barre orizzontali sottili con il numero cliccabile a destra. */
function Bars({
  items,
  tone,
  module = "demand",
}: {
  items: { key: string; label: string; n: Num }[];
  tone?: "danger";
  module?: UiModule;
}) {
  const t = useT();
  const max = Math.max(1, ...items.map((i) => i.n.count));
  if (items.length === 0) return <p className="m-0 text-[12.5px] text-muted">{t("work.dashboard.nothing")}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((i) => (
        <li
          key={i.key}
          className="grid grid-cols-[minmax(0,40%)_minmax(0,1fr)_48px] items-center gap-3 border-b border-hair py-1.5"
        >
          <span className="min-w-0 break-words" title={i.label}>
            {i.label}
          </span>
          <span className={`m-${module} h-3 bg-[color-mix(in_srgb,var(--mc)_22%,transparent)]`}>
            <span
              className={`cresce block h-full ${tone === "danger" ? "bg-danger" : "bg-mc"}`}
              style={{ width: `${(100 * i.n.count) / max}%` }}
            />
          </span>
          <span className="text-right">
            <Count n={i.n} size="md" label={i.label} />
          </span>
        </li>
      ))}
    </ul>
  );
}

function days(v: number | null, t: (key: "work.dashboard.daysAbbr", params?: Params) => string): string {
  return v == null
    ? "—"
    : t("work.dashboard.daysAbbr", { value: fmtNumber(v, { maximumFractionDigits: v < 10 ? 1 : 0 }) });
}

function PhasesPanel({ d }: { d: Dash }) {
  const t = useT();
  const main = d.phases.filter((p) => !p.off_path);
  const off = d.phases.filter((p) => p.off_path);
  const slowest = d.phases.filter((p) => p.p90 != null && p.stays >= 3).sort((a, b) => b.p90! - a.p90!)[0];
  const max = Math.max(1, ...d.phases.map((p) => p.count));
  const row = (p: Dash["phases"][number], i?: number, idx = -1) => (
    <tr key={p.name} className="border-b border-hair">
      <td className="py-1.5 pr-3">
        {i != null && (
          <span className="mr-1.5 font-mono text-[11px] text-muted tabular">{String(i + 1).padStart(2, "0")}</span>
        )}
        <span className={`chip-fase m-${phaseTint(p.name, idx, p.category)} ${p.off_path ? "text-muted" : ""}`}>
          {p.name}
        </span>
      </td>
      <td className="w-[38%] py-1.5 pr-3">
        <span
          className={`m-${phaseTint(p.name, idx, p.category)} block h-4 bg-[color-mix(in_srgb,var(--mc)_22%,transparent)]`}
        >
          <span
            className="cresce block h-full bg-mc"
            style={{ width: `${(100 * p.count) / max}%`, animationDelay: `${(i ?? 0) * 50}ms` }}
          />
        </span>
      </td>
      <td className="py-1.5 pr-3 text-right">
        <Count n={p} size="md" label={p.name} />
      </td>
      <td
        className="py-1.5 pr-3 text-right font-mono tabular"
        title={p.stays ? t("work.dashboard.stays", { count: p.stays }) : t("work.dashboard.noStays")}
      >
        {days(p.avg_days, t)}
      </td>
      <td className="hidden py-1.5 text-right font-mono text-muted tabular sm:table-cell">{days(p.wait_days, t)}</td>
    </tr>
  );
  return (
    <Section title={t("work.dashboard.byPhase")} wide>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[460px] border-collapse text-[13px]">
          <thead>
            <tr className="border-b-2 border-rule text-left">
              <th className="label py-1.5 pr-3">{t("work.dashboard.phase")}</th>
              <th className="label py-1.5 pr-3">
                <span className="sr-only">{t("work.dashboard.bar")}</span>
              </th>
              <th className="label py-1.5 pr-3 text-right">{t("work.dashboard.requests")}</th>
              <th className="label py-1.5 pr-3 text-right" title={t("work.dashboard.crossingTip")}>
                {t("work.dashboard.crossing")}
              </th>
              <th
                className="label hidden whitespace-nowrap py-1.5 text-right sm:table-cell"
                title={t("work.dashboard.inPhaseSinceTip")}
              >
                {t("work.dashboard.inPhaseSince")}
              </th>
            </tr>
          </thead>
          <tbody>
            {main.map((p, i) => row(p, i, i))}
            {off.map((p) => row(p))}
          </tbody>
        </table>
      </div>
      <details className="my-2 rounded-md border border-hair px-3 py-2 text-sm">
        <summary className="cursor-pointer font-semibold text-accent">
          {slowest
            ? `${t("todo.focus.bottleneck")} · ${slowest.name} · ${days(slowest.p90, t)}`
            : t("todo.focus.repeat") + " · " + t("todo.focus.slow")}
        </summary>
        <p className="text-muted">{t("todo.focus.help")}</p>
        <div className="overflow-auto">
          <table className="w-full text-right tabular">
            <thead>
              <tr>
                <th className="text-left">{t("work.dashboard.phase")}</th>
                <th>{t("todo.focus.median")}</th>
                <th>P90</th>
                <th>{t("todo.focus.repeat")}</th>
              </tr>
            </thead>
            <tbody>
              {d.phases
                .filter((p) => p.stays)
                .map((p) => (
                  <tr key={p.name} className="border-t border-hair">
                    <td className="py-2 text-left">
                      {p.name} · {p.stays}
                    </td>
                    <td>{days(p.median, t)}</td>
                    <td>{days(p.p90, t)}</td>
                    <td>{p.reentries}</td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      </details>
      <Note>{t("work.dashboard.phaseNote")}</Note>
    </Section>
  );
}

function BudgetPanel({ d }: { d: Dash }) {
  const t = useT();
  const f = d.finance;
  const cur = f.currency;
  const link = (q: string, v: ReactNode, label: string) => (
    <Link
      to="/requests"
      search={{ q }}
      title={t("work.dashboard.openList", { query: q })}
      className="font-mono text-[24px] leading-none whitespace-nowrap font-semibold tabular text-fg no-underline hover:text-accent hover:underline"
    >
      {/* Il nome accessibile include l'importo visibile (prima c'era solo l'etichetta). */}
      <span className="sr-only">{label}: </span>
      {v}
      <span className="sr-only">{t("work.dashboard.openListSr")}</span>
    </Link>
  );
  // Il riquadro parte dal primo budget approvato o dalla prima spesa: prima sarebbero solo zeri.
  if (f.with_budget === 0 && f.actual_cents === 0 && f.committed_cents === 0) return null;
  return (
    <Section
      title={t("work.dashboard.budgetCosts")}
      aside={
        f.can_see_details ? (
          <Link to="/finance" className="text-[12px] text-accent underline">
            {t("work.dashboard.finance")}
          </Link>
        ) : undefined
      }
    >
      <div className="grid grid-cols-2 gap-5 sm:grid-cols-3">
        <div className="flex flex-col gap-1.5">
          <span className="label text-muted">{t("work.dashboard.approvedBudget")}</span>
          {link(f.budget_query, money(f.approved_cents, cur), t("work.dashboard.approvedBudget"))}
          <span className="text-[12px] text-muted">{t("work.dashboard.withBudget", { count: f.with_budget })}</span>
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="label text-muted">{t("work.dashboard.actual")}</span>
          {link(f.cost_query, money(f.actual_cents, cur), t("work.dashboard.actual"))}
          <span className="text-[12px] text-muted">
            {f.consumption_pct != null ? t("work.dashboard.ofBudget", { pct: pct(f.consumption_pct) }) : "—"}
          </span>
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="label text-muted">{t("work.dashboard.committed")}</span>
          {link(f.cost_query, money(f.committed_cents, cur), t("work.dashboard.committed"))}
          <span className="text-[12px] text-muted">{t("work.dashboard.ordersContracts")}</span>
        </div>
      </div>
      {f.approved_cents > 0 && (
        <ConsumptionBar
          actual={f.actual_cents}
          committed={f.committed_cents}
          budget={f.approved_cents}
          thresholds={[]}
        />
      )}
      {f.can_see_details ? (
        <>
          {f.by_request && f.by_request.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[420px] border-collapse text-[12.5px]">
                <thead>
                  <tr className="border-b-2 border-rule text-left">
                    <th className="label py-1.5 pr-3">{t("work.dashboard.request")}</th>
                    <th className="label py-1.5 pr-3 text-right">{t("work.dashboard.budget")}</th>
                    <th className="label py-1.5 pr-3 text-right">{t("work.dashboard.actual")}</th>
                    <th className="label py-1.5 text-right">{t("work.dashboard.consumption")}</th>
                  </tr>
                </thead>
                <tbody>
                  {f.by_request.map((r) => (
                    <tr key={r.key} className="border-b border-hair">
                      <td className="py-1.5 pr-3 break-words">
                        <Link
                          to="/e/$key"
                          params={{ key: r.key }}
                          className="font-mono text-accent no-underline hover:underline"
                        >
                          {r.key}
                        </Link>{" "}
                        {r.title}
                      </td>
                      <td className="py-1.5 pr-3 text-right font-mono tabular">{money(r.approved_cents, cur)}</td>
                      <td className="py-1.5 pr-3 text-right font-mono tabular">{money(r.actual_cents, cur)}</td>
                      <td
                        className={`py-1.5 text-right font-mono tabular ${r.consumption_pct != null && r.consumption_pct > 100 ? "text-danger" : ""}`}
                      >
                        {pct(r.consumption_pct)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {f.by_category && f.by_category.length > 0 && (
            <p className="m-0 text-[12px] text-muted">
              {t("work.dashboard.byCategory", {
                list: f.by_category.map((c) => `${c.category} ${money(c.actual_cents, cur)}`).join(" · "),
              })}
            </p>
          )}
        </>
      ) : (
        <Note>{t("work.dashboard.detailRestricted")}</Note>
      )}
    </Section>
  );
}

function RagPanel({ d }: { d: Dash }) {
  const t = useT();
  const r = d.rag;
  return (
    <Section title={t("work.dashboard.ragLatest")}>
      {[r.red, r.amber, r.green, r.overdue].some((n) => n.count > 0) && (
        <div className="flex flex-wrap gap-x-8 gap-y-4">
          {(
            [
              ["red", r.red],
              ["amber", r.amber],
              ["green", r.green],
            ] as const
          ).map(([k, n]) => (
            <div key={k} className="flex flex-col gap-1.5">
              <span className="label text-muted">
                <Rag value={k} />
              </span>
              <Count n={n} label={t("work.dashboard.ragLight", { color: k })} />
            </div>
          ))}
          <div className="flex flex-col gap-1.5">
            <span className="label text-muted">{t("work.dashboard.reportsLate")}</span>
            <Count n={r.overdue} tone="danger" label={t("work.dashboard.reportsLate")} />
          </div>
        </div>
      )}
      {r.items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {r.items.slice(0, 10).map((it) => (
            <li
              key={it.key}
              className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 border-b border-hair py-1.5 text-[12.5px]"
            >
              <span className="min-w-0 break-words">
                <Link
                  to="/e/$key"
                  params={{ key: it.key }}
                  search={{ tab: "status" }}
                  className="font-mono text-accent no-underline hover:underline"
                >
                  {it.key}
                </Link>{" "}
                {it.title}
                {it.overdue && <span className="font-semibold text-danger">{t("work.dashboard.reportLate")}</span>}
              </span>
              <span className="flex items-center gap-1.5">
                {(["schedule", "cost", "scope", "risk"] as const).map((k) => (
                  <span key={k} className="hidden sm:inline-flex" title={k}>
                    <RagMark value={it[k]} size={8} />
                  </span>
                ))}
                <Rag value={it.overall} label={false} />
                <span className="font-mono text-[11px] text-muted tabular">{date(it.period_end)}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
      {r.items.length === 0 && <Note>{t("work.dashboard.noReports")}</Note>}
    </Section>
  );
}

/** Carico dei team: per settimana, colonne sottili; oltre la capacità in --danger. */
function LoadPanel({ d }: { d: Dash }) {
  const tr = useT();
  return (
    <Section
      title={tr("work.dashboard.teamLoad")}
      aside={
        <span className="font-mono text-[11px] text-muted">
          {date(d.load_from)} – {date(d.load_to)}
        </span>
      }
    >
      <Note>{tr("work.dashboard.teamLoadNote")}</Note>
      {d.team_load.length === 0 ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("work.dashboard.noTeams")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {d.team_load.map((t) => (
            <li
              key={t.team}
              className="grid grid-cols-[minmax(0,1fr)_auto_52px] items-center gap-3 border-b border-hair py-1.5"
            >
              <Link
                to="/requests"
                search={{ q: t.query }}
                className="min-w-0 break-words text-fg no-underline hover:text-accent hover:underline"
                title={tr("work.dashboard.openImpacts", { query: t.query })}
              >
                {t.team}
              </Link>
              <svg
                width={8 * 9}
                height={22}
                role="img"
                aria-label={tr("work.dashboard.weekLoad", { list: t.weeks.map((w) => `${w}%`).join(", ") })}
              >
                <line
                  x1={0}
                  x2={8 * 9}
                  y1={22 - 22 / 1.5}
                  y2={22 - 22 / 1.5}
                  className="stroke-rule"
                  strokeWidth={1}
                  strokeDasharray="2 2"
                />
                {t.weeks.map((w, i) => {
                  const h = Math.max(1, (Math.min(w, 150) / 150) * 22);
                  return (
                    <rect
                      key={i}
                      x={i * 9}
                      y={22 - h}
                      width={7}
                      height={h}
                      className={w > 100 ? "fill-danger" : "fill-m-work"}
                    />
                  );
                })}
              </svg>
              <span
                className={`text-right font-mono tabular ${t.peak_pct > 100 ? "font-semibold text-danger" : ""}`}
                title={tr("work.dashboard.weeklyPeak")}
              >
                {pct(t.peak_pct)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Section>
  );
}

// ---------------------------------------------------------------------
// Scelta e ordine dei pannelli (salvati per persona)

function PanelEditor({ panels, onDone }: { panels: PanelPref[]; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [list, setList] = useState(panels);
  useEffect(() => setList(panels), [panels]);
  const save = useMutation({
    mutationFn: () => reportApi.saveLayout(list),
    onSuccess: (r) => {
      qc.setQueryData(["dashboard-layout"], r);
      onDone();
    },
  });
  const move = (i: number, by: number) => {
    const j = i + by;
    if (j < 0 || j >= list.length) return;
    const next = [...list];
    [next[i], next[j]] = [next[j], next[i]];
    setList(next);
  };
  return (
    <section
      className="flex max-w-xl flex-col gap-2 border-l-2 border-accent pl-4"
      aria-label={t("work.dashboard.editorLabel")}
    >
      <SectionTitle>{t("work.dashboard.panels")}</SectionTitle>
      <ol className="m-0 flex list-none flex-col p-0">
        {list.map((p, i) => (
          <li key={p.key} className="flex items-center gap-2 border-b border-hair py-1.5">
            <label className="flex flex-1 items-center gap-2">
              <input
                type="checkbox"
                className="size-4 accent-[var(--accent)]"
                checked={p.visible}
                onChange={(e) => setList(list.map((x) => (x.key === p.key ? { ...x, visible: e.target.checked } : x)))}
              />
              <span className={p.visible ? "" : "text-muted"}>{p.label}</span>
            </label>
            <button
              className="btn px-2 py-0.5"
              aria-label={t("work.dashboard.moveUp", { label: p.label })}
              disabled={i === 0}
              onClick={() => move(i, -1)}
            >
              ↑
            </button>
            <button
              className="btn px-2 py-0.5"
              aria-label={t("work.dashboard.moveDown", { label: p.label })}
              disabled={i === list.length - 1}
              onClick={() => move(i, 1)}
            >
              ↓
            </button>
          </li>
        ))}
      </ol>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>
          {t("work.dashboard.save")}
        </button>
        <button className="btn" onClick={onDone}>
          {t("work.dashboard.cancel")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </section>
  );
}
