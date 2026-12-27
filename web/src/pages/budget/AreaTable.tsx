import { useState } from "react";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { amountText } from "../../lib/money";
import { Table, Td, Th } from "../finance/finance-parts";
import { pasteDown, type AreaRow, type AreaSums, type AreaTexts } from "./areas-model";
import { mny } from "./budget-ui";

/** Oltre questo numero di righe la tabella si apre con le sole aree in cima e quelle che hanno già un importo sotto. */
const MANY_ROWS = 40;

/**
 * La tabella in cui si divide un budget: l'organigramma con un importo scrivibile per unità. Un campo vuoto con unità sotto
 * vale la loro somma, e la si legge in grigio nel campo.
 */
export function AreaTable({
  rows,
  texts,
  onTexts,
  sums,
  natures,
  onNature,
  cur,
  firstColumn,
}: {
  rows: AreaRow[];
  texts: AreaTexts;
  onTexts: (changed: AreaTexts) => void;
  sums: AreaSums;
  /** Il tipo di spesa di ogni unità; null se non lo si distingue. */
  natures: Record<string, string> | null;
  onNature: (unit: string, nature: string) => void;
  cur: string;
  firstColumn: string;
}) {
  const t = useT();
  const parents = new Set(rows.map((r) => r.parent));
  const [closed, setClosed] = useState<Set<string>>(() => {
    if (rows.length <= MANY_ROWS) return new Set();
    const used = new Set(rows.filter((r) => r.saved > 0).map((r) => r.parent));
    return new Set(rows.filter((r) => parents.has(r.unit) && !used.has(r.unit)).map((r) => r.unit));
  });
  const hidden = new Set<string>();
  for (const r of rows) if (r.parent && (closed.has(r.parent) || hidden.has(r.parent))) hidden.add(r.unit);
  const shown = rows.filter((r) => !hidden.has(r.unit));
  const toggle = (unit: string) =>
    setClosed((c) => {
      const next = new Set(c);
      if (!next.delete(unit)) next.add(unit);
      return next;
    });
  const nested = rows.some((r) => r.depth > 0);
  return (
    <Table
      head={
        <>
          <Th>{firstColumn}</Th>
          <Th right>{t("budgetAreas.col.amount")}</Th>
          {natures && <Th hide="hidden md:table-cell">{t("budgetAreas.col.nature")}</Th>}
          {nested && (
            <Th right hide="hidden sm:table-cell">
              {t("budgetAreas.col.left")}
            </Th>
          )}
        </>
      }
    >
      {shown.map((r) => {
        const parent = parents.has(r.unit);
        const left = sums.left.get(r.unit);
        return (
          <tr key={r.unit} data-area={r.name} className="border-b border-hair">
            <Td>
              <span className="flex items-start gap-1" style={{ paddingLeft: `${r.depth * 1.1}rem` }}>
                {parent ? (
                  <button
                    type="button"
                    className="relative w-4 shrink-0 text-muted after:absolute after:-inset-3.5 after:content-['']"
                    aria-expanded={!closed.has(r.unit)}
                    aria-label={t(closed.has(r.unit) ? "budgetAreas.showBelow" : "budgetAreas.hideBelow", {
                      area: r.name,
                    })}
                    onClick={() => toggle(r.unit)}
                  >
                    <span aria-hidden="true" className={`inline-block ${closed.has(r.unit) ? "" : "rotate-90"}`}>
                      ›
                    </span>
                  </button>
                ) : (
                  nested && <span className="w-4 shrink-0" />
                )}
                <span className="flex min-w-0 flex-col">
                  <span className={parent ? "font-semibold" : ""}>{r.name}</span>
                  <span className="text-[12px] text-muted">{r.manager ?? t("budgetAreas.noManager")}</span>
                  {left !== undefined && nested && (
                    <span className="text-[12px] sm:hidden">
                      <Left cents={left} cur={cur} named />
                    </span>
                  )}
                </span>
              </span>
            </Td>
            <Td right>
              <span className="inline-flex flex-col items-end">
                <MoneyInput
                  className="w-32 sm:w-40"
                  aria-label={t("budgetAreas.amountOf", { area: r.name })}
                  placeholder={parent ? amountText(sums.amount.get(r.unit)) || "0" : "0"}
                  value={texts[r.unit] ?? ""}
                  onValue={(v) => onTexts({ [r.unit]: v })}
                  onPaste={(e) => {
                    const many = pasteDown(e.clipboardData.getData("text"), shown, r.unit);
                    if (!many) return;
                    e.preventDefault();
                    onTexts(many);
                  }}
                />
              </span>
            </Td>
            {natures && (
              <Td hide="hidden md:table-cell">
                {!parent && (
                  <Select
                    className="field w-auto"
                    aria-label={t("budgetAreas.natureOf", { area: r.name })}
                    value={natures[r.unit] ?? ""}
                    onChange={(e) => onNature(r.unit, e.target.value)}
                  >
                    <option value="">{t("budgetAreas.nature.none")}</option>
                    <option value="capex">{t("budgetAreas.nature.capex")}</option>
                    <option value="opex">{t("budgetAreas.nature.opex")}</option>
                  </Select>
                )}
              </Td>
            )}
            {nested && (
              <Td right hide="hidden sm:table-cell">
                {left !== undefined && <Left cents={left} cur={cur} />}
              </Td>
            )}
          </tr>
        );
      })}
    </Table>
  );
}

/** «Tutto diviso», «40.000 €» o «5.000 € di troppo»; `named` dove la colonna che lo intitola non si vede. */
function Left({ cents, cur, named = false }: { cents: number; cur: string; named?: boolean }) {
  const t = useT();
  if (cents === 0) return <span className="text-muted">{t("budgetAreas.allDivided")}</span>;
  if (cents > 0)
    return (
      <span className="text-flag">
        {named ? t("budgetAreas.stillToDivide", { amount: mny(cents, cur) }) : mny(cents, cur)}
      </span>
    );
  return <span className="font-semibold text-danger">{t("budgetAreas.tooMuch", { amount: mny(-cents, cur) })}</span>;
}
