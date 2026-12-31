import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, orgApi, type AllocationNode, type BudgetPeriod, type BudgetTree } from "../../api";
import { fundsApi } from "../../api/fundsApi";
import { FinanceTabs } from "../../components/FinanceTabs";
import { OptionSelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { ClosePeriod, UndoClose } from "./ClosePeriod";
import { DivideYear, type AreasSaved } from "./DivideYear";
import { Funds } from "./Funds";
import { MyArea } from "./MyArea";
import { Promises } from "./Promises";
import { ReleasePeriods } from "./ReleasePeriods";
import { TransferRules } from "./TransferRules";
import { Transfers } from "./Transfers";
import { UnassignedBudgets } from "./UnassignedBudgets";
import { YearAreas } from "./YearAreas";
import { previousPeriod } from "./areas-model";
import { Field, defaultPeriod, useCurrency } from "./budget-ui";

/**
 * «Aree»: Finanza divide il budget dell'anno, lo assegna e poi segue quanto ogni area ne usa; chi guida un'area ci trova
 * il suo budget e lo divide tra i reparti.
 */
export function AreasPage({ period }: { period?: string }) {
  const t = useT();
  const cur = useCurrency();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const finance = perms.includes("*") || perms.includes("finance.write");
  const periods = useQuery({ queryKey: ["budget", "periods"], queryFn: () => budgetApi.periods() });
  const list = periods.data?.items ?? [];
  const current = list.find((p) => p.id === period) ?? defaultPeriod(list);
  const tree = useQuery({
    queryKey: ["budget", "tree", current?.id ?? ""],
    queryFn: () => budgetApi.tree(current!.id),
    enabled: !!current,
  });
  const nodes = tree.data?.items ?? [];
  const mine = finance ? [] : topAreas(nodes);
  const title =
    mine.length === 1
      ? t("budgetAreas.titleMine", { area: mine[0].label })
      : current
        ? t("budgetAreas.title", { year: current.name })
        : t("budgetAreas.titleNone");
  return (
    <>
      <PageHeader path={t("budget.crumb.finance")} title={title} />
      <FinanceTabs active="areas" />
      <div className="flex flex-col gap-6 px-4 py-5 pb-10 md:px-7">
        <ErrorNote error={periods.error ?? tree.error} />
        {(periods.isPending || (current && tree.isPending)) && <Loading />}
        {periods.data && list.length === 0 && (
          <p className="m-0 flex flex-wrap items-center gap-3">
            {finance ? t("money.overview.noYear") : t("budgetAreas.notYours")}
            {finance && (
              <Link to="/finance" search={{ tab: "structure" }} className="btn btn-primary no-underline">
                {t("money.overview.createYear")}
              </Link>
            )}
          </p>
        )}
        {current && <PeriodPicker list={list} current={current} />}
        {current && tree.data && (
          <PeriodBody
            key={current.id}
            period={current}
            periods={list}
            tree={tree.data}
            mine={mine}
            cur={cur}
            finance={finance}
          />
        )}
      </div>
    </>
  );
}

/** Le aree che chi guarda guida: quelle più in alto tra le visibili in cui può dividere. */
function topAreas(nodes: AllocationNode[]) {
  const ids = new Set(nodes.map((n) => n.id));
  return nodes.filter((n) => n.org_unit_id && n.can_allocate && (!n.parent_id || !ids.has(n.parent_id)));
}

/** Esercizio e periodo: ciascuno si sceglie solo se ce n'è più d'uno. */
function PeriodPicker({ list, current }: { list: BudgetPeriod[]; current: BudgetPeriod }) {
  const t = useT();
  const navigate = useNavigate();
  const go = (id: string) => navigate({ to: "/budget", search: { period: id } });
  const years = [...new Map(list.map((p) => [p.fiscal_year_id, p.fiscal_year]))];
  const inYear = list.filter((p) => p.fiscal_year_id === current.fiscal_year_id);
  if (years.length < 2 && inYear.length < 2) return null;
  return (
    <div className="flex flex-wrap items-end gap-x-6 gap-y-3">
      {years.length > 1 && (
        <Field label={t("budgetAreas.year")} className="w-44">
          <OptionSelect
            value={current.fiscal_year_id}
            onChange={(v) => {
              const first = defaultPeriod(list.filter((p) => p.fiscal_year_id === v));
              if (first) go(first.id);
            }}
            options={years.map(([value, label]) => ({ value, label }))}
          />
        </Field>
      )}
      {inYear.length > 1 && (
        <Field label={t("budgetAreas.period")} className="w-56">
          <OptionSelect
            value={current.id}
            onChange={go}
            options={inYear.map((p) => ({
              value: p.id,
              label: p.name,
              detail: t(`budget.period.status.${p.status}`),
            }))}
          />
        </Field>
      )}
    </div>
  );
}

function PeriodBody({
  period,
  periods,
  tree,
  mine,
  cur,
  finance,
}: {
  period: BudgetPeriod;
  periods: BudgetPeriod[];
  tree: BudgetTree;
  mine: AllocationNode[];
  cur: string;
  finance: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const units = useQuery({
    queryKey: ["org", "units", "budget"],
    queryFn: () => orgApi.units({ limit: 1000 }),
    enabled: finance || mine.length > 0,
  });
  const funds = useQuery({
    queryKey: ["budget", "funds", period.id],
    queryFn: () => fundsApi.ofPeriod(period.id),
  });
  const [saved, setSaved] = useState<AreasSaved | null>(null);
  const [changing, setChanging] = useState(false);
  const nodes = tree.items;
  const oneYear = periods.filter((p) => p.fiscal_year_id === period.fiscal_year_id).length === 1;
  const draft = period.status === "planning";
  const areas = nodes.filter((n) => n.kind !== "root" && !n.archived);
  const onSaved = (r: AreasSaved) => {
    setSaved(r);
    setChanging(false);
    for (const k of ["budget", "finance", "ranking", "todo", "todo-count"]) qc.invalidateQueries({ queryKey: [k] });
  };
  const dividing = finance && (draft || (period.status === "open" && (changing || areas.length === 0)));
  if (finance && units.data && units.data.items.length === 0)
    return (
      <p className="m-0 flex flex-wrap items-center gap-3">
        {t("budgetAreas.noAreas")}
        <Link to="/settings/organization" className="btn btn-primary no-underline">
          {t("budgetAreas.toOrg")}
        </Link>
      </p>
    );
  return (
    <>
      {saved && <Saved r={saved} />}
      <ErrorNote error={units.error ?? funds.error} />
      {period.status === "closed" && (
        <p className="m-0 text-muted" data-testid="period-closed-note">
          {t("budgetAreas.closed", { date: fmtDate(period.closed_at ?? period.end_date) })}
        </p>
      )}
      {!finance && areas.length === 0 && (
        <p className="m-0 max-w-[70ch] text-muted">{t(draft ? "budgetAreas.draftOnly" : "budgetAreas.notYours")}</p>
      )}
      {funds.data && <Promises items={funds.data.promises} cur={cur} canManage={funds.data.can_manage} />}
      {dividing && units.data && funds.data && (
        <DivideYear
          period={period}
          previous={previousPeriod(periods, period)}
          units={units.data.items}
          nodes={nodes}
          funds={funds.data}
          cur={cur}
          oneYear={oneYear}
          onSaved={onSaved}
          onCancel={changing ? () => setChanging(false) : undefined}
        />
      )}
      {units.data &&
        mine.map((n) => (
          <MyArea
            key={n.id}
            node={n}
            nodes={nodes}
            units={units.data.items}
            period={period}
            cur={cur}
            onSaved={onSaved}
          />
        ))}
      {tree.year && !draft && <UnassignedBudgets year={tree.year} cur={cur} finance={finance} />}
      {!dividing && areas.length > 0 && (
        <>
          <YearAreas nodes={nodes} period={period} cur={cur} finance={finance} oneYear={oneYear} />
          {finance && period.status === "open" && (
            <button type="button" className="btn self-start" onClick={() => setChanging(true)}>
              {t("budgetAreas.change")}
            </button>
          )}
        </>
      )}
      {!dividing && funds.data && !draft && (
        <>
          <Funds data={funds.data} cur={cur} nodes={period.status === "open" ? nodes : undefined} />
          {finance && <ReleasePeriods plan={funds.data.release} canManage={funds.data.can_manage} />}
        </>
      )}
      {!draft && areas.length > 0 && <Transfers period={period} cur={cur} />}
      {finance && !draft && <TransferRules cur={cur} />}
      {finance && !draft && <PeriodEnd period={period} cur={cur} />}
    </>
  );
}

/** Che cosa è successo salvando: chi riceve l'avviso e quali aree non hanno nessuno da avvisare. */
function Saved({ r }: { r: AreasSaved }) {
  const t = useT();
  const many = r.notified.length > 4;
  const names = r.notified.join(", ");
  return (
    <div role="status" className="flex flex-col gap-1" data-testid="aree-salvate">
      <p className="m-0 font-semibold text-ok">
        {r.period.status === "planning"
          ? t("budgetAreas.saved")
          : [
              t(r.assigned ? "budgetAreas.assigned" : "budgetAreas.savedOpen"),
              many
                ? t("budgetAreas.toldMany", { count: r.notified.length })
                : names && t(r.notified.length === 1 ? "budgetAreas.toldOne" : "budgetAreas.told", { names }),
            ]
              .filter(Boolean)
              .join(" ")}
      </p>
      {r.without_manager.length > 0 && (
        <p className="m-0 text-flag">{t("budgetAreas.notTold", { names: r.without_manager.join(", ") })}</p>
      )}
    </div>
  );
}

/** La chiusura del periodo, e il suo annullamento finché si può. */
function PeriodEnd({ period, cur }: { period: BudgetPeriod; cur: string }) {
  const t = useT();
  const [closing, setClosing] = useState(false);
  // Il riepilogo della chiusura resta finché la persona non lo chiude.
  if (closing) return <ClosePeriod period={period} cur={cur} onClose={() => setClosing(false)} />;
  if (period.status === "closed") return <UndoClose period={period} />;
  return (
    <button type="button" className="btn self-start" onClick={() => setClosing(true)}>
      {t(period.status === "closing" ? "budgetAreas.end.continue" : "budgetAreas.end.close")}
    </button>
  );
}
