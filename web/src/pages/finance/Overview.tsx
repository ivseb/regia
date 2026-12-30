import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { financeApi, type Budget, type FinOverview, type WorkMoney, type YearMoney } from "../../api";
import { useT } from "../../i18n/react";
import { ConfidentialEntry } from "../../components/finance-ui";
import { Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { Field, Table, Td, Th, today } from "./finance-parts";
import { WorkFigures } from "./WorkFigures";
import { WorkBudgets } from "./WorkBudgets";

// Panoramica della Finanza: quanto resta libero nell'anno, che cosa va guardato e una riga per ogni lavoro. Richiesta e
// progetto stanno sulla stessa riga: i soldi sono gli stessi.

/** L'esercizio da mostrare: quello in corso, altrimenti il prossimo, altrimenti l'ultimo. */
export function currentYear(ov: FinOverview) {
  const day = today();
  const sorted = [...ov.fiscal_years].sort((a, b) => a.start_date.localeCompare(b.start_date));
  return (
    sorted.find((y) => y.start_date <= day && y.end_date >= day) ??
    sorted.find((y) => y.start_date > day) ??
    sorted.at(-1)
  );
}

export function OverviewTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const [chosen, setChosen] = useState("");
  const [open, setOpen] = useState("");
  const year = ov.fiscal_years.find((y) => y.id === chosen) ?? currentYear(ov);
  const money = useQuery({
    queryKey: ["finance", "works", year?.id ?? ""],
    queryFn: () => financeApi.works(year!.id),
    enabled: !!year,
  });
  const waiting = useQuery({
    queryKey: ["finance", "budgets", year?.id ?? "", "submitted"],
    queryFn: () => financeApi.budgets({ fiscal_year: year!.id }),
    enabled: !!year,
    select: (d) => d.items.filter((b) => b.status === "submitted" && b.kind !== "forecast"),
  });
  if (!year)
    return (
      <p className="m-0 flex flex-wrap items-center gap-3">
        {t("money.overview.noYear")}
        {ov.can_write && (
          <Link to="/finance" search={{ tab: "structure" }} className="btn btn-primary no-underline">
            {t("money.overview.createYear")}
          </Link>
        )}
      </p>
    );
  const show = (key: string) => {
    setOpen(key);
    requestAnimationFrame(() => {
      const row = document.getElementById(`lavoro-${key}`);
      row?.scrollIntoView({ block: "center" });
      row?.querySelector("button")?.focus();
    });
  };
  const y = money.data;
  return (
    <div className="flex max-w-5xl flex-col gap-6">
      {ov.fiscal_years.length > 1 && (
        <Field label={t("money.overview.year")}>
          <Select
            className="field w-auto"
            value={year.id}
            onChange={(e) => {
              setChosen(e.target.value);
              setOpen("");
            }}
          >
            {ov.fiscal_years.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </Select>
        </Field>
      )}
      <ErrorNote error={money.error} />
      {money.isPending && <Loading />}
      {y && (
        <>
          <YearBar y={y} canWrite={ov.can_write} />
          <ToLookAt y={y} waiting={waiting.data ?? []} onShow={show} />
          <Works ov={ov} y={y} open={open} onOpen={setOpen} />
        </>
      )}
    </div>
  );
}

const PARTS = [
  ["spent", "bg-fg"],
  ["ordered", "bg-muted"],
  ["toSpend", "bg-accent"],
  ["pending", "bg-flag"],
  ["free", "bg-hair"],
] as const;

/** «Nel 2027 restano liberi 210.000 € su 1.500.000 €», con la barra e le cinque parti. */
function YearBar({ y, canWrite }: { y: YearMoney; canWrite: boolean }) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, y.currency);
  const amount = {
    spent: y.spent_cents,
    ordered: y.ordered_cents,
    toSpend: y.to_spend_cents,
    pending: y.pending_cents,
    free: y.free_cents ?? 0,
  };
  const over = y.free_cents != null && y.free_cents < 0;
  const parts = PARTS.filter(([k]) => (k === "free" ? y.free_cents != null && !over : true));
  const total = Math.max(
    1,
    parts.reduce((n, [k]) => n + Math.max(0, amount[k]), 0),
  );
  return (
    <section className="flex flex-col gap-3" aria-label={t("money.overview.year")} data-testid="anno-soldi">
      <h2 className={`m-0 text-[22px] leading-tight font-bold ${over ? "text-danger" : ""}`}>
        {y.free_cents == null
          ? t("money.overview.noEnvelope", { year: y.fiscal_year })
          : t(over ? "money.overview.overHead" : "money.overview.freeHead", {
              year: y.fiscal_year,
              free: eur(Math.abs(y.free_cents)),
              total: eur(y.envelope_cents ?? 0),
            })}
      </h2>
      {y.envelope_cents == null && canWrite && (
        <Link to="/budget" className="btn btn-primary self-start no-underline">
          {t("money.overview.decide")}
        </Link>
      )}
      <div
        className="flex h-4 w-full overflow-hidden rounded-[3px] bg-hair"
        role="img"
        aria-label={parts.map(([k]) => `${t(`money.part.${k}`)} ${eur(amount[k])}`).join(", ")}
      >
        {parts.map(([k, color]) => (
          <span key={k} className={color} style={{ width: `${(Math.max(0, amount[k]) / total) * 100}%` }} />
        ))}
      </div>
      <dl className="m-0 grid grid-cols-2 gap-x-5 gap-y-3 sm:grid-cols-3 lg:grid-cols-5">
        {parts.map(([k, color]) => (
          <div key={k} className="flex flex-col">
            <dt className="flex items-center gap-1.5 text-[12.5px]">
              <span
                aria-hidden="true"
                className={`inline-block h-2.5 w-2.5 rounded-[2px] border border-hair ${color}`}
              />
              {t(`money.part.${k}`)}
            </dt>
            <dd className="m-0 text-[17px] font-bold tabular">{eur(amount[k])}</dd>
            <dd className="m-0 text-[12px] text-muted">{t(`money.partHint.${k}`)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/** Ciò che chiede un occhio: lavori oltre il budget, spese senza budget, budget che aspettano una firma. */
function ToLookAt({ y, waiting, onShow }: { y: YearMoney; waiting: Budget[]; onShow: (key: string) => void }) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, y.currency);
  const visible = y.works.filter((w) => !w.restricted);
  const over = visible.filter((w) => w.approved_cents > 0 && w.left_cents < 0);
  const uncovered = visible.filter((w) => w.approved_cents === 0 && w.spent_cents + w.ordered_cents > 0);
  const mine = waiting.filter((b) => !b.restricted);
  if (!over.length && !uncovered.length && !mine.length) return null;
  const row = (key: string, name: string, text: string, bad: boolean) => (
    <li key={key} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b border-hair py-2">
      <span>
        <strong>{name}</strong> <span className={bad ? "font-semibold text-danger" : ""}>{text}</span>
      </span>
      <button
        type="button"
        className="btn"
        aria-label={t("money.overview.lookOf", { name })}
        onClick={() => onShow(key)}
      >
        {t("money.overview.look")}
      </button>
    </li>
  );
  const workOf = (b: Budget) => y.works.find((w) => [w.element_key, w.budget_key].includes(b.element_key));
  return (
    <section className="flex flex-col" data-testid="da-guardare">
      <SectionTitle>{t("money.overview.toLook")}</SectionTitle>
      <ul className="m-0 list-none p-0">
        {over.map((w) =>
          row(w.element_key, w.element_title, t("money.overview.isOver", { by: eur(-w.left_cents) }), true),
        )}
        {uncovered.map((w) =>
          row(
            w.element_key,
            w.element_title,
            t("money.overview.isUncovered", { amount: eur(w.spent_cents + w.ordered_cents) }),
            true,
          ),
        )}
        {mine.map((b) => {
          const w = workOf(b);
          return row(
            w?.element_key ?? b.element_key,
            w?.element_title ?? b.element_title,
            t("money.overview.isWaiting", { amount: eur(b.total_cents) }),
            false,
          );
        })}
      </ul>
    </section>
  );
}

function Works(p: { ov: FinOverview; y: YearMoney; open: string; onOpen: (key: string) => void }) {
  const t = useT();
  const { y } = p;
  const eur = (v: number) => moneyExact(v, y.currency);
  const cells = (w: WorkMoney) => (
    <>
      <Td right hide="hidden sm:table-cell" className="whitespace-nowrap">
        {w.approved_cents ? eur(w.approved_cents) : <span className="text-muted">{t("money.none")}</span>}
        {w.pending_cents > 0 && (
          <span className="block text-[12px] text-muted">
            {t(w.approved_cents ? "money.overview.becomes" : "money.overview.pendingOf", {
              amount: eur(w.pending_cents),
            })}
          </span>
        )}
      </Td>
      <Td right hide="hidden sm:table-cell">
        {eur(w.ordered_cents)}
      </Td>
      <Td right hide="hidden sm:table-cell">
        {eur(w.spent_cents)}
      </Td>
      <Td right className={`font-semibold whitespace-nowrap ${w.left_cents < 0 ? "text-danger" : ""}`}>
        {w.left_cents < 0 ? t("money.overBy", { amount: eur(-w.left_cents) }) : eur(w.left_cents)}
      </Td>
    </>
  );
  return (
    <section className="flex flex-col gap-2" data-testid="lavori">
      <SectionTitle>{t("money.overview.works")}</SectionTitle>
      <p className="m-0 text-[13px] text-muted">
        {t(y.works.length ? "money.overview.worksHelp" : "money.overview.noWorks")}
      </p>
      {y.works.length > 0 && (
        <Table
          head={
            <>
              <Th>{t("money.overview.work")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("money.word.approved")}
              </Th>
              <Th right hide="hidden sm:table-cell">
                {t("money.word.ordered")}
              </Th>
              <Th right hide="hidden sm:table-cell">
                {t("money.word.spent")}
              </Th>
              <Th right>{t("money.word.left")}</Th>
            </>
          }
        >
          {y.works.flatMap((w, i) => {
            const key = w.element_key;
            const isOpen = !!key && p.open === key;
            return [
              <tr key={key || i} id={key ? `lavoro-${key}` : undefined} className="border-t border-hair">
                <Td>
                  {w.restricted ? (
                    <ConfidentialEntry />
                  ) : (
                    <button
                      type="button"
                      className="text-left font-semibold text-accent max-md:min-h-11"
                      aria-expanded={isOpen}
                      onClick={() => p.onOpen(isOpen ? "" : key)}
                    >
                      <span aria-hidden="true" className={`mr-1.5 inline-block ${isOpen ? "rotate-90" : ""}`}>
                        ›
                      </span>
                      {w.element_title}
                    </button>
                  )}
                </Td>
                {cells(w)}
              </tr>,
              isOpen && (
                <tr key={`${key}-open`}>
                  <Td colSpan={5} className="pb-4">
                    <WorkDetail ov={p.ov} y={y} w={w} />
                  </Td>
                </tr>
              ),
            ];
          })}
        </Table>
      )}
    </section>
  );
}

/** Il lavoro aperto: i cinque numeri, chi paga, i budget chiesti e ciò che si può fare. */
function WorkDetail({ ov, y, w }: { ov: FinOverview; y: YearMoney; w: WorkMoney }) {
  const t = useT();
  // Finché nessuno ha chiesto o usato soldi, un'area che paga non serve ancora.
  const money = w.approved_cents || w.pending_cents || w.ordered_cents || w.spent_cents;
  return (
    <div className="flex flex-col gap-4 border-l-2 border-accent bg-side/50 px-4 py-3" data-testid="lavoro-aperto">
      <WorkFigures w={w} currency={y.currency} />
      {(w.areas || !!money) && (
        <p className="m-0 text-[13px]">
          {w.areas ? t("money.overview.paidBy", { areas: w.areas }) : t("money.overview.paidByNobody")}
        </p>
      )}
      <WorkBudgets ov={ov} yearId={y.fiscal_year_id} w={w} />
      <p className="m-0 flex flex-wrap gap-2">
        <Link to="/finance" search={{ tab: "costs", request: w.element_key }} className="btn no-underline">
          {t("money.overview.ordersAndInvoices")}
        </Link>
        <Link to="/e/$key" params={{ key: w.element_key }} className="btn no-underline">
          {t(w.is_project ? "money.overview.openProject" : "money.overview.openRequest")}
        </Link>
      </p>
    </div>
  );
}
