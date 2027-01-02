// Governance → Rischi e incidenti (piano, passo 20): cruscotto con heatmap, registro dei rischi,
// fornitori ICT con il registro delle informazioni, incidenti con le notifiche normative,
// configurazione. Ogni sezione è una scheda nella query (?tab=…).
import { EntitySelect, Select } from "../../components/select";
import { Suspense, lazy, useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import type { RisksSearch } from "../../router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { reads, type ModuleRead } from "../../lib/reads";
import { useRegulations } from "../../lib/regulations";
import { ErrorNote, SectionTitle, date, Loading, useSingleSubmission } from "../../components/ui";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import {
  riskApi,
  SUBSTITUTABILITY,
  TREATMENTS,
  type Cell,
  type Contract,
  type Dashboard,
  type IncidentItem,
  type Notification,
  type Provider,
  type RiskFilter,
  type RiskItem,
} from "../../api/riskApi";
import {
  Countdown,
  Heatmap,
  ScoreBadge,
  dateTime,
  fromLocalInput,
  toLocalInput,
  hasPerm,
  type HeatArrow,
} from "../../components/riskUi";
import { useAddressText } from "../../lib/useAddressText";
import { matrixOf, risksInCell, risksShown } from "./matrixRisks";
import { useTypeNames } from "../../api/typesApi";
import { tr, type Key } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { crumbs } from "../../lib/crumbs";
import { EmptyState } from "../../components/emptyState";
import { GrcTabs, subTabActive, subTabClass } from "../../components/portfolio-ui";
import { CreateAssistant } from "../ai/CreateAssistant";
import { ServiceNowProposals } from "../devsecops/ServiceNowRecords";
import { servicenowApi, type SNProposal } from "../../api/servicenowApi";
import { roleKeys, rolesApi } from "../../api/rolesApi";
import { WhoCanDoIt } from "../../components/WhoCanDoIt";

const RiskConfig = lazy(() => import("../riskConfig/RiskConfig"));
const EntitiesTab = lazy(() => import("./RiskEntities"));

export type RiskTab = "dashboard" | "risks" | "providers" | "entities" | "incidents" | "settings";
export const RISK_TABS: RiskTab[] = ["dashboard", "risks", "providers", "entities", "incidents", "settings"];

/** La lettura che serve per ogni scheda (reads.ts); le altre si aprono a chiunque arrivi alla pagina. */
const TAB_READ: Partial<Record<RiskTab, { perm: ModuleRead; name: Key }>> = {
  providers: { perm: "provider.read", name: "reads.perm.provider" },
  entities: { perm: "provider.read", name: "reads.perm.provider" },
};

export function RisksPage({ tab: asked }: { tab: RiskTab }) {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const norme = useRegulations();
  // Il cruscotto è di chi legge almeno un registro: agli altri la pagina si apre sui loro rischi.
  const dashboard = reads(perms, "risk.read") || reads(perms, "incident.read") || reads(perms, "provider.read");
  const tab: RiskTab = asked === "dashboard" && !dashboard ? "risks" : asked;
  const denied = TAB_READ[tab] && !reads(perms, TAB_READ[tab]!.perm) ? TAB_READ[tab] : undefined;
  const all: { id: RiskTab; label: string }[] = [
    { id: "dashboard", label: tr("governance.risks.cruscotto") },
    { id: "risks", label: tr("governance.risks.rischi") },
    { id: "providers", label: tr("governance.risks.fornitori_ict") },
    { id: "entities", label: tr("entities.tab") },
    { id: "incidents", label: tr("governance.risks.incidenti") },
    { id: "settings", label: tr("governance.risks.configurazione") },
  ];
  // Il registro delle entità è DORA: senza la norma la scheda si nasconde (resta raggiungibile se aperta).
  const tabs = all
    .filter((x) => x.id !== "entities" || norme.dora || !norme.ready || tab === "entities")
    .filter((x) => (x.id !== "dashboard" || dashboard) && (!TAB_READ[x.id] || reads(perms, TAB_READ[x.id]!.perm)));
  return (
    <>
      <PageHeader path={crumbs("governance", "risksIncidents")} title={tr("governance.risks.risks_and_incidents")} />
      <GrcTabs
        sub={
          <div role="tablist" aria-label={tr("governance.risks.sezione")} className="flex shrink-0 items-end gap-x-5">
            {tabs.map((t) => (
              <Link
                key={t.id}
                role="tab"
                aria-selected={tab === t.id}
                to="/risks"
                search={{ tab: t.id === "dashboard" || (!dashboard && t.id === "risks") ? undefined : t.id }}
                activeOptions={subTabActive}
                className={subTabClass(tab === t.id)}
              >
                {t.label}
              </Link>
            ))}
          </div>
        }
      />
      <div className="flex min-w-0 flex-col gap-8 px-4 py-6 md:px-7">
        {denied && <p className="m-0 max-w-3xl text-muted">{tr("reads.tab.denied", { perm: tr(denied.name) })}</p>}
        {tab === "dashboard" && <DashboardTab />}
        {tab === "risks" && (
          <RisksTab
            canCreate={hasPerm(perms, "risk.admin") || hasPerm(perms, "element.write") || hasPerm(perms, "risk.report")}
            admin={hasPerm(perms, "risk.admin")}
          />
        )}
        {tab === "providers" && !denied && <ProvidersTab canEdit={hasPerm(perms, "risk.admin")} />}
        {tab === "entities" && !denied && (
          <Suspense fallback={<Loading className="text-muted" />}>
            <EntitiesTab />
          </Suspense>
        )}
        {tab === "incidents" && (
          <IncidentsTab
            canReport={
              hasPerm(perms, "element.write") || hasPerm(perms, "incident.manage") || hasPerm(perms, "risk.report")
            }
            manage={hasPerm(perms, "incident.manage")}
          />
        )}
        {tab === "settings" && (
          <Suspense fallback={<Loading className="text-muted" />}>
            <RiskConfig />
          </Suspense>
        )}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// Cruscotto

function DashboardTab() {
  const dash = useQuery({ queryKey: ["risk", "dashboard"], queryFn: riskApi.dashboard });
  const [mode, setMode] = useState<"residual" | "inherent">("residual");
  const [cell, setCell] = useState<Cell | null>(null);
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const reg = useQuery({
    queryKey: ["risk", "register", { stage: "open" }],
    queryFn: () => riskApi.risks({ stage: "open" }),
    enabled: reads(perms, "risk.read"),
  });
  const d = dash.data;
  // Ogni riquadro con la lettura del suo modulo: quelli che non si leggono non ci sono.
  const sees = d?.sees ?? { risks: true, incidents: true, providers: true };
  if (dash.error) return <ErrorNote error={dash.error} />;
  if (!d) return <Loading className="text-muted" />;
  // Rischi della cella scelta (secondo la vista inerente o residua) e frecce inerente → residuo.
  const inCell = cell && d.heatmap ? risksInCell(reg.data?.items ?? [], d.heatmap.matrix, mode, cell) : [];
  const shown = risksShown(d.heatmap?.[mode] ?? []);
  const outside = d.heatmap ? d.open_risks - shown : 0;
  const arrows: HeatArrow[] = inCell
    .filter(
      (r) =>
        r.inherent &&
        r.residual &&
        (r.inherent.likelihood !== r.residual.likelihood || r.inherent.impact !== r.residual.impact),
    )
    .map((r) => ({
      key: r.key,
      from: { l: r.inherent!.likelihood, i: r.inherent!.impact },
      to: { l: r.residual!.likelihood, i: r.residual!.impact },
    }));
  // Per chi governa il rischio sapere che non c'è niente di aperto è un'informazione: sta tutta in una riga.
  const quiet = [
    sees.risks && d.over_threshold.length === 0 && tr("governance.risks.no_risk_open_beyond_the"),
    sees.incidents && d.open_incidents.length === 0 && tr("governance.risks.no_open_incident"),
    sees.providers && d.critical_providers.length === 0 && tr("governance.risks.no_critical_supplier"),
  ].filter(Boolean);
  return (
    <>
      {d.can.report_risk && (
        <div>
          <Link to="/risks" search={{ tab: "risks", report: true }} className="btn btn-primary no-underline">
            {tr("risks.page.report")}
          </Link>
        </div>
      )}
      {/* Una matrice senza rischi è una griglia vuota: compare dal primo rischio aperto. */}
      {sees.risks && (d.open_risks > 0 || d.overdue.length > 0) && (
        <div className="grid min-w-0 grid-cols-1 gap-8 lg:grid-cols-[minmax(0,460px)_minmax(0,1fr)]">
          <section className="flex min-w-0 flex-col gap-3" aria-label={tr("governance.risks.heatmap")}>
            <SectionTitle
              aside={
                <span role="group" aria-label={tr("governance.risks.rischio")} className="flex gap-3 text-[12.5px]">
                  {(["residual", "inherent"] as const).map((m) => (
                    <button
                      key={m}
                      aria-pressed={mode === m}
                      className={mode === m ? "font-semibold text-fg underline" : "text-muted hover:text-fg"}
                      onClick={() => {
                        setMode(m);
                        setCell(null);
                      }}
                    >
                      {m === "residual" ? tr("governance.risks.residuo") : tr("governance.risks.inerente")}
                    </button>
                  ))}
                </span>
              }
            >
              {tr("governance.risks.heatmap_open_risks", { count: d.heatmap ? shown : d.open_risks })}
            </SectionTitle>
            {d.heatmap ? (
              <Heatmap
                matrix={d.heatmap.matrix}
                cells={mode === "residual" ? d.heatmap.residual : d.heatmap.inherent}
                selected={cell ? { l: cell.likelihood, i: cell.impact } : null}
                onSelect={setCell}
                label={
                  mode === "residual"
                    ? tr("governance.requirements.residual_risk")
                    : tr("governance.riskdetail.inherent_risk")
                }
                arrows={arrows}
              />
            ) : (
              <p className="m-0 text-muted">{tr("governance.risks.no_matrix_configured")}</p>
            )}
            {outside > 0 && (
              <p className="m-0 text-[12.5px] text-muted">
                {tr("governance.risks.outside_heatmap", { count: outside })}{" "}
                <Link to="/risks" search={{ tab: "risks" }} className="text-accent underline">
                  {tr("governance.risks.open_register")}
                </Link>
              </p>
            )}
            {cell && (
              <div
                className="flex flex-col gap-1"
                aria-label={tr("governance.risks.cell_risks", {
                  likelihood: cell.likelihood,
                  impact: cell.impact,
                })}
              >
                <p className="m-0 text-[12.5px] text-muted">
                  <span className="label mr-2">
                    {cell.likelihood} × {cell.impact}
                  </span>
                  {tr("governance.risks.n_risks", { count: cell.count })} {tr("governance.risks.in_view")}{" "}
                  {mode === "residual" ? tr("governance.risks.residua") : tr("governance.risks.inerente")}
                  {arrows.length > 0 ? tr("governance.risks.arrows_go_from_inherent") : "."}
                </p>
                {inCell.length > 0 ? (
                  <ul className="m-0 flex list-none flex-col p-0">
                    {inCell.map((r) => (
                      <li
                        key={r.key}
                        className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13px]"
                      >
                        <Link
                          to="/e/$key"
                          params={{ key: r.key }}
                          className="w-16 shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
                        >
                          {r.key}
                        </Link>
                        <span className="min-w-[11rem] flex-1">{r.title}</span>
                        <span
                          className="inline-flex items-center gap-1.5 text-[12px]"
                          aria-label={tr("governance.risks.inherent_to_residual")}
                        >
                          <ScoreBadge score={r.inherent} compact />
                          <span aria-hidden="true">→</span>
                          <ScoreBadge score={r.residual} compact />
                        </span>
                        <span className="text-[12px] text-muted">{r.phase}</span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="m-0 text-[13px]">
                    {cell.keys.map((k, i) => (
                      <span key={k}>
                        {i > 0 && ", "}
                        <Link
                          to="/e/$key"
                          params={{ key: k }}
                          className="font-mono text-accent no-underline hover:underline"
                        >
                          {k}
                        </Link>
                      </span>
                    ))}
                  </p>
                )}
              </div>
            )}
          </section>
          {(d.over_threshold.length > 0 || d.overdue.length > 0) && (
            <section className="flex min-w-0 flex-col gap-3" aria-label={tr("governance.risks.risks_over_threshold")}>
              {d.over_threshold.length > 0 && (
                <>
                  <SectionTitle
                    aside={
                      <Link to="/risks" search={{ tab: "risks", over: true }} className="text-[12px] text-accent">
                        {tr("governance.risks.registro")}
                      </Link>
                    }
                  >
                    {tr("governance.risks.over_attention_threshold")}
                  </SectionTitle>
                  <p className="m-0 text-muted">
                    {tr("testing.qa.riskBases", {
                      verified: d.over_threshold.filter((r) => r.residual).length,
                      pending: d.over_threshold.filter((r) => !r.residual).length,
                    })}
                  </p>
                  <RiskRows items={d.over_threshold} />
                </>
              )}
              {d.overdue.length > 0 && (
                <>
                  <SectionTitle>{tr("governance.risks.reviews_and_treatments_overdue")}</SectionTitle>
                  <RiskRows items={d.overdue} />
                </>
              )}
            </section>
          )}
        </div>
      )}
      <div className="grid min-w-0 grid-cols-1 gap-8 lg:grid-cols-2">
        {sees.incidents && (d.open_incidents.length > 0 || d.open_notifications.length > 0) && (
          <section className="flex min-w-0 flex-col gap-3" aria-label={tr("governance.risks.open_incidents")}>
            <SectionTitle
              aside={
                <Link to="/risks" search={{ tab: "incidents" }} className="text-[12px] text-accent">
                  {tr("governance.risks.tutti")}
                </Link>
              }
            >
              {tr("governance.risks.open_incidents_notifications_expiring")}
            </SectionTitle>
            <OpenNotifications items={d.open_notifications} />
            {d.open_incidents.length > 0 && <IncidentRows items={d.open_incidents} />}
          </section>
        )}
        {sees.providers && (d.critical_providers.length > 0 || d.expiring_contracts.length > 0) && (
          <section className="flex min-w-0 flex-col gap-3" aria-label={tr("governance.risks.critical_suppliers")}>
            <SectionTitle
              aside={
                <Link to="/risks" search={{ tab: "providers" }} className="text-[12px] text-accent">
                  {tr("governance.risks.fornitori", { count: d.providers })}
                </Link>
              }
            >
              {tr("governance.risks.critical_suppliers_and_contracts_in")}
            </SectionTitle>
            {d.critical_providers.length > 0 && <ProviderRows items={d.critical_providers} />}
            {d.expiring_contracts.length > 0 && (
              <ExpiringContracts items={d.expiring_contracts} settings={d.settings} />
            )}
          </section>
        )}
      </div>
      {quiet.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="rischi-niente-di-aperto">
          {quiet.join(" ")}
        </p>
      )}
    </>
  );
}

function RiskRows({ items }: { items: RiskItem[] }) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((r) => (
        <li
          key={r.id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13px]"
        >
          <Link
            to="/e/$key"
            params={{ key: r.key }}
            className="w-16 shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
          >
            {r.key}
          </Link>
          <span className="min-w-[11rem] flex-1">{r.title}</span>
          <ScoreBadge score={r.residual ?? r.inherent} />
          <span className="text-[12px] text-muted">{r.phase}</span>
          {r.overdue && <span className="text-[12px] font-semibold text-danger">{tr("governance.risks.scaduto")}</span>}
        </li>
      ))}
    </ul>
  );
}

function OpenNotifications({ items }: { items: Notification[] }) {
  if (items.length === 0) return null;
  return (
    <ul
      className="m-0 flex list-none flex-col border-l-2 border-flag p-0 pl-3"
      aria-label={tr("governance.risks.regulatory_notifications_to_send")}
    >
      {items.slice(0, 8).map((n) => (
        <li key={n.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 py-1 text-[13px]">
          <Link
            to="/e/$key"
            params={{ key: n.incident_key }}
            className="font-mono text-[12px] text-accent no-underline hover:underline"
          >
            {n.incident_key}
          </Link>
          <span className="min-w-[11rem] flex-1">
            <span className="font-semibold text-flag">{n.scheme_name.split(" · ")[0]}</span> · {n.stage_name}
          </span>
          <Countdown due={n.due_at} />
        </li>
      ))}
    </ul>
  );
}

function IncidentRows({ items, empty = "" }: { items: IncidentItem[]; empty?: string }) {
  if (items.length === 0) return <p className="m-0 text-[12.5px] text-muted">{empty}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((x) => (
        <li
          key={x.id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13px]"
        >
          <Link
            to="/e/$key"
            params={{ key: x.key }}
            className="w-16 shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
          >
            {x.key}
          </Link>
          <span className="min-w-[11rem] flex-1">
            {x.title}
            {x.impacted.length > 0 && <span className="text-muted"> · {x.impacted.join(", ")}</span>}
          </span>
          {x.major && (
            <span
              className="border border-flag px-1 text-[10.5px] font-semibold text-flag"
              title={x.outcomes.join(", ")}
            >
              {x.outcomes.map((o) => o.split(" · ")[0]).join(" · ")}
            </span>
          )}
          <span className="text-[12px] text-muted">{x.phase}</span>
          {x.resolved_at && x.phase_category !== "done" && x.phase_category !== "cancelled" && (
            <span
              className="border border-rule px-1 text-[10.5px] font-semibold"
              title={tr("governance.risks.resolved_on_but_still_in", { date: date(x.resolved_at), phase: x.phase })}
            >
              {tr("governance.risks.resolved_to_close")}
            </span>
          )}
          <span className="text-[12px] text-muted tabular">{dateTime(x.detected_at)}</span>
        </li>
      ))}
    </ul>
  );
}

function ProviderRows({ items }: { items: Provider[] }) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((p) => (
        <li
          key={p.id}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13px]"
        >
          <Link
            to="/e/$key"
            params={{ key: p.key }}
            className="w-16 shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
          >
            {p.key}
          </Link>
          <span className="min-w-[11rem] flex-1">
            <span className="font-medium">{p.name}</span>
            {p.critical && <span className="text-muted"> · {p.critical_reason}</span>}
          </span>
          {p.next_contract_end && (
            <span className="text-[12px] text-muted tabular">
              {tr("governance.risks.fine", { date: date(p.next_contract_end) })}
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

function ExpiringContracts({ items, settings }: { items: Contract[]; settings: Dashboard["settings"] }) {
  return (
    <div className="flex flex-col gap-1">
      <h4 className="label m-0 mt-2 text-muted">
        {tr("governance.risks.expiring_contracts_notice_of", {
          contract_notice_days: settings.contract_notice_days,
        })}
      </h4>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((c) => (
          <li
            key={c.id}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13px]"
          >
            <span className="font-mono text-[12px]">{c.reference}</span>
            <Link
              to="/e/$key"
              params={{ key: c.provider_key }}
              className="min-w-0 flex-1 text-fg no-underline hover:underline"
            >
              {c.provider}
            </Link>
            <span className={`text-[12.5px] font-semibold tabular ${c.expired ? "text-danger" : "text-flag"}`}>
              {c.expired
                ? tr("governance.risks.expired_on", { date: date(c.end_date) })
                : tr("governance.risks.expires_on_d", { date: date(c.end_date), days_to_end: c.days_to_end ?? "" })}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

// ---------------------------------------------------------------------
// Registro dei rischi

// Chi crea elementi segnala un rischio, come un incidente: titolare,
// residuo e trattamento li decide poi il risk manager (admin).
/** I filtri dei registri nell'indirizzo della pagina (router.tsx, RisksSearch): «indietro» li ritrova. */
function useRisksSearch() {
  const s = useSearch({ strict: false }) as RisksSearch;
  const navigate = useNavigate();
  const set = (p: Partial<RisksSearch>) => void navigate({ to: "/risks", search: { ...s, ...p }, replace: true });
  return [s, set] as const;
}

function RisksTab({ canCreate, admin }: { canCreate: boolean; admin: boolean }) {
  const tn = useTypeNames();
  const [s, setSearch] = useRisksSearch();
  // Il testo della ricerca anche in pagina: si scrive senza aspettare l'indirizzo.
  const [q, setQ] = useState(s.q ?? "");
  // Senza «stage» nell'indirizzo valgono i rischi aperti; «all» toglie il filtro.
  const f: RiskFilter = {
    q: s.q,
    stage: s.stage === undefined ? "open" : s.stage === "all" ? undefined : s.stage,
    level: s.level,
    treatment: s.treatment,
    category: s.category,
    over_threshold: s.over,
  };
  const reg = useQuery({ queryKey: ["risk", "register", f], queryFn: () => riskApi.risks(f) });
  const [creating, setCreating] = useState(!!s.report);
  const set = (k: keyof RiskFilter, v: string | boolean) => {
    if (k === "stage") setSearch({ stage: v === "" ? "all" : v === "open" ? undefined : String(v) });
    else if (k === "over_threshold") setSearch({ over: v ? true : undefined });
    else setSearch({ [k]: v || undefined });
  };
  const r = reg.data;
  const narrowed = !!(
    f.q ||
    f.level ||
    f.treatment ||
    f.category ||
    f.over_threshold ||
    (f.stage && f.stage !== "open")
  );
  // Registro senza rischi aperti: resta solo la fase, che può mostrare quelli chiusi.
  const nothing = !!r && r.items.length === 0 && !narrowed;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("governance.risks.ict_risk_register")}</p>
      {/* Chi non valuta né tratta i rischi legge chi lo fa e a chi chiedere il ruolo. */}
      {!admin && <WhoCanDoIt perm="risk.admin" what={tr("whoDoesWhat.what.risk")} />}
      <div className="flex flex-wrap items-end gap-3">
        {!nothing && (
          <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
            <span className="label">{tr("governance.risks.cerca")}</span>
            <input
              className="field"
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                set("q", e.target.value);
              }}
              placeholder={tr("governance.risks.application_key_title")}
            />
          </label>
        )}
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{tr("governance.risks.fase")}</span>
          <Select className="field" value={f.stage ?? ""} onChange={(e) => set("stage", e.target.value)}>
            <option value="">{tr("governance.risks.tutte")}</option>
            <option value="open">{tr("governance.risks.open")}</option>
            {r?.phases.map((p) => (
              <option key={p}>{p}</option>
            ))}
          </Select>
        </label>
        {!nothing && (
          <>
            <label className="flex w-36 flex-col gap-1">
              <span className="label">{tr("governance.risks.livello")}</span>
              <Select className="field" value={f.level ?? ""} onChange={(e) => set("level", e.target.value)}>
                <option value="">{tr("governance.risks.tutti")}</option>
                {r?.bands.map((b) => (
                  <option key={b.key} value={b.key}>
                    {b.name}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex w-36 flex-col gap-1">
              <span className="label">{tr("governance.riskdetail.trattamento")}</span>
              <Select className="field" value={f.treatment ?? ""} onChange={(e) => set("treatment", e.target.value)}>
                <option value="">{tr("governance.risks.tutti")}</option>
                {Object.keys(TREATMENTS).map((t) => (
                  <option key={t} value={t}>
                    {TREATMENTS[t]}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex w-40 flex-col gap-1">
              <span className="label">{tr("governance.requirements.categoria")}</span>
              <Select className="field" value={f.category ?? ""} onChange={(e) => set("category", e.target.value)}>
                <option value="">{tr("governance.risks.tutte")}</option>
                {r?.categories.map((c) => (
                  <option key={c}>{c}</option>
                ))}
              </Select>
            </label>
            <label className="flex items-center gap-2 pb-2 text-[13px]">
              <input
                type="checkbox"
                checked={!!f.over_threshold}
                onChange={(e) => set("over_threshold", e.target.checked)}
              />
              {tr("governance.risks.over_threshold")}
            </label>
          </>
        )}
        <span className="ml-auto flex gap-2">
          {!r?.partial && !nothing && (
            <a className="btn no-underline" href={riskApi.risksCSV(f)} download>
              {tr("governance.requirements.export_csv")}
            </a>
          )}
          {canCreate && (
            <button className="btn btn-primary" onClick={() => setCreating((v) => !v)}>
              {admin ? tn.create("risk", tr("governance.risks.rischio")) : tr("risks.page.report")}
            </button>
          )}
        </span>
      </div>
      {creating && <NewRisk admin={admin} forKey={s.element} onDone={() => setCreating(false)} />}
      <ErrorNote error={reg.error} />
      {r?.partial && (
        <p className="m-0 max-w-3xl text-[13px] text-muted" data-testid="rischi-parziale">
          {tr("reads.risks.partial")}
        </p>
      )}
      {r &&
        r.items.length === 0 &&
        (narrowed ? (
          <p className="text-muted">{tr("governance.risks.no_risk_with_these_filters")}</p>
        ) : (
          <EmptyState
            title={tr("work.vuoti.rischi.titolo")}
            text={tr("work.vuoti.rischi.testo")}
            action={
              canCreate ? (
                <button className="btn btn-primary" onClick={() => setCreating(true)}>
                  {tr("work.vuoti.rischi.azione")}
                </button>
              ) : undefined
            }
          />
        ))}
      {r && r.items.length > 0 && (
        <div className="min-w-0 overflow-x-auto">
          <table className="tab-schede ux-catalog w-full lg:min-w-[720px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b-2 border-rule text-left">
                <th className="label py-1.5 pr-3">{tr("governance.compliance.chiave")}</th>
                <th className="label px-3 py-1.5">{tr("governance.risks.rischio")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.inerente")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.residuo")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.trattamento")}</th>
                <th className="label px-3 py-1.5">{tr("governance.risks.fase")}</th>
                <th className="label py-1.5 pl-3">{tr("governance.riskdetail.holder")}</th>
              </tr>
            </thead>
            <tbody>
              {r.items.map((it) => (
                <tr key={it.id} className="border-b border-hair align-baseline">
                  <td data-l={tr("governance.compliance.chiave")} className="py-1.5 pr-3 font-mono text-[12px]">
                    <Link to="/e/$key" params={{ key: it.key }} className="text-accent no-underline hover:underline">
                      {it.key}
                    </Link>
                  </td>
                  <td data-l={tr("governance.risks.rischio")} className="px-3 py-1.5">
                    <span className="font-medium">{it.title}</span>
                    <span className="block text-[12px] text-muted">
                      {[it.category, it.targets.join(", ")].filter(Boolean).join(" · ")}
                      {it.controls > 0 && tr("governance.risks.controlli", { controls: it.controls })}
                    </span>
                  </td>
                  <td data-l={tr("governance.riskdetail.inerente")} className="px-3 py-1.5">
                    <ScoreBadge score={it.inherent} matrix={matrixOf(r, it)} compact />
                  </td>
                  <td data-l={tr("governance.riskdetail.residuo")} className="px-3 py-1.5">
                    {it.residual ? (
                      <ScoreBadge score={it.residual} matrix={matrixOf(r, it)} />
                    ) : (
                      <span className="text-muted">{tr("testing.qa.resPending")}</span>
                    )}
                  </td>
                  <td data-l={tr("governance.riskdetail.trattamento")} className="px-3 py-1.5">
                    {it.treatment_name || "—"}
                    {it.treatment_due && it.treatment !== "accept" && (
                      <span
                        className={`block text-[12px] tabular ${it.overdue ? "font-semibold text-danger" : "text-muted"}`}
                      >
                        {tr("governance.riskdetail.within_2", { date: date(it.treatment_due) })}
                      </span>
                    )}
                    {it.acceptance !== "none" && (
                      <span className="block text-[12px] text-muted">
                        {tr("governance.risks.accettazione", { acceptance: it.acceptance_name })}
                      </span>
                    )}
                  </td>
                  <td data-l={tr("governance.risks.fase")} className="px-3 py-1.5 text-muted">
                    {it.phase}
                  </td>
                  <td data-l={tr("governance.riskdetail.holder")} className="py-1.5 pl-3">
                    {it.owner ?? <span className="text-muted">—</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

/**
 * Conferma della segnalazione di un rischio: chi lo prende in carico, cioè chi ha il ruolo del
 * comitato rischi sul rischio (la regola del processo lo assegna alla creazione) e il titolare, se c'è.
 */
function RiskReported({ refKey, onAgain, onClose }: { refKey: string; onAgain: () => void; onClose: () => void }) {
  const roles = useQuery({ queryKey: roleKeys.of(refKey), queryFn: () => rolesApi.roles(refKey), retry: false });
  const slots = (roles.data?.roles ?? []).filter(
    (s) => (s.key === "risk_committee" || s.key === "risk_owner") && s.holders.length > 0,
  );
  const who = slots.map((s) => `${s.name} (${s.holders.map((h) => h.name).join(", ")})`).join(", ");
  return (
    <div
      role="status"
      className="flex flex-col gap-2 border-l-2 border-ok pl-4 text-[13px]"
      data-testid="rischio-segnalato"
    >
      <p className="m-0 font-semibold">{tr("risks.report.fatto", { key: refKey })}</p>
      {!roles.isPending && (
        <p className="m-0">{who ? tr("risks.report.chi", { who }) : tr("risks.report.chiRiskManager")}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Link to="/e/$key" params={{ key: refKey }} className="btn btn-primary no-underline">
          {tr("risks.report.open", { key: refKey })}
        </Link>
        <button type="button" className="btn" onClick={onAgain}>
          {tr("risks.report.altro")}
        </button>
        <button type="button" className="btn btn-quiet" onClick={onClose}>
          {tr("risks.report.close")}
        </button>
      </div>
    </div>
  );
}

function NewRisk({ onDone, admin, forKey }: { onDone: () => void; admin: boolean; forKey?: string }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const cfg = useQuery({ queryKey: ["risk", "config"], queryFn: riskApi.config });
  const [title, setTitle] = useState("");
  const [desc, setDesc] = useState("");
  const [category, setCategory] = useState("");
  const [matrix, setMatrix] = useState("");
  const [l, setL] = useState(0);
  const [i, setI] = useState(0);
  const [owner, setOwner] = useState("");
  const [app, setApp] = useState("");
  // Chiave del rischio appena segnalato da chi non lo amministra: al posto del modulo, la conferma.
  const [reported, setReported] = useState("");
  const unit = useOwnerUnit();
  const m = cfg.data?.matrices.find((x) => x.key === matrix) ?? cfg.data?.matrices[0];
  const create = useSingleSubmission({
    mutationFn: () =>
      riskApi.createRisk({
        title,
        description: desc,
        category,
        matrix: m?.key,
        ...(l && i ? { inherent_likelihood: l, inherent_impact: i } : {}),
        owner_id: admin ? owner || undefined : undefined,
        unit_id: unit.unitId,
        targets: [app, forKey].filter((x): x is string => !!x).length
          ? [app, forKey].filter((x): x is string => !!x)
          : undefined,
      }),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["risk"] });
      // Chi segnala non valuta: resta qui con la conferma e chi lo
      // prende in carico. Chi amministra i rischi va al modulo di valutazione del rischio nuovo.
      if (!admin) {
        setReported(r.key);
        return;
      }
      onDone();
      navigate({ to: "/e/$key", params: { key: r.key }, search: { tab: "details" } });
    },
  });
  if (reported)
    return (
      <RiskReported
        refKey={reported}
        onAgain={() => {
          setReported("");
          setTitle("");
          setDesc("");
          setCategory("");
          setL(0);
          setI(0);
          setApp("");
        }}
        onClose={onDone}
      />
    );
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[2_1_320px] flex-col gap-1">
          <span className="label">{tr("governance.risks.rischio")}</span>
          <input
            className="field"
            required
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={tr("governance.risks.ex_supplier_unavailability_of")}
          />
        </label>
        <label className="flex min-w-0 flex-[1_1_180px] flex-col gap-1">
          <span className="label">{tr("governance.requirements.categoria")}</span>
          <input
            className="field"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
            placeholder={tr("governance.risks.ex_third_parties")}
          />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.risks.descrizione")}</span>
        <textarea
          className="field min-h-16"
          value={desc}
          onChange={(e) => setDesc(e.target.value)}
          placeholder={tr("governance.risks.cause_event_consequence")}
        />
      </label>
      <div className="flex flex-wrap gap-3">
        {(cfg.data?.matrices.length ?? 0) > 1 && (
          <label className="flex w-44 flex-col gap-1">
            <span className="label">{tr("governance.risks.matrice")}</span>
            <Select className="field" value={m?.key ?? ""} onChange={(e) => setMatrix(e.target.value)}>
              {cfg.data?.matrices.map((x) => (
                <option key={x.key} value={x.key}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.inherent_likelihood")}</span>
          <Select className="field" value={l} onChange={(e) => setL(Number(e.target.value))}>
            <option value={0}>{tr("governance.riskdetail.to_assess")}</option>
            {m?.likelihood.map((x) => (
              <option key={x.value} value={x.value}>
                {x.value} · {x.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.inherent_impact")}</span>
          <Select className="field" value={i} onChange={(e) => setI(Number(e.target.value))}>
            <option value={0}>{tr("governance.riskdetail.to_assess")}</option>
            {m?.impact.map((x) => (
              <option key={x.value} value={x.value}>
                {x.value} · {x.name}
              </option>
            ))}
          </Select>
        </label>
        {admin && (
          <label className="flex w-48 flex-col gap-1">
            <span className="label">{tr("governance.riskdetail.holder")}</span>
            <EntitySelect kind="member" noneLabel="—" className="field" value={owner} onChange={(v) => setOwner(v)} />
          </label>
        )}
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("governance.risks.exposed_application")}</span>
          <EntitySelect kind="application" noneLabel="—" className="field" value={app} onChange={(v) => setApp(v)} />
        </label>
      </div>
      <OwnerUnitField unit={unit} restricted className="max-w-[640px]" />
      {forKey && (
        <p className="m-0 text-[13px]" data-testid="rischio-per">
          {tr("projects.manageables.risk.per", { key: forKey })}
        </p>
      )}
      {!admin && <p className="m-0 text-[12.5px] text-muted">{tr("risks.page.nota")}</p>}
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={create.isPending}>
          {admin ? tr("governance.risks.create_the_risk") : tr("risks.page.send")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error} />
      {/* Con l'AI accesa: rischi simili già nel registro e probabilità e impatto inerenti
          proposti fra i valori della matrice, da accettare uno per uno. */}
      <CreateAssistant
        type="risk"
        title={title}
        description={desc}
        fields={[
          {
            key: "likelihood",
            name: tr("governance.riskdetail.inherent_likelihood"),
            options: (m?.likelihood ?? []).map((x) => ({ value: String(x.value), label: `${x.value} · ${x.name}` })),
          },
          {
            key: "impact",
            name: tr("governance.riskdetail.inherent_impact"),
            options: (m?.impact ?? []).map((x) => ({ value: String(x.value), label: `${x.value} · ${x.name}` })),
          },
        ]}
        onAccept={(f) => {
          const n = Number(f.value);
          if (f.key === "likelihood" && n > 0) setL(n);
          if (f.key === "impact" && n > 0) setI(n);
        }}
      />
    </form>
  );
}

// ---------------------------------------------------------------------
// Fornitori ICT e registro delle informazioni

function ProvidersTab({ canEdit }: { canEdit: boolean }) {
  const norme = useRegulations();
  const [s, setQuery] = useRisksSearch();
  const search = s.search ?? "";
  const critical = !!s.critical;
  const [text, setText] = useAddressText(search, (v) => setQuery({ search: v || undefined }));
  const provs = useQuery({
    queryKey: ["risk", "providers", search, critical],
    queryFn: () => riskApi.providers(search, critical),
  });
  const contracts = useQuery({ queryKey: ["risk", "contracts", "expiring"], queryFn: () => riskApi.contracts(true) });
  const [creating, setCreating] = useState(false);
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">
        <Trans
          k="governance.risks.ict_service_suppliers_with"
          slots={{ critical: <span className="font-semibold">{tr("governance.risks.critico")}</span> }}
        />
      </p>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("governance.risks.cerca")}</span>
          <input
            className="field"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={tr("governance.risks.name_company_name_or_lei")}
          />
        </label>
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input
            type="checkbox"
            checked={critical}
            onChange={(e) => setQuery({ critical: e.target.checked || undefined })}
          />
          {tr("governance.risks.only_critical")}
        </label>
        {canEdit && (
          <button className="btn btn-primary ml-auto" onClick={() => setCreating((v) => !v)}>
            {tr("governance.risks.nuovo_fornitore")}
          </button>
        )}
      </div>
      {creating && <NewProvider onDone={() => setCreating(false)} />}
      <ErrorNote error={provs.error} />
      {provs.data && (
        <div className="min-w-0 overflow-x-auto">
          <table className="w-full min-w-[680px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b-2 border-rule text-left">
                <th className="label py-1.5 pr-3">{tr("governance.compliance.chiave")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.fornitore")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.paese")}</th>
                <th className="label px-3 py-1.5">{tr("governance.compliance.applicazioni")}</th>
                <th className="label px-3 py-1.5">{tr("governance.riskdetail.contratti")}</th>
                <th className="label py-1.5 pl-3">{tr("governance.riskdetail.criticita")}</th>
              </tr>
            </thead>
            <tbody>
              {provs.data.items.length === 0 && (
                <tr>
                  <td colSpan={6} className="py-3 text-muted">
                    {tr(search || critical ? "scale.empty" : "governance.risks.no_supplier")}
                  </td>
                </tr>
              )}
              {provs.data.items.map((p) => (
                <tr key={p.id} className="border-b border-hair align-baseline">
                  <td className="py-1.5 pr-3 font-mono text-[12px]">
                    <Link to="/e/$key" params={{ key: p.key }} className="text-accent no-underline hover:underline">
                      {p.key}
                    </Link>
                  </td>
                  <td className="px-3 py-1.5">
                    <span className="font-medium">{p.name}</span>
                    <span className="block text-[12px] text-muted">
                      {[
                        p.legal_name !== p.name ? p.legal_name : "",
                        p.lei ? `LEI ${p.lei}` : "",
                        p.is_intragroup ? tr("governance.riskdetail.intragruppo") : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </td>
                  <td className="px-3 py-1.5 font-mono text-[12px]">{p.country ?? "—"}</td>
                  <td className="px-3 py-1.5">{p.applications.join(", ") || <span className="text-muted">—</span>}</td>
                  <td className="px-3 py-1.5 tabular">
                    {p.contracts}
                    {p.next_contract_end && (
                      <span className="block text-[12px] text-muted">
                        {tr("governance.risks.fine", { date: date(p.next_contract_end) })}
                      </span>
                    )}
                  </td>
                  <td className="py-1.5 pl-3">
                    {p.critical ? (
                      <span
                        title={p.critical_reason}
                        className="border border-flag px-1 text-[10.5px] font-semibold text-flag"
                      >
                        {norme.dora ? tr("governance.risks.critical_dora") : tr("risks.norme.criticalShort")}
                      </span>
                    ) : (
                      <span className="text-muted">{tr("governance.risks.not_critical")}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <section className="flex flex-col gap-2">
        <SectionTitle>{tr("governance.risks.expiring_contracts")}</SectionTitle>
        {contracts.data && contracts.data.items.length === 0 && (
          <p className="m-0 text-[12.5px] text-muted">{tr("governance.risks.no_contract_expiring")}</p>
        )}
        {contracts.data?.items.map((c) => (
          <p key={c.id} className="m-0 flex flex-wrap gap-x-3 border-b border-hair py-1.5 text-[13px]">
            <span className="font-mono text-[12px]">{c.reference}</span>
            <Link to="/e/$key" params={{ key: c.provider_key }} className="flex-1 text-fg no-underline hover:underline">
              {c.provider}
            </Link>
            <span className={`font-semibold tabular ${c.expired ? "text-danger" : "text-flag"}`}>
              {c.expired ? tr("governance.risks.scaduto") : tr("governance.risks.expires")}{" "}
              {tr("governance.risks.il", { date: date(c.end_date) })}
            </span>
          </p>
        ))}
      </section>
      {(norme.dora || !norme.ready) && <RegisterExport />}
    </>
  );
}

function RegisterExport() {
  const cfg = useQuery({ queryKey: ["risk", "config"], queryFn: riskApi.config });
  const [picked, setPicked] = useState<string[] | null>(null);
  const [grain, setGrain] = useState("contract");
  const [open, setOpen] = useState(false);
  const configured = cfg.data?.settings.register_columns.map((c) => c.key) ?? [];
  const cols = picked ?? configured;
  const groups = useMemo(() => {
    const m = new Map<string, { key: string; label: string }[]>();
    for (const c of cfg.data?.column_catalog ?? []) m.set(c.group, [...(m.get(c.group) ?? []), c]);
    return [...m.entries()];
  }, [cfg.data]);
  const toggle = (k: string) => setPicked(cols.includes(k) ? cols.filter((x) => x !== k) : [...cols, k]);
  const same = cols.length === configured.length && cols.every((c, i) => c === configured[i]);
  return (
    <section className="flex flex-col gap-2" aria-label={tr("governance.risks.information_register")}>
      <SectionTitle
        aside={
          <button className="text-[12px] text-accent underline" onClick={() => setOpen((v) => !v)}>
            {open ? tr("governance.risks.close_columns") : tr("governance.risks.choose_columns")}
          </button>
        }
      >
        {tr("governance.risks.information_register")}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{tr("governance.risks.csv_export_inspired_by")}</p>
      {open && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {groups.map(([g, items]) => (
            <fieldset key={g} className="m-0 flex flex-col gap-1 border-0 p-0">
              <legend className="label mb-1">{g}</legend>
              {items.map((c) => (
                <label key={c.key} className="flex items-baseline gap-2 text-[13px]">
                  <input type="checkbox" checked={cols.includes(c.key)} onChange={() => toggle(c.key)} />
                  {c.label}
                </label>
              ))}
            </fieldset>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex w-48 flex-col gap-1">
          <span className="label">{tr("governance.risks.one_line_per")}</span>
          <Select className="field" value={grain} onChange={(e) => setGrain(e.target.value)}>
            <option value="contract">{tr("governance.risks.contratto")}</option>
            <option value="provider">{tr("governance.risks.fornitore")}</option>
            <option value="entity">{tr("entities.grain.entity")}</option>
            <option value="entity_contract">{tr("entities.grain.entity_contract")}</option>
          </Select>
        </label>
        <a className="btn btn-primary no-underline" href={riskApi.registerCSV(same ? [] : cols, grain)} download>
          {tr("governance.risks.export_log_columns", { length: cols.length })}
        </a>
      </div>
    </section>
  );
}

function NewProvider({ onDone }: { onDone: () => void }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const apps = useQuery({ queryKey: ["applications"], queryFn: () => api.applications() });
  const [f, setF] = useState({
    name: "",
    legal_name: "",
    lei: "",
    country: "IT",
    provider_type: "",
    substitutability: "",
    app: "",
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((x) => ({ ...x, [k]: e.target.value }));
  const create = useSingleSubmission({
    mutationFn: () =>
      riskApi.createProvider({
        name: f.name,
        legal_name: f.legal_name || undefined,
        lei: f.lei || undefined,
        country: f.country || undefined,
        provider_type: f.provider_type || undefined,
        substitutability: f.substitutability || undefined,
        applications: f.app ? [f.app] : undefined,
      }),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["risk"] });
      onDone();
      navigate({ to: "/e/$key", params: { key: p.key } });
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("governance.compliance.nome")}</span>
          <input className="field" required value={f.name} onChange={set("name")} />
        </label>
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.company_name")}</span>
          <input className="field" value={f.legal_name} onChange={set("legal_name")} />
        </label>
        <label className="flex w-56 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.lei_code")}</span>
          <input className="field font-mono" value={f.lei} onChange={set("lei")} maxLength={20} />
        </label>
        <label className="flex w-20 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.paese")}</span>
          <input className="field font-mono uppercase" value={f.country} onChange={set("country")} maxLength={2} />
        </label>
      </div>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("governance.compliance.tipo")}</span>
          <input
            className="field"
            value={f.provider_type}
            onChange={set("provider_type")}
            placeholder={tr("governance.risks.ex_cloud_services")}
          />
        </label>
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.sostituibilita")}</span>
          <Select className="field" value={f.substitutability} onChange={set("substitutability")}>
            <option value="">—</option>
            {Object.keys(SUBSTITUTABILITY).map((s) => (
              <option key={s} value={s}>
                {SUBSTITUTABILITY[s]}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("governance.risks.served_application")}</span>
          <Select className="field" value={f.app} onChange={set("app")}>
            <option value="">—</option>
            {apps.data?.items.map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
                {x.supports_critical_function ? tr("governance.risks.funzione_critica") : ""}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={create.isPending}>
          {tr("governance.risks.create_the_supplier")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error} />
    </form>
  );
}

// ---------------------------------------------------------------------
// Incidenti

function IncidentsTab({ canReport, manage }: { canReport: boolean; manage: boolean }) {
  const [s, setQuery] = useRisksSearch();
  const open = !s.all;
  const major = !!s.severe;
  const search = s.search ?? "";
  const [text, setText] = useAddressText(search, (v) => setQuery({ search: v || undefined }));
  const setOpen = (v: boolean) => setQuery({ all: v ? undefined : true });
  const setMajor = (v: boolean) => setQuery({ severe: v || undefined });
  const list = useQuery({
    queryKey: ["risk", "incidents", open, major, search],
    queryFn: () => riskApi.incidents({ open, severe: major, q: search }),
  });
  const notices = useQuery({ queryKey: ["risk", "dashboard"], queryFn: riskApi.dashboard });
  const [creating, setCreating] = useState(false);
  // Una proposta da ServiceNow apre il modulo già compilato; la conferma passa da promote.
  const [proposal, setProposal] = useState<SNProposal | null>(null);
  const close = () => {
    setCreating(false);
    setProposal(null);
  };
  // Nessun incidente aperto: resta solo il filtro che può mostrare quelli chiusi.
  const nothing = !!list.data && list.data.items.length === 0 && !search && !major;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">
        <Trans
          k="governance.risks.every_incident_is_classified_with"
          slots={{ orange: <span className="font-semibold text-flag">{tr("governance.risks.orange")}</span> }}
        />
      </p>
      {!manage && <WhoCanDoIt perm="incident.manage" what={tr("whoDoesWhat.what.incident")} />}
      {notices.data && <OpenNotifications items={notices.data.open_notifications} />}
      <div className="flex flex-wrap items-end gap-3">
        {!nothing && (
          <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
            <span className="label">{tr("governance.risks.cerca")}</span>
            <input className="field" value={text} onChange={(e) => setText(e.target.value)} />
          </label>
        )}
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input type="checkbox" checked={open} onChange={(e) => setOpen(e.target.checked)} />
          {tr("governance.risks.only_open")}
        </label>
        {!nothing && (
          <label className="flex items-center gap-2 pb-2 text-[13px]">
            <input type="checkbox" checked={major} onChange={(e) => setMajor(e.target.checked)} />
            {tr("governance.risks.only_severe_or_significant")}
          </label>
        )}
        {canReport && (
          <button
            className="btn btn-primary ml-auto"
            onClick={() => {
              setProposal(null);
              setCreating((v) => !v);
            }}
          >
            {tr("governance.risks.report_an_incident")}
          </button>
        )}
      </div>
      {(creating || proposal) && (
        <NewIncident key={proposal?.source.id ?? "nuovo"} proposal={proposal} onDone={close} />
      )}
      {canReport && (
        <ServiceNowProposals
          onCreate={(p) => {
            setCreating(false);
            setProposal(p);
            window.scrollTo({ top: 0, behavior: "smooth" });
          }}
        />
      )}
      <ErrorNote error={list.error} />
      {list.data?.partial && (
        <p className="m-0 max-w-3xl text-[13px] text-muted" data-testid="incidenti-parziale">
          {tr("reads.incidents.partial")}
        </p>
      )}
      {list.data?.more && (
        <p role="status" className="m-0 text-[12.5px] text-muted">
          {tr("governance.risks.incidents_cut", { count: list.data.items.length })}
        </p>
      )}
      {list.data && (
        <IncidentRows
          items={list.data.items}
          empty={tr(
            search || major
              ? "scale.empty"
              : open
                ? "governance.risks.no_open_incident"
                : "governance.risks.no_incident",
          )}
        />
      )}
    </>
  );
}

function NewIncident({ onDone, proposal }: { onDone: () => void; proposal?: SNProposal | null }) {
  const norme = useRegulations();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const apps = useQuery({ queryKey: ["applications"], queryFn: () => api.applications() });
  const [title, setTitle] = useState(proposal?.title ?? "");
  const [desc, setDesc] = useState(proposal?.description ?? "");
  const [detected, setDetected] = useState(() => toLocalInput(proposal?.detected_at ?? new Date().toISOString()));
  const [picked, setPicked] = useState<string[]>(proposal?.impacted ?? []);
  const unit = useOwnerUnit();
  const create = useSingleSubmission({
    mutationFn: () => {
      const body = {
        title,
        description: desc,
        detected_at: fromLocalInput(detected),
        impacted: picked,
        unit_id: unit.unitId,
      };
      // Da una proposta di ServiceNow: crea l'incidente di Regia e lo collega al record.
      return proposal
        ? servicenowApi.promote(
            proposal.source.id,
            proposal.resolved_at ? { ...body, resolved_at: proposal.resolved_at } : body,
          )
        : riskApi.createIncident(body);
    },
    onSuccess: (x) => {
      qc.invalidateQueries({ queryKey: ["risk"] });
      if (proposal) qc.invalidateQueries({ queryKey: ["sn-incidents"] });
      onDone();
      navigate({ to: "/e/$key", params: { key: x.key } });
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      {proposal && (
        <div className="flex flex-col gap-1 text-[13px]">
          <span>
            <Trans
              k="servicenow.prop.fromSN"
              slots={{
                number: proposal.source.url ? (
                  <a className="font-mono" href={proposal.source.url} target="_blank" rel="noreferrer">
                    {proposal.source.number}
                  </a>
                ) : (
                  <span className="font-mono">{proposal.source.number}</span>
                ),
              }}
            />
          </span>
          <span className="text-muted">{tr("servicenow.prop.classifyAfter")}</span>
        </div>
      )}
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[2_1_320px] flex-col gap-1">
          <span className="label">{tr("governance.risks.what_happens")}</span>
          <input
            className="field"
            required
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={tr("governance.risks.ex_online_payments_unavailable")}
          />
        </label>
        <label className="flex w-56 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.detected_on")}</span>
          <input
            className="field"
            type="datetime-local"
            required
            value={detected}
            onChange={(e) => setDetected(e.target.value)}
          />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.risks.descrizione")}</span>
        <textarea className="field min-h-16" value={desc} onChange={(e) => setDesc(e.target.value)} />
      </label>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label mb-1">{tr("governance.risks.impacted_applications")}</legend>
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          {apps.data?.items.map((a) => (
            <label key={a.id} className="flex items-baseline gap-1.5 text-[13px]">
              <input
                type="checkbox"
                checked={picked.includes(a.id)}
                onChange={() => setPicked((p) => (p.includes(a.id) ? p.filter((x) => x !== a.id) : [...p, a.id]))}
              />
              {a.name}
              {a.supports_critical_function && (
                <span className="text-[10.5px] font-semibold text-flag">{norme.criticalLabel()}</span>
              )}
            </label>
          ))}
        </div>
      </fieldset>
      <OwnerUnitField unit={unit} optional restricted className="max-w-[640px]" />
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={create.isPending}>
          {proposal ? tr("servicenow.prop.promote") : tr("governance.risks.record_the_incident")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error} />
      {/* Con l'AI accesa: incidenti simili già aperti e applicazioni impattate proposte,
          da accettare (si aggiungono a quelle già scelte). */}
      <CreateAssistant
        type="incident"
        title={title}
        description={desc}
        fields={[
          {
            key: "impacted",
            name: tr("governance.risks.impacted_applications"),
            multi: true,
            options: (apps.data?.items ?? []).map((a) => ({ value: a.id, label: a.name })),
          },
        ]}
        onAccept={(f) => {
          const ids = Array.isArray(f.value) ? f.value.map(String) : [String(f.value)];
          if (f.key === "impacted") setPicked((p) => [...p, ...ids.filter((id) => !p.includes(id))]);
        }}
      />
    </form>
  );
}
