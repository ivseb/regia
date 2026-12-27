import { useState } from "react";
import { Link } from "@tanstack/react-router";
import type { BudgetTree } from "../../api";
import { ConfidentialEntry } from "../../components/finance-ui";
import { useT } from "../../i18n/react";
import { BudgetSource } from "./BudgetSource";
import { mny } from "./budget-ui";

/** I budget approvati che nessuna area paga: finché non si sceglie l'area pesano solo sul budget dell'anno. */
export function UnassignedBudgets({
  year,
  cur,
  finance,
}: {
  year: NonNullable<BudgetTree["year"]>;
  cur: string;
  finance: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState("");
  if (year.unassigned.length === 0) return null;
  return (
    <section className="ux-panel ux-wait flex max-w-3xl flex-col gap-1" data-testid="unassigned-budgets">
      <p className="m-0 font-semibold">
        {t("budgetAreas.unassigned.title", { amount: mny(year.unassigned_cents, cur) })}
      </p>
      <p className="m-0 text-[13px] text-muted">{t("budgetAreas.unassigned.help")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {year.unassigned.map((u) => (
          <li key={u.id} className="flex flex-col gap-1 border-b border-hair py-1.5">
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              {u.restricted ? (
                <ConfidentialEntry />
              ) : (
                <Link to="/e/$key" params={{ key: u.element_key }} className="min-w-0 flex-1 text-accent">
                  {u.element_title}
                </Link>
              )}
              <strong className="ml-auto tabular">{mny(u.total_cents, cur)}</strong>
              {finance && !u.restricted && (
                <button
                  type="button"
                  className="btn"
                  aria-expanded={open === u.id}
                  aria-label={t("budgetAreas.unassigned.chooseFor", { name: u.element_title })}
                  onClick={() => setOpen(open === u.id ? "" : u.id)}
                >
                  {t("budgetAreas.unassigned.choose")}
                </button>
              )}
            </span>
            {open === u.id && (
              <BudgetSource
                cur={cur}
                canWrite={finance}
                lines={[]}
                kind={u.kind}
                budget={{ id: u.id, status: "approved" }}
              />
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
