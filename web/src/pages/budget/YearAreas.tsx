import { Fragment, useState } from "react";
import { Link } from "@tanstack/react-router";
import type { AllocationNode, BudgetPeriod } from "../../api";
import { Collapsible } from "../../components/Collapsible";
import { ConfidentialEntry } from "../../components/finance-ui";
import { useT } from "../../i18n/react";
import { Status, Table, Td, Th } from "../finance/finance-parts";
import { MoveMoney } from "./MoveMoney";
import { History, NodeDetails } from "./NodePanels";
import { mny } from "./budget-ui";

/** Quanto resta da dare: ciò che non è impegnato, meno ciò che aspetta una firma o è promesso a chi continua. */
const freeOf = (n: AllocationNode) => n.residual_cents - n.pending_cents - n.promised_cents;

/** Durante l'anno: i numeri del budget e, area per area, quanto è assegnato, approvato e libero. */
export function YearAreas({
  nodes,
  period,
  cur,
  finance,
  oneYear,
}: {
  nodes: AllocationNode[];
  period: BudgetPeriod;
  cur: string;
  finance: boolean;
  oneYear: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState("");
  const root = nodes.find((n) => n.kind === "root");
  const rows = nodes.filter((n) => n.kind !== "root" && !n.archived);
  const base = Math.min(...rows.map((n) => n.depth));
  // Ciò che non è assegnato lo usano anche i lavori senza area: il libero della riga è quel che resta del totale.
  const unassigned = root ? root.allocated_cents - root.distributed_cents : 0;
  const top = rows.filter((n) => n.depth === base).reduce((sum, n) => sum + freeOf(n), 0);
  const unassignedFree = root ? freeOf(root) - top : 0;
  return (
    <>
      {root && <Figures n={root} cur={cur} oneYear={oneYear} />}
      <section className="flex max-w-5xl flex-col gap-2" data-testid="aree-anno">
        <p className="m-0 text-[13px] text-muted">{t("budgetAreas.help.year")}</p>
        <Table
          head={
            <>
              <Th>{t("budgetAreas.col.area")}</Th>
              <Th right>{t("budgetAreas.yr.assigned")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budgetAreas.yr.approved")}
              </Th>
              <Th right>{t("budgetAreas.yr.free")}</Th>
              <Th hide="hidden md:table-cell">{t("budgetAreas.yr.used")}</Th>
            </>
          }
        >
          {rows.map((n) => (
            <Fragment key={n.id}>
              <tr data-area={n.label} className="border-b border-hair">
                <Td>
                  <span className="flex flex-col" style={{ paddingLeft: `${(n.depth - base) * 1.1}rem` }}>
                    {n.restricted ? (
                      <ConfidentialEntry />
                    ) : (
                      <button
                        type="button"
                        className={`text-left text-accent max-md:-my-2 max-md:min-h-11 ${n.children ? "font-semibold" : ""}`}
                        aria-expanded={open === n.id}
                        onClick={() => setOpen(open === n.id ? "" : n.id)}
                      >
                        <span aria-hidden="true" className={`mr-1.5 inline-block ${open === n.id ? "rotate-90" : ""}`}>
                          ›
                        </span>
                        {n.label}
                      </button>
                    )}
                    {n.children > 0 && n.allocated_cents > n.distributed_cents && (
                      <span className="pl-3 text-[12px] text-muted">
                        {t("budgetAreas.yr.toDivide", { amount: mny(n.allocated_cents - n.distributed_cents, cur) })}
                      </span>
                    )}
                    {n.kind === "fund" && <span className="pl-3 text-[12px] text-muted">{t("budgetFunds.row")}</span>}
                    {n.promised_cents > 0 && (
                      <span className="pl-3 text-[12px] text-muted">
                        {t("budgetFunds.row.promised", { amount: mny(n.promised_cents, cur) })}
                      </span>
                    )}
                  </span>
                </Td>
                <Td right>{mny(n.allocated_cents, cur)}</Td>
                <Td right hide="hidden sm:table-cell">
                  {mny(n.approved_cents, cur)}
                </Td>
                <Td right className={`font-semibold ${freeOf(n) < 0 ? "text-danger" : ""}`}>
                  {freeOf(n) < 0 ? t("budgetAreas.yr.over", { amount: mny(-freeOf(n), cur) }) : mny(freeOf(n), cur)}
                </Td>
                <Td hide="hidden md:table-cell">
                  <Used n={n} cur={cur} />
                </Td>
              </tr>
              {open === n.id && (
                <tr>
                  <Td colSpan={5} className="pb-4">
                    <AreaPanel n={n} nodes={nodes} period={period} cur={cur} finance={finance} />
                  </Td>
                </tr>
              )}
            </Fragment>
          ))}
          {root && (unassigned !== 0 || unassignedFree !== 0) && (
            <tr className="border-t-2 border-rule font-semibold" data-area="non-assegnati">
              <Td>
                <span className="flex flex-col">
                  {t("budgetAreas.yr.unassigned")}
                  {unassigned > unassignedFree && (
                    <span className="text-[12px] font-normal text-muted">
                      {t("budgetAreas.yr.usedOutside", { amount: mny(unassigned - unassignedFree, cur) })}
                    </span>
                  )}
                </span>
              </Td>
              <Td right>{mny(unassigned, cur)}</Td>
              <Td hide="hidden sm:table-cell" />
              <Td right className={unassignedFree < 0 ? "text-danger" : ""}>
                {unassignedFree < 0
                  ? t("budgetAreas.yr.over", { amount: mny(-unassignedFree, cur) })
                  : mny(unassignedFree, cur)}
              </Td>
              <Td hide="hidden md:table-cell" />
            </tr>
          )}
        </Table>
        <p className="m-0 hidden text-[12px] text-muted md:block">{t("budgetAreas.barHelp")}</p>
      </section>
    </>
  );
}

function Figures({ n, cur, oneYear }: { n: AllocationNode; cur: string; oneYear: boolean }) {
  const t = useT();
  const uncovered = Math.max(0, n.committed_cents - n.approved_cents);
  const over = freeOf(n) < 0;
  const figures: [string, number, boolean][] = [
    [t(oneYear ? "budgetAreas.envelopeYear" : "budgetAreas.envelopePeriod"), n.allocated_cents, false],
    [t("budgetAreas.fig.approved"), n.approved_cents, false],
    [t("budgetAreas.fig.pending"), n.pending_cents, false],
    ...(n.promised_cents ? [[t("budgetFunds.promises"), n.promised_cents, false] as [string, number, boolean]] : []),
    [t("budgetAreas.fig.uncovered"), uncovered, uncovered > 0],
    [t(over ? "budgetAreas.fig.over" : "budgetAreas.fig.free"), Math.abs(freeOf(n)), over],
  ];
  return (
    <dl className="m-0 flex flex-wrap gap-x-10 gap-y-3" data-testid="cifre-anno">
      {figures.map(([label, value, bad]) => (
        <div key={label}>
          <dt className="text-[12.5px]">{label}</dt>
          <dd className={`m-0 text-[20px] font-bold tabular ${bad ? "text-danger" : ""}`}>{mny(value, cur)}</dd>
        </div>
      ))}
    </dl>
  );
}

function Used({ n, cur }: { n: AllocationNode; cur: string }) {
  const t = useT();
  const total = Math.max(1, n.allocated_cents, n.committed_cents + n.pending_cents);
  return (
    <span
      role="img"
      className="mt-1.5 flex h-2 w-full min-w-28 overflow-hidden rounded-[2px] bg-hair"
      aria-label={t("budgetAreas.bar", {
        approved: mny(n.approved_cents, cur),
        pending: mny(n.pending_cents, cur),
        total: mny(n.allocated_cents, cur),
      })}
    >
      <span
        className={freeOf(n) < 0 ? "bg-danger" : "bg-fg"}
        style={{ width: `${(100 * n.committed_cents) / total}%` }}
      />
      <span className="bg-muted/60" style={{ width: `${(100 * n.pending_cents) / total}%` }} />
    </span>
  );
}

/** L'area aperta: chi usa i suoi soldi, le spese senza budget, altri soldi da portare qui e la storia degli importi. */
function AreaPanel({
  n,
  nodes,
  period,
  cur,
  finance,
}: {
  n: AllocationNode;
  nodes: AllocationNode[];
  period: BudgetPeriod;
  cur: string;
  finance: boolean;
}) {
  const t = useT();
  const budgets = (n.budgets ?? []).filter((b) => b.kind !== "forecast" && b.status !== "superseded");
  const uncovered = n.committed_cents - n.approved_cents;
  const canMove = period.status !== "closed" && (finance || n.can_edit || n.can_allocate);
  return (
    <div className="flex flex-col gap-4 border-l-2 border-accent bg-side/50 px-4 py-3" data-testid="area-aperta">
      <div className="flex flex-col gap-1 empty:hidden">
        {budgets.length > 0 && (
          <>
            <h4 className="m-0 text-[14px] font-bold">{t("budgetAreas.panel.uses", { area: n.label })}</h4>
            <ul className="m-0 list-none p-0">
              {budgets.map((b) => (
                <li key={b.id} className="flex flex-wrap items-baseline gap-x-4 gap-y-0.5 border-b border-hair py-1.5">
                  {b.restricted ? (
                    <ConfidentialEntry />
                  ) : (
                    <Link to="/e/$key" params={{ key: b.element_key }} className="min-w-0 flex-1 text-accent">
                      {b.element_title}
                    </Link>
                  )}
                  <strong className="ml-auto tabular">{mny(b.total_cents, cur)}</strong>
                  <Status s={b.status} />
                </li>
              ))}
            </ul>
          </>
        )}
        {uncovered > 0 && (
          <p className="m-0 font-semibold text-danger">
            {t("budgetAreas.panel.uncovered", { amount: mny(uncovered, cur) })}
          </p>
        )}
      </div>
      {canMove && <MoveMoney node={n} nodes={nodes} cur={cur} finance={finance} />}
      <Collapsible title={t("budgetAreas.panel.history")}>
        <History node={n} cur={cur} />
      </Collapsible>
      {finance && (
        <Collapsible title={t("budgetAreas.panel.options")}>
          <NodeDetails node={n} period={period} canFinance={finance} onDone={() => undefined} />
        </Collapsible>
      )}
    </div>
  );
}
