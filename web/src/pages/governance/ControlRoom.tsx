import {
  Fragment,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent as RPointerEvent,
} from "react";
import { createPortal } from "react-dom";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  budgetApi,
  financeApi,
  orgApi,
  portfolioApi,
  type Cabina,
  type ControlRoomRow,
  type PortfolioScenario,
  type RankItem,
  type RankScope,
} from "../../api";
import { fmtNumber } from "../../i18n/format";
import type { Key } from "../../i18n/core";
import { useDropBadSearch } from "../../lib/badSearch";
import { useT } from "../../i18n/react";
import { OptionSelect } from "../../components/select";
import { PageHeader, useMe } from "../../shell";
import { Trans } from "../../i18n/Trans";
import { ErrorNote, date, euro, euroRange } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { Punteggio } from "../../components/stageChip";
import { Field, defaultPeriod, periodOptions } from "../budget/budget-ui";
import { ScoreBar } from "../demand/Evaluation";
import { ScorecardConfig } from "./ScorecardConfig";
import { moduleOn } from "../../modules";
import { AreaBudgets } from "./AreaBudgets";
import { SimulatePortfolio } from "./SimulatePortfolio";
import { CampaignSummary, RaceCell, raceInside } from "./CampaignSummary";
import {
  autoCut,
  evalCut,
  isApproved,
  occupants,
  suggestMove,
  whyHere,
  type CutEval,
  type TeamStat,
} from "./control-room-calc";
import { PortfolioTabs } from "../../components/portfolio-ui";
import { Altro, Gruppo, Numero, useRicordato, useExplain } from "../../components/tidy";

// Cabina di portafoglio: graduatoria, budget, capacità dei team e scenari sulla stessa pagina, con un solo carico di
// dati (GET /portfolio/control-room). La linea di taglio si sposta (trascinando o con le frecce) e tutto il resto si
// ricalcola nel browser. Con una campagna aperta o chiusa la linea non c'è: chi entra lo dice la campagna.

export type Pending = { item: RankItem; from: number; to: number | null };

/** Valore esatto di un intervallo di stime, per il title della forma breve. */
const rangeTitle = (low: number | null, high: number | null) =>
  low == null && high == null
    ? undefined
    : low == null || high == null || low === high
      ? moneyExact(high ?? low)
      : `${moneyExact(low)} – ${moneyExact(high)}`;

const K = 100_000; // centesimi in un k€
/** La scheda della richiesta dove si rimedia a ogni avviso della cabina. */
const RISK_TAB: Record<ControlRoomRow["risk"][number], "plan" | "details"> = {
  late: "plan",
  unplanned: "plan",
  no_estimate: "details",
  no_score: "details",
};
const pct = (r: number) => `${fmtNumber(Math.round(r * 100))}%`;

export function CabinaPage({
  unit,
  period,
  view = "portfolio",
}: {
  unit?: string;
  period?: string;
  view?: "portfolio" | "scorecard";
}) {
  const t = useT();
  const me = useMe().data;
  const projectsOn = moduleOn(me, "projects");
  const perms = me?.active_tenant?.permissions ?? [];
  const seesAreas = ["*", "portfolio.admin", "finance.read"].some((p) => perms.includes(p));
  const q = useQuery({
    queryKey: ["cabina", unit ?? "", period ?? ""],
    queryFn: () => portfolioApi.cabina(unit, period),
  });
  const navigate = useNavigate();
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  useDropBadSearch(q.error, !!(unit || period), () =>
    navigate({ to: "/control-room", search: { view: view === "scorecard" ? "scorecard" : undefined }, replace: true }),
  );
  return (
    <>
      <PageHeader
        path={t("controlRoom.crumb.portfolio")}
        title={t("shell.menu.portfolio")}
        actions={
          // Il PMO arriva qui dal menu «Portafoglio»: i semafori dei progetti sono a un clic.
          <>
            {projectsOn && (
              <Link
                to="/projects"
                hash="rag"
                className="btn btn-quiet no-underline max-sm:hidden"
                title={t("controlRoom.ranking.projectsHint")}
                data-testid="stato-progetti"
              >
                {t("controlRoom.ranking.projects")}
              </Link>
            )}
            <Altro testId="portafoglio-altro">
              {projectsOn && (
                <Link to="/projects" hash="rag" className="sm:!hidden">
                  {t("controlRoom.ranking.projects")}
                </Link>
              )}
              {view === "scorecard" ? (
                <Link to="/control-room" search={{ unit: unit, period: period }}>
                  {t("controlRoom.view.main")}
                </Link>
              ) : (
                <Link to="/control-room" search={{ view: "scorecard", unit, period }}>
                  {t("budget.rank.tab.scorecard")}
                  {q.data?.ranking.scorecard ? (
                    <span className="ml-1 font-mono text-[11.5px] tabular">v{q.data.ranking.scorecard.version}</span>
                  ) : null}
                </Link>
              )}
              <a href={portfolioApi.rankingCsvUrl(q.data?.ranking.budget_cents ?? null, unit, period)}>
                {t("work.cabina.csv")}
              </a>
            </Altro>
          </>
        }
      />
      <PortfolioTabs />
      {view === "scorecard" ? (
        <>
          <p className="m-0 px-4 pt-3 md:px-7">
            <Link to="/control-room" search={{ unit: unit, period: period }} className="text-accent underline">
              ‹ {t("controlRoom.view.main")}
            </Link>
          </p>
          <ScorecardConfig scorecardKey={q.data?.ranking.scorecard?.key ?? "portfolio"} />
        </>
      ) : (
        <div className="flex flex-col gap-3 px-4 py-3 md:px-7">
          <ErrorNote error={q.error} />
          {/* Area e periodo stanno fuori dal corpo (che si rimonta a ogni area): così il selettore non si rimonta mentre la
              graduatoria si ricarica e una tendina aperta non si chiude da sola. Il riquadro del budget gli si affianca. */}
          <div className="flex flex-wrap items-start gap-x-6 gap-y-2">
            <AreaPicker unit={unit} period={period} />
            <div ref={setSlot} className="contents" />
          </div>
          {!unit && seesAreas && <AreaBudgets />}
          {q.data && <Body key={`${unit}|${period}`} cab={q.data} unit={unit} period={period} slot={slot} />}
        </div>
      )}
    </>
  );
}

/** Richieste sotto la linea di taglio mostrate prima di «Mostra tutte». */
const SOTTO_LINEA = 5;

function Body({ cab, unit, period, slot }: { cab: Cabina; unit?: string; period?: string; slot: HTMLElement | null }) {
  const t = useT();
  const qc = useQueryClient();
  const items = cab.ranking.items;
  const mandatoryFirst = cab.ranking.settings.mandatory_first;
  const [override, setOverride] = useState<number | null>(null);
  const [manualCut, setManualCut] = useState<number | null>(null);
  const [team, setTeam] = useState<string | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [reason, setReason] = useState("");

  const budget = override ?? cab.ranking.budget_cents;
  const campaign = cab.ranking.campaign;
  // Il carico dei team si conta sulle prime `cut` righe: con una campagna prima chi entra, che non è per forza in testa.
  const counted = useMemo(
    () => (campaign ? [...items.filter(raceInside), ...items.filter((i) => !raceInside(i))] : items),
    [campaign, items],
  );
  const cut = campaign ? items.filter(raceInside).length : Math.min(manualCut ?? autoCut(items, budget), items.length);
  const ev = useMemo(() => evalCut(cab, counted, cut, budget), [cab, counted, cut, budget]);

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["cabina"] });
    qc.invalidateQueries({ queryKey: ["ranking"] });
    qc.invalidateQueries({ queryKey: ["roadmap"] });
  };
  const move = useMutation({
    mutationFn: (p: Pending) => portfolioApi.move(p.item.key, p.to, reason, unit, period),
    onSuccess: () => {
      refresh();
      setPending(null);
      setReason("");
    },
  });
  const setBudget = (b: number | null) => {
    setOverride(b);
    setManualCut(null); // la linea torna a seguire il budget
  };
  const cutBy = (n: number) => setManualCut(Math.max(0, Math.min(items.length, cut + n)));
  const openMove = (item: RankItem, to: number | null) => {
    move.reset();
    setPending({ item, from: item.position, to });
  };

  const budgetPanel =
    slot &&
    createPortal(
      campaign ? (
        <CampaignSummary c={campaign} />
      ) : (
        <BudgetPanel
          cab={cab}
          budget={budget}
          override={override}
          ev={ev}
          total={items.length}
          onBudget={setBudget}
          onCutBy={cutBy}
          estimateTotal={items.reduce((c, i) => c + (i.estimate_cents ?? 0), 0)}
          onSaved={() => {
            setOverride(null);
            refresh();
          }}
          unit={unit}
          period={period}
        />
      ),
      slot,
    );
  // Senza richieste non c'è niente da ordinare, disegnare o confrontare: resta il budget, che si può preparare prima.
  if (items.length === 0)
    return (
      <>
        {budgetPanel}
        <p className="m-0 text-muted">{t("budget.rank.empty")}</p>
      </>
    );

  return (
    <>
      {budgetPanel}
      {pending && (
        <MovePanel
          pending={pending}
          reason={reason}
          setReason={setReason}
          busy={move.isPending}
          error={move.error}
          hint={!campaign}
          onConfirm={() => move.mutate(pending)}
          onCancel={() => {
            setPending(null);
            move.reset();
          }}
        />
      )}
      <SimulatePortfolio cab={cab} items={items} ev={ev} budget={budget} />
      <RankList
        cab={cab}
        items={items}
        ev={ev}
        cut={cut}
        mandatoryFirst={mandatoryFirst}
        onCut={setManualCut}
        onTeam={setTeam}
        onMove={openMove}
      />
      <p className="m-0 text-[12.5px] text-muted">
        {campaign
          ? t(mandatoryFirst ? "work.cabina.race.orderMandatory" : "work.cabina.race.order")
          : t(mandatoryFirst ? "budget.rank.order.mandatory" : "budget.rank.order.plain", {
              basis: t(`budget.rank.basis.${cab.ranking.settings.estimate_basis}`),
            })}
      </p>
      <CapacityPanel
        cab={cab}
        items={counted}
        ev={ev}
        cut={cut}
        mandatoryFirst={mandatoryFirst}
        team={team}
        onTeam={setTeam}
        onMove={openMove}
      />
      {!campaign && <Scenarios cab={cab} items={items} ev={ev} budget={budget} />}
    </>
  );
}

/** Area e periodo: con un'area il budget è il residuo del suo stanziamento nel periodo. */
function AreaPicker({ unit, period }: { unit?: string; period?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const units = useQuery({ queryKey: ["org", "units", false], queryFn: () => orgApi.units({}), retry: false });
  const periods = useQuery({ queryKey: ["budget", "periods"], queryFn: () => budgetApi.periods(), retry: false });
  const list = periods.data?.items ?? [];
  const explain = useExplain(
    "portafoglio.area",
    unit ? t("budget.rank.area.helpScoped") : t("budget.rank.area.help"),
    t("budget.rank.area.unit"),
  );
  if (!units.data || units.data.items.length === 0) return null;
  const go = (u?: string, p?: string) =>
    navigate({ to: "/control-room", search: { unit: u || undefined, period: u ? p || undefined : undefined } });
  return (
    <section aria-label={t("budget.rank.area.title")} className="flex flex-wrap items-end gap-x-3 gap-y-2">
      <Field label={t("budget.rank.area.unit")} className="w-48 max-w-full">
        <OptionSelect
          value={unit ?? ""}
          onChange={(u) => go(u, period ?? defaultPeriod(list)?.id)}
          noneLabel={t("budget.rank.area.all")}
          options={units.data.items
            .filter((u) => !u.archived)
            .map((u) => ({ value: u.id, label: u.path, detail: u.code ?? undefined }))}
        />
      </Field>
      {unit && (
        <Field label={t("budget.rank.area.period")} className="w-40 max-w-full">
          <OptionSelect
            value={period ?? ""}
            onChange={(p) => go(unit, p)}
            noneLabel={t("budget.rank.area.anyPeriod")}
            options={periodOptions(list)}
          />
        </Field>
      )}
      <span className="pb-1">{explain.bottone}</span>
      {explain.testo && <div className="basis-full">{explain.testo}</div>}
    </section>
  );
}

function BudgetPanel(props: {
  cab: Cabina;
  budget: number | null;
  override: number | null;
  ev: CutEval;
  total: number;
  onBudget: (b: number | null) => void;
  onCutBy: (n: number) => void;
  onSaved: () => void;
  estimateTotal: number;
  unit?: string;
  period?: string;
}) {
  const t = useT();
  const qc = useQueryClient();
  const { cab, budget, ev } = props;
  const pl = cab.ceiling;
  const [text, setText] = useState(budget != null ? fmtNumber(budget / K, { maximumFractionDigits: 0 }) : "");
  useEffect(() => setText(budget != null ? fmtNumber(budget / K, { maximumFractionDigits: 0 }) : ""), [budget]);
  const link = useMutation({
    mutationFn: (id: string) => financeApi.saveSettings({ portfolio_fiscal_year_id: id }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["cabina"] });
      qc.invalidateQueries({ queryKey: ["ranking"] });
      qc.invalidateQueries({ queryKey: ["finance"] });
    },
  });
  const saveBudget = useMutation({
    mutationFn: (b: number) => portfolioApi.updateSettings({ budget_cents: b }),
    onSuccess: () => props.onSaved(),
  });
  const canSave =
    cab.ranking.can_admin &&
    props.override != null &&
    props.override !== cab.ranking.budget_cents &&
    cab.ranking.budget_source.kind !== "fiscal_year" &&
    cab.ranking.budget_source.kind !== "allocation";
  const total = props.estimateTotal;
  // Scala del cursore: un po' oltre il totale delle stime (o il budget, se più alto).
  const scale = Math.max(Math.ceil((Math.max(total, budget ?? 0) * 1.15) / 1_000_000) * 1_000_000, 1_000_000);
  const step = scale > 200_000_000 ? 1_000_000 : 500_000; // 10 k€ o 5 k€
  const bump = (kEur: number) => props.onBudget(Math.max(0, (budget ?? 0) + kEur * K));
  const worst = ev.overloaded.slice().sort((a, b) => b.peak - a.peak)[0];
  // Con il plafond già sforato la linea di taglio parte da 0, ma il residuo vero è negativo: il riquadro lo dice,
  // come la riga del plafond e «Finanza» (altrimenti «0 €» accanto a «residuo -330 k€» confonde).
  const residual =
    ev.residual != null &&
    props.override == null &&
    budget === 0 &&
    pl &&
    pl.residual_cents < 0 &&
    (cab.budget_origin === "ceiling" || (cab.budget_origin === "fiscal_year" && pl.basis === "residual"))
      ? pl.residual_cents - ev.committed
      : ev.residual;
  const baseCut = autoCut(cab.ranking.items, cab.ranking.budget_cents);
  const shifted = cab.ranking.items
    .slice(Math.min(baseCut, ev.cut), Math.max(baseCut, ev.cut))
    .filter((it) => !isApproved(it));
  const missing = ev.inside.filter((it) => it.estimate_cents == null && !isApproved(it)).length;
  const origin = props.override != null ? "simulation" : cab.budget_origin;
  const source =
    origin === "allocation" && cab.ranking.scope
      ? areaSource(t, cab.ranking.scope)
      : origin === "fiscal_year" && pl
        ? t("work.cabina.src.fiscalYear", { name: pl.name })
        : origin === "ceiling" && pl
          ? t("work.cabina.src.plafond", { name: pl.name, amount: euro(pl.residual_cents) })
          : origin === "manual"
            ? t("work.cabina.src.manual")
            : origin === "simulation"
              ? t("work.cabina.src.simulation")
              : origin === "area_none" && cab.ranking.scope
                ? cab.ranking.scope.period
                  ? t(cab.ranking.can_admin ? "work.cabina.src.areaNoBudget" : "work.cabina.src.areaNone", {
                      unit: cab.ranking.scope.unit,
                      period: cab.ranking.scope.period,
                    })
                  : t("work.cabina.src.areaNoPeriod", { unit: cab.ranking.scope.unit })
                : t("work.cabina.src.none");
  const [simula, setSimulate] = useRicordato("portafoglio.simula", false);
  return (
    <section
      aria-label={t("work.cabina.budget")}
      className="flex min-w-0 flex-1 basis-[34rem] flex-col gap-2 max-sm:basis-full"
    >
      <div className="flex flex-wrap items-end gap-x-5 gap-y-2">
        <div className="flex flex-col gap-1">
          <label htmlFor="cabina-budget" className="label">
            {t("work.cabina.budget")}
          </label>
          <span className="field flex w-[8rem] items-baseline gap-1.5">
            <input
              id="cabina-budget"
              className="w-full min-w-0 border-0 bg-transparent p-0 text-[17px] max-md:min-h-9 leading-tight font-bold text-fg tabular outline-none"
              inputMode="numeric"
              placeholder="—"
              value={text}
              onChange={(e) => {
                setText(e.target.value);
                const v = e.target.value.replace(/\./g, "").replace(",", ".").trim();
                if (v === "") props.onBudget(null);
                else if (!Number.isNaN(Number(v))) props.onBudget(Math.max(0, Math.round(Number(v) * K)));
              }}
            />
            <span className="text-muted">k€</span>
          </span>
        </div>
        {props.total > 0 && (
          <dl className="m-0 flex flex-wrap gap-x-5 gap-y-2 pb-1" aria-live="polite">
            <Numero
              label={t("work.cabina.stat.inside")}
              value={t("work.cabina.stat.insideOf", { n: ev.insideCount, total: props.total })}
            />
            <Numero
              label={t("work.cabina.stat.committed")}
              value={<span title={moneyExact(ev.committed)}>{euro(ev.committed)}</span>}
            />
            <Numero
              label={t("work.cabina.stat.residual")}
              value={
                <span title={residual == null ? undefined : moneyExact(residual)}>
                  {residual == null ? "—" : euro(residual)}
                </span>
              }
              tone={residual != null && residual < 0 ? "danger" : undefined}
            />
            {cab.teams.length > 0 && (
              <Numero
                label={t("work.cabina.stat.overloaded")}
                value={
                  ev.overloaded.length === 0
                    ? t("work.cabina.stat.none")
                    : `${ev.overloaded.length} · ${worst.name} ${pct(worst.peak)}`
                }
                tone={ev.overloaded.length > 0 ? "danger" : undefined}
              />
            )}
            <Numero label={t("work.cabina.stat.end")} value={ev.end ? date(ev.end) : "—"} />
          </dl>
        )}
        {props.total > 0 && (
          <button
            type="button"
            className="btn touch-44 sm:ml-auto"
            aria-expanded={simula}
            aria-controls="cabina-simula"
            onClick={() => setSimulate(!simula)}
            data-testid="cabina-simula-apri"
          >
            {t("controlRoom.simulate.simula")} <span aria-hidden="true">{simula ? "▴" : "▾"}</span>
          </button>
        )}
      </div>
      {props.override == null && (
        <span id="cabina-origine" className="text-[13px] text-muted">
          {source}
        </span>
      )}
      {missing > 0 && (
        <span className="text-[13px] text-flag">{t("budget.rank.noEstimateInside", { n: missing })}</span>
      )}
      {shifted.length > 0 && (
        <details className="text-[13px]" data-testid="cabina-variazioni">
          <summary className="cursor-pointer text-accent">
            {t(ev.cut > baseCut ? "budget.rank.added" : "budget.rank.removed", { n: shifted.length })}
          </summary>
          <div className="pt-1 font-mono">{shifted.map((it) => it.key).join(", ")}</div>
        </details>
      )}
      {/* Una prova in corso si legge (e si annulla) anche col gruppo chiuso: i numeri sopra non sono quelli salvati. */}
      {(props.override != null || canSave) && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span className="text-[13px] font-semibold text-flag">{t("work.cabina.src.simulation")}</span>
          {canSave && (
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={saveBudget.isPending}
              onClick={() => saveBudget.mutate(props.override!)}
            >
              {t("budget.rank.saveBudget")}
            </button>
          )}
          <button type="button" className="touch-44 text-accent underline" onClick={() => props.onBudget(null)}>
            {cab.ranking.budget_cents != null
              ? t("budget.rank.backTo", { amount: euro(cab.ranking.budget_cents) })
              : t("common.cancel")}
          </button>
        </div>
      )}
      <ErrorNote error={link.error ?? saveBudget.error} />
      <div id="cabina-simula" hidden={!simula} className="flex flex-col gap-2 bg-side px-3 py-2.5 [&[hidden]]:hidden">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12.5px] text-muted">
          {origin === "ceiling" && pl && cab.ranking.can_admin && (
            <button
              type="button"
              className="touch-44 text-accent underline"
              disabled={link.isPending}
              onClick={() => link.mutate(pl.id)}
            >
              {t("work.cabina.src.link")}
            </button>
          )}
          {pl && (
            <span data-plafond>
              {t("work.cabina.plafond", {
                name: pl.name,
                envelope: euro(pl.envelope_cents),
                allocated: euro(pl.allocated_cents),
                residual: euro(pl.residual_cents),
              })}
            </span>
          )}
          {pl && pl.residual_cents > 0 && budget !== pl.residual_cents && (
            <button
              type="button"
              className="touch-44 text-accent underline"
              onClick={() => props.onBudget(pl.residual_cents)}
            >
              {t("work.cabina.src.useCeiling", { amount: euro(pl.residual_cents) })}
            </button>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <button
            type="button"
            className="btn touch-44"
            aria-label={t("work.cabina.budgetLess", { amount: 10 })}
            onClick={() => bump(-10)}
          >
            −10
          </button>
          <button
            type="button"
            className="btn touch-44"
            aria-label={t("work.cabina.budgetMore", { amount: 10 })}
            onClick={() => bump(10)}
          >
            +10
          </button>
          <button
            type="button"
            className="btn touch-44"
            aria-label={t("work.cabina.budgetMore", { amount: 100 })}
            onClick={() => bump(100)}
          >
            +100
          </button>
          <span className="flex min-w-[220px] flex-1 flex-col">
            <input
              type="range"
              aria-label={t("budget.rank.budgetSlider")}
              min={0}
              max={scale}
              step={step}
              value={budget ?? 0}
              onChange={(e) => props.onBudget(Number(e.target.value))}
              className="w-full accent-[var(--accent)] max-md:min-h-11"
            />
            <span className="flex justify-between text-[11.5px] text-muted tabular">
              <span>0</span>
              <span title={moneyExact(total)}>{t("budget.rank.totalEstimates", { amount: euro(total) })}</span>
              <span title={moneyExact(scale)}>{euro(scale)}</span>
            </span>
          </span>
          <span className="flex items-center gap-2">
            <span className="label">{t("work.cabina.cutControl")}</span>
            <button
              type="button"
              className="btn touch-44"
              aria-label={t("work.cabina.cutUp")}
              onClick={() => props.onCutBy(-1)}
            >
              ↑
            </button>
            <span className="text-[13px] tabular" aria-live="polite">
              {t("work.cabina.cutAfter", { n: ev.cut })}
            </span>
            <button
              type="button"
              className="btn touch-44"
              aria-label={t("work.cabina.cutDown")}
              onClick={() => props.onCutBy(1)}
            >
              ↓
            </button>
          </span>
          {/* Il file con il budget della prova in corso; quello salvato è in «Altro». */}
          <a
            className="text-[12.5px] text-accent underline"
            href={portfolioApi.rankingCsvUrl(budget, props.unit, props.period)}
          >
            {t("work.cabina.csv")}
          </a>
        </div>
      </div>
    </section>
  );
}

/** Da dove viene il budget di un'area: quanto le resta, quanto di quel resto è già chiesto, o di quanto è oltre. */
function areaSource(t: ReturnType<typeof useT>, s: RankScope) {
  const p = { unit: s.unit, period: s.period ?? "", total: euro(s.allocated_cents) };
  if (s.over_cents > 0) return t("work.cabina.src.areaOver", { ...p, amount: euro(s.over_cents) });
  const left = t("work.cabina.src.allocation", { ...p, amount: euro(s.residual_cents) });
  return s.pending_cents > 0 ? `${left} ${t("work.cabina.src.areaPending", { amount: euro(s.pending_cents) })}` : left;
}

function Warn() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true" className="shrink-0">
      <path d="M8 1.5 15 14H1z" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" />
      <path d="M8 6v4M8 11.6v.8" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
    </svg>
  );
}

function RankList(props: {
  cab: Cabina;
  items: RankItem[];
  ev: CutEval;
  cut: number;
  mandatoryFirst: boolean;
  onCut: (n: number) => void;
  onTeam: (id: string) => void;
  onMove: (item: RankItem, to: number | null) => void;
}) {
  const t = useT();
  const { cab, items, ev, cut } = props;
  const campaign = cab.ranking.campaign;
  const rows = useRef<(HTMLTableRowElement | null)[]>([]);
  const drag = useRef(false);
  // Trascinamento di una riga con il mouse: porta allo stesso riquadro di conferma delle frecce.
  const [dragIdx, setDragState] = useState<number | null>(null);
  const dragRef = useRef<number | null>(null); // letto negli eventi, che scattano prima del ridisegno
  const setDragIdx = (v: number | null) => {
    dragRef.current = v;
    setDragState(v);
  };
  const [overIdx, setOverIdx] = useState<number | null>(null);
  const [refused, setRefused] = useState<string | null>(null);
  // Sopra la linea di taglio si vedono tutte le richieste; sotto solo le prime SOTTO_LINEA, il resto dietro «Mostra tutte».
  const [tutte, setAll] = useState(false);
  const visibleOnes = tutte || campaign ? items.length : Math.min(items.length, cut + SOTTO_LINEA);
  const overById = new Map(ev.overloaded.map((s) => [s.id, s]));
  // Obblighi normativi in testa: non si scavalcano né si passa sopra di loro.
  const mandatory = props.mandatoryFirst ? items.filter((i) => i.is_mandatory).length : 0;
  const bounds = (it: RankItem): [number, number] =>
    mandatory > 0 ? (it.is_mandatory ? [1, mandatory] : [mandatory + 1, items.length]) : [1, items.length];
  let cumulative = 0;

  /** Perché la riga `it` non può andare in posizione `pos` (1-based): lo stesso testo delle frecce spente; null se può. */
  function whyNot(it: RankItem, pos: number): string | null {
    const [lo, hi] = bounds(it);
    if (pos < lo) return t(lo > 1 ? "controlRoom.rowDetail.plainUp" : "controlRoom.rowDetail.firstUp");
    if (pos > hi)
      return t(
        props.mandatoryFirst && it.is_mandatory && hi < items.length
          ? "controlRoom.rowDetail.mandatoryDown"
          : "controlRoom.rowDetail.plainDown",
      );
    return null;
  }
  const endDrag = () => {
    setDragIdx(null);
    setOverIdx(null);
  };
  function dropOn(i: number) {
    const from = dragRef.current;
    endDrag();
    if (from == null || from === i) return;
    const it = items[from];
    const why = whyNot(it, i + 1);
    if (why) setRefused(t("controlRoom.drag.refused", { key: it.key, why }));
    else {
      setRefused(null);
      props.onMove(it, i + 1);
    }
  }

  const isOut = (it: RankItem, i: number) => (campaign ? !raceInside(it) : i >= cut);
  // La riga è «in sovraccarico» se sta sopra la linea e carica un team che ha settimane oltre la capacità.
  function overloadOf(it: RankItem, i: number): TeamStat | null {
    if (isOut(it, i)) return null;
    const row = cab.rows[it.id];
    let best: TeamStat | null = null;
    for (const e of row?.efforts ?? []) {
      const st = overById.get(e.team_id);
      if (st && st.over.some((w) => (e.weeks[w] ?? 0) > 0) && (!best || st.peak > best.peak)) best = st;
    }
    return best;
  }

  /** Evidenzia il punto di rilascio: bordo accento se permesso, rosso se no. */
  function dropClass(i: number): string {
    if (dragIdx == null || overIdx !== i || dragIdx === i) return "";
    const ok = !whyNot(items[dragIdx], i + 1);
    const top = dragIdx > i;
    if (ok)
      return top ? "[&>td]:shadow-[inset_0_3px_0_0_var(--accent)]" : "[&>td]:shadow-[inset_0_-3px_0_0_var(--accent)]";
    return top
      ? "cursor-no-drop [&>td]:shadow-[inset_0_3px_0_0_var(--danger)]"
      : "cursor-no-drop [&>td]:shadow-[inset_0_-3px_0_0_var(--danger)]";
  }
  function targetAt(clientY: number): number {
    let n = 0;
    for (let i = 0; i < items.length; i++) {
      const r = rows.current[i]?.getBoundingClientRect();
      if (r && clientY > r.top + r.height / 2) n = i + 1;
    }
    return n;
  }
  function onKey(e: KeyboardEvent<HTMLButtonElement>) {
    const step =
      e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : e.key === "PageUp" ? -5 : e.key === "PageDown" ? 5 : 0;
    if (step) {
      e.preventDefault();
      props.onCut(Math.max(0, Math.min(items.length, cut + step)));
    } else if (e.key === "Home") {
      e.preventDefault();
      props.onCut(0);
    } else if (e.key === "End") {
      e.preventDefault();
      props.onCut(items.length);
    }
  }
  const cutRow = (key: string) => (
    <tr key={key} data-cut-row>
      <td colSpan={9} className="p-0">
        <div className="relative flex h-11 items-center md:h-8">
          <div className="pointer-events-none absolute inset-x-0 top-1/2 h-0.5 -translate-y-1/2 bg-accent" />
          <button
            type="button"
            role="slider"
            aria-label={t("work.cabina.cutSlider")}
            aria-orientation="vertical"
            aria-valuemin={0}
            aria-valuemax={items.length}
            aria-valuenow={cut}
            aria-valuetext={t("work.cabina.cutAfter", { n: cut })}
            title={t("work.cabina.cutHelp")}
            className="relative z-10 flex min-h-[44px] min-w-[44px] cursor-grab items-center gap-1.5 bg-accent px-2 text-[12px] font-semibold md:min-h-6 whitespace-nowrap text-accent-fg active:cursor-grabbing"
            style={{ touchAction: "none" }}
            onKeyDown={onKey}
            onPointerDown={(e: RPointerEvent<HTMLButtonElement>) => {
              e.currentTarget.setPointerCapture(e.pointerId);
              drag.current = true;
            }}
            onPointerMove={(e) => {
              if (drag.current) props.onCut(targetAt(e.clientY));
            }}
            onPointerUp={() => (drag.current = false)}
            onPointerCancel={() => (drag.current = false)}
          >
            <span aria-hidden="true">⇅</span>
            {t("work.cabina.cutLabel")} · {cut}/{items.length}
          </button>
        </div>
      </td>
    </tr>
  );

  return (
    <section
      aria-label={t(campaign ? "work.cabina.race.ranking" : "work.cabina.ranking")}
      className="flex flex-col gap-1"
    >
      <h2 className="sr-only">{t(campaign ? "work.cabina.race.ranking" : "work.cabina.ranking")}</h2>
      {/* L'avviso è fisso in basso: si vede anche a metà di una graduatoria lunga e non sposta le righe sotto il mouse. */}
      {refused && (
        <div
          role="alert"
          data-drag-refused
          className="fixed bottom-4 left-1/2 z-30 flex w-[min(92vw,640px)] -translate-x-1/2 items-start justify-between gap-3 border border-flag bg-bg px-3 py-2 text-[12.5px] text-flag shadow-lg"
        >
          <span>{refused}</span>
          <button type="button" className="underline" onClick={() => setRefused(null)}>
            {t("controlRoom.drag.dismiss")}
          </button>
        </div>
      )}
      <div className="relative min-w-0 overflow-x-auto">
        <table className="w-full border-collapse tabular" data-cabina-ranking>
          <thead>
            <tr className="label h-8 border-b border-edge text-left text-muted">
              <th scope="col" className="w-10 pr-2">
                #
              </th>
              <th scope="col" className="md:min-w-[300px] px-2">
                {t("budget.rank.col.request")}
              </th>
              <th scope="col" className="w-px whitespace-nowrap hidden px-2 md:table-cell">
                {t("budget.rank.col.score")}
              </th>
              <th scope="col" className="w-px whitespace-nowrap hidden px-2 text-right md:table-cell">
                {t("budget.rank.col.estimate")}
              </th>
              <th
                scope="col"
                className="hidden w-px whitespace-nowrap px-2 text-right xl:table-cell"
                title={t("budget.rank.col.valueHint")}
              >
                {t("budget.rank.col.value")}
              </th>
              <th scope="col" className="w-px whitespace-nowrap hidden px-2 lg:table-cell">
                {t("budget.rank.col.due")}
              </th>
              {campaign ? (
                <th scope="col" className="hidden px-2 md:table-cell">
                  {t("work.cabina.race.col")}
                </th>
              ) : (
                <th scope="col" className="w-px whitespace-nowrap hidden px-2 text-right xl:table-cell">
                  {t("budget.rank.col.cumulative")}
                </th>
              )}
              <th scope="col" className="w-px whitespace-nowrap hidden px-2 lg:table-cell">
                {t("work.cabina.col.dates")}
              </th>
              <th scope="col" className="w-12 pl-2">
                <span className="sr-only">{t("work.cabina.col.load")}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {items.slice(0, visibleOnes).map((it, i) => {
              const out = isOut(it, i);
              const row = cab.rows[it.id];
              const win = cab.windows[it.id];
              const why = whyHere(items, i, props.mandatoryFirst, {
                score: (n) => fmtNumber(n, { maximumFractionDigits: 1 }),
                date: (d) => date(d),
              });
              const over = overloadOf(it, i);
              cumulative += it.estimate_cents ?? 0;
              const [lo, hi] = bounds(it);
              // Il motivo delle frecce spente: lo dicono il title e il nome accessibile.
              const upOff = i + 1 <= lo;
              const downOff = i + 1 >= hi;
              const upWhy = upOff
                ? t(lo > 1 ? "controlRoom.rowDetail.plainUp" : "controlRoom.rowDetail.firstUp")
                : undefined;
              const downWhy = downOff
                ? t(
                    props.mandatoryFirst && it.is_mandatory && hi < items.length
                      ? "controlRoom.rowDetail.mandatoryDown"
                      : "controlRoom.rowDetail.plainDown",
                  )
                : undefined;
              const upLabel = t("controlRoom.row.up", { key: it.key, n: i + 1 });
              const downLabel = t("controlRoom.row.down", { key: it.key, n: i + 1 });
              return (
                <Fragment key={it.id}>
                  {!campaign && i === cut && cutRow(`cut-${i}`)}
                  <tr
                    ref={(el) => {
                      rows.current[i] = el;
                    }}
                    data-pos={it.position}
                    className={`group/riga border-b border-hair align-top ${out ? "text-muted" : ""} ${dragIdx === i ? "opacity-40" : ""} ${dropClass(i)}`}
                    onDragOver={(e) => {
                      const from = dragRef.current;
                      if (from == null) return;
                      e.preventDefault();
                      // «none» annullerebbe il rilascio senza dire perché: si accetta sempre e si rifiuta con il motivo.
                      e.dataTransfer.dropEffect = "move";
                      if (overIdx !== i) setOverIdx(i);
                    }}
                    onDrop={(e) => {
                      if (dragRef.current == null) return;
                      e.preventDefault();
                      dropOn(i);
                    }}
                  >
                    <td className="py-1 pr-2 text-[13.5px] font-semibold">
                      <span className="flex items-center gap-1">
                        {it.can_move && (
                          <span
                            data-drag-handle
                            draggable
                            aria-hidden="true"
                            title={t("controlRoom.drag.handle", { key: it.key, n: i + 1 })}
                            className="hidden h-8 w-4 shrink-0 cursor-grab items-center justify-center text-[14px] leading-none text-muted opacity-0 select-none group-focus-within/riga:opacity-100 group-hover/riga:opacity-100 hover:text-fg active:cursor-grabbing md:flex pointer-coarse:opacity-100"
                            onPointerDown={() => setRefused(null)}
                            onDragStart={(e) => {
                              e.dataTransfer.effectAllowed = "move";
                              e.dataTransfer.setData("text/plain", it.key);
                              const row = e.currentTarget.closest("tr");
                              if (row) e.dataTransfer.setDragImage(row, 16, 16);
                              setRefused(null);
                              setDragIdx(i);
                            }}
                            onDragEnd={endDrag}
                          >
                            <span aria-hidden="true">⋮⋮</span>
                          </span>
                        )}
                        {it.can_move && (
                          <span className="flex flex-col opacity-0 group-focus-within/riga:opacity-100 group-hover/riga:opacity-100 max-md:opacity-100 pointer-coarse:opacity-100">
                            <button
                              type="button"
                              className="flex h-5 w-6 items-center justify-center text-[11px] max-md:size-10 max-md:text-[15px] text-muted hover:text-fg disabled:opacity-30"
                              aria-label={upWhy ? `${upLabel}. ${upWhy}` : upLabel}
                              title={upWhy ?? upLabel}
                              disabled={upOff}
                              onClick={() => props.onMove(it, i)}
                            >
                              ▲
                            </button>
                            <button
                              type="button"
                              className="flex h-5 w-6 items-center justify-center text-[11px] max-md:size-10 max-md:text-[15px] text-muted hover:text-fg disabled:opacity-30"
                              aria-label={downWhy ? `${downLabel}. ${downWhy}` : downLabel}
                              title={downWhy ?? downLabel}
                              disabled={downOff}
                              onClick={() => props.onMove(it, i + 2)}
                            >
                              ▼
                            </button>
                          </span>
                        )}
                        {it.position}
                      </span>
                    </td>
                    <td className="md:min-w-[320px] px-2 py-1.5">
                      <span className="flex min-w-0 flex-col gap-0.5">
                        <Link
                          to="/e/$key"
                          params={{ key: it.key }}
                          className={`min-w-0 font-medium break-words no-underline hover:underline max-md:min-h-9 ${out ? "text-muted" : "text-fg"}`}
                        >
                          {it.title}
                        </Link>
                        <span className="text-[12px] leading-[1.6] [&>*]:mr-1.5">
                          <span className="font-mono whitespace-nowrap text-accent">{it.key}</span>
                          <span className={`font-semibold ${out ? "" : "text-fg"}`}>{it.state}</span>
                          {it.is_mandatory && (
                            <span className="pillola pillola-flag">{t("budget.rank.row.mandatory")}</span>
                          )}
                          {it.pinned &&
                            (it.can_move ? (
                              <button
                                type="button"
                                className="pillola hover:text-fg hover:underline"
                                title={`${t("budget.rank.row.pinnedBy", { name: it.pinned_by ?? "—", reason: it.pin_reason ?? "" })}\n${t("budget.rank.row.pinnedUndo")}`}
                                onClick={() => props.onMove(it, null)}
                              >
                                {t("budget.rank.row.pinned")}
                              </button>
                            ) : (
                              <span
                                className="pillola"
                                title={t("budget.rank.row.pinnedBy", {
                                  name: it.pinned_by ?? "—",
                                  reason: it.pin_reason ?? "",
                                })}
                              >
                                {t("budget.rank.row.pinned")}
                              </span>
                            ))}
                          <span data-why className="text-muted">
                            {t(`work.cabina.why.${why.k}` as Key, why.params)}
                          </span>
                          {/* lo sponsor che manca si vede anche quando c'è l'unità, e porta dove si assegna. */}
                          <span className="text-muted">
                            <span aria-hidden="true">· </span>
                            {row?.sponsor ? (
                              t("work.cabina.row.sponsor", { name: row.sponsor })
                            ) : (
                              <Link
                                to="/e/$key"
                                params={{ key: it.key }}
                                search={{ tab: "details" }}
                                className="font-semibold text-flag underline"
                              >
                                {t("work.cabina.row.noSponsor")}
                              </Link>
                            )}
                            {row?.unit && ` · ${row.unit}`}
                          </span>
                          {/* Ogni avviso porta alla scheda della richiesta dove si rimedia. */}
                          {row?.risk.map((r) => (
                            <Link
                              key={r}
                              to="/e/$key"
                              params={{ key: it.key }}
                              search={{ tab: RISK_TAB[r] ?? "details" }}
                              className="pillola pillola-flag no-underline hover:underline max-md:min-h-9"
                            >
                              {t(`work.cabina.risk.${r}`)}
                            </Link>
                          ))}
                        </span>
                        <span className="text-[11.5px] text-muted md:hidden">
                          {it.score != null ? `${fmtNumber(it.score, { maximumFractionDigits: 1 })} · ` : ""}
                          {euroRange(it.estimate_low_cents, it.estimate_high_cents)}
                          {win?.start && win.end ? ` · ${date(win.start)} – ${date(win.end)}` : ""}
                        </span>
                        {campaign && (
                          <span className="text-[12.5px] md:hidden">
                            {t("work.cabina.race.col")}: <RaceCell it={it} />
                          </span>
                        )}
                      </span>
                    </td>
                    <td className="hidden px-2 py-2 whitespace-nowrap md:table-cell">
                      {it.score == null ? (
                        <span className="block text-right">—</span>
                      ) : !it.score_stale ? (
                        <Punteggio value={it.score} text={fmtNumber(it.score, { maximumFractionDigits: 1 })} />
                      ) : (
                        <ScoreBar value={it.score} stale={it.score_stale} dim={out} />
                      )}
                    </td>
                    <td
                      title={rangeTitle(it.estimate_low_cents, it.estimate_high_cents)}
                      className="hidden px-2 py-2 text-right text-[13px] whitespace-nowrap md:table-cell"
                    >
                      {euroRange(it.estimate_low_cents, it.estimate_high_cents)}
                    </td>
                    <td className="hidden px-2 py-2 text-right text-[13px] whitespace-nowrap xl:table-cell">
                      {it.value_per_cost != null ? fmtNumber(it.value_per_cost, { maximumFractionDigits: 1 }) : "—"}
                    </td>
                    <td className="hidden px-2 py-2 text-[12.5px] whitespace-nowrap lg:table-cell">
                      {it.regulatory_deadline ? (
                        <span className={out ? "" : "font-semibold text-flag"}>{date(it.regulatory_deadline)}</span>
                      ) : it.desired_date ? (
                        <span className="text-muted">{date(it.desired_date)}</span>
                      ) : (
                        "—"
                      )}
                    </td>
                    {campaign ? (
                      <td className="hidden px-2 py-2 text-[13px] md:table-cell" data-race={it.race?.outcome ?? "out"}>
                        <RaceCell it={it} />
                      </td>
                    ) : (
                      <td
                        title={it.estimate_cents == null ? undefined : moneyExact(cumulative)}
                        className="hidden px-2 py-2 text-right text-[13px] whitespace-nowrap text-muted xl:table-cell"
                      >
                        {it.estimate_cents == null ? t("budget.rank.row.noEstimate") : euro(cumulative)}
                      </td>
                    )}
                    <td className="hidden px-2 py-2 text-[12.5px] whitespace-nowrap lg:table-cell">
                      {win?.start && win.end ? `${date(win.start)} – ${date(win.end)}` : "—"}
                    </td>
                    <td className="py-0.5 pl-2">
                      {over && (
                        <button
                          type="button"
                          data-overload
                          aria-label={t("work.cabina.row.overload", { team: over.name, pct: pct(over.peak) })}
                          title={t("work.cabina.row.overload", { team: over.name, pct: pct(over.peak) })}
                          className="touch-44 flex items-center justify-center text-danger"
                          onClick={() => props.onTeam(over.id)}
                        >
                          <Warn />
                        </button>
                      )}
                    </td>
                  </tr>
                </Fragment>
              );
            })}
            {!campaign && cut === items.length && cutRow("cut-end")}
          </tbody>
        </table>
      </div>
      {!campaign && items.length > cut + SOTTO_LINEA && (
        <button
          type="button"
          className="touch-44 self-start font-semibold text-accent underline"
          aria-expanded={tutte}
          data-testid="graduatoria-tutte"
          onClick={() => setAll((v) => !v)}
        >
          {tutte ? t("work.cabina.rank.less") : t("work.cabina.rank.all", { count: items.length })}
        </button>
      )}
      {!campaign && (
        <p className="sr-only" aria-live="polite">
          {t("budget.rank.cut.sr", { cut, total: items.length })}
        </p>
      )}
    </section>
  );
}

function CapacityPanel(props: {
  cab: Cabina;
  items: RankItem[];
  ev: CutEval;
  cut: number;
  mandatoryFirst: boolean;
  team: string | null;
  onTeam: (id: string | null) => void;
  onMove: (item: RankItem, to: number | null) => void;
}) {
  const t = useT();
  const { cab, ev, items, cut } = props;
  if (cab.teams.length === 0) return null;
  const sorted = ev.teams.slice().sort((a, b) => b.peak - a.peak);
  const focus = sorted.find((s) => s.id === props.team) ?? null;
  const beyond = sorted.filter((s) => s.overloaded);
  return (
    <section aria-label={t("work.cabina.capacity")} className="flex flex-col">
      <Gruppo
        id="portafoglio-capacita"
        title={t("work.cabina.capacity")}
        openNow={focus?.id}
        recap={
          beyond.length > 0 ? (
            <span className="font-semibold text-danger">
              {beyond.map((s) => `${s.name} ${pct(s.peak)}`).join(" · ")}
            </span>
          ) : (
            t("work.cabina.withinCapacity")
          )
        }
      >
        <p className="m-0 text-[12.5px] text-muted">
          {t(cab.ranking.campaign ? "work.cabina.race.capacityHelp" : "work.cabina.capacityHelp")}
        </p>
        <ul className="m-0 flex list-none flex-col p-0">
          {sorted.map((s) => (
            <li key={s.id} className="border-b border-hair/60">
              <button
                type="button"
                aria-expanded={props.team === s.id}
                aria-controls="cabina-chi-occupa"
                className="touch-44 flex w-full items-center gap-3 py-1 text-left"
                onClick={() => props.onTeam(props.team === s.id ? null : s.id)}
              >
                <span className="w-32 shrink-0 font-medium break-words sm:w-48">{s.name}</span>
                <span className="relative h-2 min-w-0 flex-1 bg-hair/50" aria-hidden="true">
                  <span
                    className={`absolute inset-y-0 left-0 ${s.overloaded ? "bg-danger" : "bg-fg"}`}
                    style={{
                      width: `${Math.min(100, (100 * s.peak) / Math.max(s.peak, 1))}%`,
                      opacity: s.overloaded ? 1 : 0.6,
                    }}
                  />
                </span>
                <span
                  className={`w-14 shrink-0 text-right font-mono text-[13px] font-semibold tabular ${s.overloaded ? "text-danger" : ""}`}
                >
                  {pct(s.peak)}
                </span>
                <span className="hidden w-40 shrink-0 text-[12px] text-muted sm:block">
                  {s.overloaded
                    ? t("work.cabina.overWeeks", { count: s.over.length })
                    : t("work.cabina.withinCapacity")}
                </span>
              </button>
            </li>
          ))}
        </ul>
        {focus && (
          <WhoOccupies
            cab={cab}
            items={items}
            cut={cut}
            stat={focus}
            mandatoryFirst={props.mandatoryFirst}
            onMove={props.onMove}
            onClose={() => props.onTeam(null)}
          />
        )}
      </Gruppo>
    </section>
  );
}

function WhoOccupies(props: {
  cab: Cabina;
  items: RankItem[];
  cut: number;
  stat: TeamStat;
  mandatoryFirst: boolean;
  onMove: (item: RankItem, to: number | null) => void;
  onClose: () => void;
}) {
  const t = useT();
  const { cab, items, cut, stat } = props;
  const occ = occupants(cab, items, cut, stat.id);
  // Con una campagna un posto più in basso non toglie la richiesta dal piano: lo fa la gara, e non si propone.
  const sug = cab.ranking.campaign ? null : suggestMove(cab, items, cut, stat.id, props.mandatoryFirst);
  return (
    <div
      id="cabina-chi-occupa"
      role="region"
      aria-label={t("work.cabina.who", { team: stat.name })}
      className="flex flex-col gap-2 border-l-2 border-accent pl-3"
    >
      <div className="flex items-center justify-between gap-2">
        <h3 className="m-0 text-[15px] font-semibold">{t("work.cabina.who", { team: stat.name })}</h3>
        <button type="button" className="btn touch-44" onClick={props.onClose}>
          {t("common.close")}
        </button>
      </div>
      {occ.length === 0 ? (
        <p className="m-0 text-muted">{t("work.cabina.whoNone")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {occ.map((o) => (
            <li
              key={o.item.id}
              className="flex flex-wrap items-baseline gap-x-3 border-b border-hair/60 py-1.5 text-[13px]"
            >
              <span className="font-mono text-accent">{o.item.key}</span>
              <span className="min-w-0 flex-1">{o.item.title}</span>
              <span className="font-mono text-[12px] text-muted tabular">
                {t("work.cabina.days", { days: fmtNumber(o.days, { maximumFractionDigits: 1 }) })}
                {o.overDays > 0
                  ? ` · ${t("work.cabina.daysOver", { days: fmtNumber(o.overDays, { maximumFractionDigits: 1 }) })}`
                  : ""}
              </span>
            </li>
          ))}
        </ul>
      )}
      {sug ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="m-0" data-suggestion>
            {sug.after
              ? t(sug.frees ? "work.cabina.suggest.after" : "work.cabina.suggest.afterPartial", {
                  key: sug.item.key,
                  after: sug.after.key,
                  team: stat.name,
                })
              : t(sug.frees ? "work.cabina.suggest.end" : "work.cabina.suggest.endPartial", {
                  key: sug.item.key,
                  team: stat.name,
                })}
          </p>
          {sug.item.can_move ? (
            <button type="button" className="btn btn-primary touch-44" onClick={() => props.onMove(sug.item, sug.to)}>
              {t("work.cabina.suggest.apply")}
            </button>
          ) : (
            <span className="text-[12px] text-muted">{t("work.cabina.suggest.cannot")}</span>
          )}
        </div>
      ) : (
        stat.overloaded && !cab.ranking.campaign && <p className="m-0 text-muted">{t("work.cabina.suggest.none")}</p>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------
// Scenari
// ---------------------------------------------------------------------

const CURRENT = "__current";

function Scenarios({ cab, items, ev, budget }: { cab: Cabina; items: RankItem[]; ev: CutEval; budget: number | null }) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [a, setA] = useState(CURRENT);
  const [b, setB] = useState("");
  const save = useMutation({
    mutationFn: () =>
      portfolioApi.saveScenario({
        name: name.trim(),
        cut: ev.cut,
        budget_cents: budget,
        item_keys: ev.inside.map((i) => i.key),
      }),
    onSuccess: (s) => {
      setName("");
      setB(s.id);
      qc.invalidateQueries({ queryKey: ["cabina"] });
    },
  });
  const del = useMutation({
    mutationFn: (id: string) => portfolioApi.deleteScenario(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["cabina"] }),
  });
  const list = cab.scenarios;
  const resolve = (id: string): { label: string; cut: number; budget: number | null; ev: CutEval } | null => {
    if (id === CURRENT) return { label: t("work.cabina.sc.current"), cut: ev.cut, budget, ev };
    const s = list.find((x) => x.id === id);
    return s
      ? { label: s.name, cut: s.cut, budget: s.budget_cents, ev: evalCut(cab, items, s.cut, s.budget_cents) }
      : null;
  };
  const A = resolve(a);
  const B = resolve(b);
  const options = [
    { value: CURRENT, label: t("work.cabina.sc.current") },
    ...list.map((s: PortfolioScenario) => ({ value: s.id, label: s.name })),
  ];
  if (list.length === 0 && !cab.ranking.can_admin) return null;
  return (
    <section aria-label={t("work.cabina.scenarios")} className="flex flex-col">
      <Gruppo id="portafoglio-scenari" title={t("work.cabina.scenarios")} count={list.length || undefined}>
        {cab.ranking.can_admin && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (name.trim()) save.mutate();
            }}
          >
            <Field label={t("work.cabina.sc.name")} className="w-64 max-w-full">
              <input className="field" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <button className="btn btn-primary touch-44" disabled={!name.trim() || save.isPending}>
              {t("work.cabina.sc.save", { n: ev.cut })}
            </button>
          </form>
        )}
        <ErrorNote error={save.error ?? del.error} />
        {list.length === 0 ? (
          <p className="m-0 text-muted">{t("work.cabina.sc.empty")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
            {list.map((s) => (
              <li key={s.id} className="flex items-center gap-1 border border-hair pl-2 text-[12.5px]">
                <span className="font-medium">{s.name}</span>
                <span className="font-mono text-muted">{t("work.cabina.sc.cut", { n: s.cut })}</span>
                {cab.ranking.can_admin && (
                  <button
                    type="button"
                    className="touch-44 text-muted hover:text-danger"
                    aria-label={t("work.cabina.sc.delete", { name: s.name })}
                    onClick={() => del.mutate(s.id)}
                  >
                    ×
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
        {list.length > 0 && (
          <>
            <div className="flex flex-wrap items-end gap-4">
              <Field label={t("work.cabina.sc.a")} className="w-56 max-w-full">
                <OptionSelect value={a} onChange={(v) => setA(v || CURRENT)} options={options} />
              </Field>
              <Field label={t("work.cabina.sc.b")} className="w-56 max-w-full">
                <OptionSelect value={b} onChange={setB} noneLabel={t("work.cabina.sc.pick")} options={options} />
              </Field>
            </div>
            {A && B && <Compare A={A} B={B} total={items.length} />}
          </>
        )}
      </Gruppo>
    </section>
  );
}

type Side = { label: string; cut: number; budget: number | null; ev: CutEval };

function Compare({ A, B, total }: { A: Side; B: Side; total: number }) {
  const t = useT();
  const teams = (s: Side) =>
    s.ev.overloaded.length === 0
      ? t("work.cabina.stat.none")
      : s.ev.overloaded.map((x) => `${x.name} ${pct(x.peak)}`).join(", ");
  const inA = new Set(A.ev.inside.map((i) => i.key));
  const inB = new Set(B.ev.inside.map((i) => i.key));
  const onlyA = A.ev.inside.filter((i) => !inB.has(i.key)).map((i) => i.key);
  const onlyB = B.ev.inside.filter((i) => !inA.has(i.key)).map((i) => i.key);
  const rows: [string, string, string, boolean?][] = [
    [t("work.cabina.cmp.cut"), t("work.cabina.cutAfter", { n: A.cut }), t("work.cabina.cutAfter", { n: B.cut })],
    [t("work.cabina.budget"), A.budget != null ? euro(A.budget) : "—", B.budget != null ? euro(B.budget) : "—"],
    [t("work.cabina.stat.committed"), euro(A.ev.committed), euro(B.ev.committed)],
    [
      t("work.cabina.stat.residual"),
      A.ev.residual != null ? euro(A.ev.residual) : "—",
      B.ev.residual != null ? euro(B.ev.residual) : "—",
    ],
    [
      t("work.cabina.cmp.inside"),
      t("work.cabina.stat.insideOf", { n: A.ev.insideCount, total }),
      t("work.cabina.stat.insideOf", { n: B.ev.insideCount, total }),
    ],
    [t("work.cabina.cmp.outside"), String(A.ev.outside.length), String(B.ev.outside.length)],
    [t("work.cabina.stat.overloaded"), teams(A), teams(B)],
    [t("work.cabina.stat.end"), A.ev.end ? date(A.ev.end) : "—", B.ev.end ? date(B.ev.end) : "—"],
  ];
  return (
    <div className="overflow-x-auto" data-cabina-compare>
      <table className="w-full border-collapse tabular">
        <caption className="sr-only">{t("work.cabina.cmp.caption")}</caption>
        <thead>
          <tr className="label h-9 text-left">
            <th scope="col" className="pr-3">
              <span className="sr-only">{t("work.cabina.cmp.metric")}</span>
            </th>
            <th scope="col" className="px-3">
              {A.label}
            </th>
            <th scope="col" className="px-3">
              {B.label}
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([k, x, y]) => (
            <tr key={k} className="border-b border-hair">
              <th scope="row" className="py-1.5 pr-3 text-left text-[12.5px] font-normal text-muted">
                {k}
              </th>
              <td className="px-3 py-1.5 font-mono text-[13px]">{x}</td>
              <td className="px-3 py-1.5 font-mono text-[13px]">{y}</td>
            </tr>
          ))}
          <tr className="border-b border-hair align-top">
            <th scope="row" className="py-1.5 pr-3 text-left text-[12.5px] font-normal text-muted">
              {t("work.cabina.cmp.diff")}
            </th>
            <td className="px-3 py-1.5 font-mono text-[12.5px]">
              {onlyA.length ? t("work.cabina.cmp.onlyHere", { keys: onlyA.join(", ") }) : "—"}
            </td>
            <td className="px-3 py-1.5 font-mono text-[12.5px]">
              {onlyB.length ? t("work.cabina.cmp.onlyHere", { keys: onlyB.join(", ") }) : "—"}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  );
}

export function MovePanel(props: {
  pending: Pending;
  reason: string;
  setReason: (s: string) => void;
  busy: boolean;
  error: unknown;
  /** La linea di taglio c'è e mostra già l'effetto dello spostamento. */
  hint?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const t = useT();
  const { pending } = props;
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-accent pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        props.onConfirm();
      }}
    >
      <p className="m-0">
        <span className="font-mono text-[12px] text-accent">{pending.item.key}</span>{" "}
        <span className="font-semibold">{pending.item.title}</span>{" "}
        {pending.to == null ? (
          t("budget.rank.move.auto")
        ) : (
          <>
            <Trans
              k="budget.rank.move.to"
              slots={{
                from: <span className="font-mono tabular">{pending.from}</span>,
                to: <span className="font-mono font-semibold tabular">{pending.to}</span>,
              }}
            />
            {props.hint && <span className="text-muted"> {t("budget.rank.move.cutHint")}</span>}
          </>
        )}
      </p>
      <label className="flex flex-col gap-1">
        <span className="label">{t("budget.rank.move.reason")}</span>
        <textarea
          className="field min-h-14"
          required
          autoFocus
          value={props.reason}
          onChange={(e) => props.setReason(e.target.value)}
        />
      </label>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={props.busy || !props.reason.trim()}>
          {t("budget.rank.move.confirm")}
        </button>
        <button type="button" className="btn" onClick={props.onCancel}>
          {t("common.cancel")}
        </button>
      </div>
      <ErrorNote error={props.error} />
    </form>
  );
}
