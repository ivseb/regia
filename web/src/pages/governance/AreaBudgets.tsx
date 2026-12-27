import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { portfolioApi, type AreaMoneyRow } from "../../api";
import { OptionSelect } from "../../components/select";
import { Gruppo } from "../../components/tidy";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Field, mny, periodOptions } from "../budget/budget-ui";
import { Table, Td, Th } from "../finance/finance-parts";

/**
 * «Budget delle aree» nel Portafoglio: quanto ha ogni area e quanto le resta, in sola lettura. Il nome dell'area porta alla
 * graduatoria delle sue richieste. Si vede solo se nel periodo almeno un'area ha un budget assegnato.
 */
export function AreaBudgets() {
  const t = useT();
  const [chosen, setChosen] = useState("");
  const money = useQuery({
    queryKey: ["budget", "portfolio-areas", chosen],
    queryFn: () => portfolioApi.areas(chosen || undefined),
    placeholderData: keepPreviousData,
    retry: false,
  });
  if (money.error) return <ErrorNote error={money.error} />;
  if (!money.data?.items.length) return null;
  const { items, unassigned, currency, period_id } = money.data;
  const periods = periodOptions(money.data.periods);
  const eur = (v: number) => mny(v, currency);
  const over = items.filter((a) => a.free_cents < 0);
  return (
    <Gruppo
      id="portafoglio-aree"
      title={t("work.areas.title", { period: periods.find((p) => p.value === period_id)?.label ?? "" })}
      count={items.length || undefined}
      aperto
      testId="budget-aree"
      recap={
        over.length > 0 ? (
          <span className="font-semibold text-danger">
            {t("work.areas.over", { names: over.map((a) => a.label).join(", ") })}
          </span>
        ) : undefined
      }
    >
      {periods.length > 1 && (
        <Field label={t("budget.rank.area.period")} className="w-48 max-w-full">
          <OptionSelect value={period_id} onChange={setChosen} options={periods} />
        </Field>
      )}
      <p className="m-0 text-[13px] text-muted">{t("work.areas.help")}</p>
      <div className="max-w-4xl">
        <Table
          head={
            <>
              <Th>{t("budgetAreas.col.area")}</Th>
              <Th right>{t("budgetAreas.yr.assigned")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budgetAreas.yr.approved")}
              </Th>
              <Th right hide="hidden sm:table-cell">
                {t("budgetAreas.fig.pending")}
              </Th>
              <Th right>{t("budgetAreas.yr.free")}</Th>
            </>
          }
        >
          {items.map((a) => (
            <tr key={a.id} data-area={a.label} className="border-b border-hair">
              <Td>
                <Link
                  to="/control-room"
                  search={{ unit: a.unit_id, period: period_id }}
                  className="text-accent max-md:-my-3 max-md:inline-block max-md:py-3"
                  style={{ marginLeft: `${depthOf(a, items) * 1.1}rem` }}
                >
                  {a.label}
                </Link>
              </Td>
              <Td right>{eur(a.allocated_cents)}</Td>
              <Td right hide="hidden sm:table-cell">
                {eur(a.approved_cents)}
              </Td>
              <Td right hide="hidden sm:table-cell">
                {eur(a.pending_cents)}
              </Td>
              <Free cents={a.free_cents} currency={currency} />
            </tr>
          ))}
          {unassigned && (
            <tr className="border-t-2 border-rule font-semibold" data-area="non-assegnati">
              <Td>
                {t("budgetAreas.yr.unassigned")}
                {unassigned.allocated_cents > unassigned.free_cents && (
                  <span className="block text-[12px] font-normal text-muted">
                    {t("budgetAreas.yr.usedOutside", {
                      amount: eur(unassigned.allocated_cents - unassigned.free_cents),
                    })}
                  </span>
                )}
              </Td>
              <Td right>{eur(unassigned.allocated_cents)}</Td>
              <Td hide="hidden sm:table-cell" />
              <Td hide="hidden sm:table-cell" />
              <Free cents={unassigned.free_cents} currency={currency} />
            </tr>
          )}
        </Table>
      </div>
    </Gruppo>
  );
}

function Free({ cents, currency }: { cents: number; currency: string }) {
  const t = useT();
  return (
    <Td right className={`font-semibold ${cents < 0 ? "text-danger" : ""}`}>
      {cents < 0 ? t("budgetAreas.yr.over", { amount: mny(-cents, currency) }) : mny(cents, currency)}
    </Td>
  );
}

/** Quante aree dell'elenco contengono questa: il rientro della riga. */
function depthOf(a: AreaMoneyRow, items: AreaMoneyRow[]): number {
  const parent = a.parent_id && items.find((x) => x.id === a.parent_id);
  return parent ? depthOf(parent, items) + 1 : 0;
}
