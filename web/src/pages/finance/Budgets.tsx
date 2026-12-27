import { financeApi, type FinOverview } from "../../api";
import { Select } from "../../components/select";
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { ConfidentialEntry, versionLabel, money } from "../../components/finance-ui";
import { Field, OutcomeTag, Status, Table, Td, Th, today, type WithOutcome } from "./finance-parts";
import { BudgetDetail } from "./BudgetDetail";
import { useBudgetGuide } from "./budget-guide";
import { NewBudget } from "./NewBudget";
import { LineMoves } from "./LineMoves";

/** I budget di una richiesta o di un progetto: versioni, bozza nuova e spostamenti tra le righe. */
export function BudgetTab({ ov, richiesta }: { ov: FinOverview; richiesta: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const current = ov.fiscal_years.find((f) => f.start_date <= today() && f.end_date >= today()) ?? ov.fiscal_years[0];
  const [fyID, setFY] = useState(current?.id ?? "");
  useEffect(() => {
    if (!fyID && current) setFY(current.id);
  }, [current, fyID]);
  const fy = ov.fiscal_years.find((f) => f.id === fyID);
  const [selected, setSelected] = useState<string | null>(null);
  // L'invio di «Crea e invia» non riuscito: la bozza è nata e si apre, con l'errore scritto lì.
  const [unsent, setUnsent] = useState<{ id: string; error: unknown } | null>(null);
  // Percorso guidato dalla richiesta: con «?request=» si apre l'esercizio giusto (quello del
  // budget già avviato, o del periodo di competenza della richiesta) e la bozza aperta o il modulo nuovo.
  const guide = useBudgetGuide(ov, richiesta);
  const guided = useRef("");
  useEffect(() => {
    // Una volta per richiesta: dopo, l'esercizio e la riga scelti a mano restano.
    if (!guide || guided.current === richiesta) return;
    guided.current = richiesta;
    if (guide.fiscalYearId) setFY(guide.fiscalYearId);
    setSelected(guide.openBudgetId);
  }, [guide, richiesta]);
  const budgets = useQuery({
    queryKey: ["finance", "budgets", fyID, richiesta],
    queryFn: () => financeApi.budgets({ fiscal_year: fyID, element: richiesta }),
    enabled: !!fyID,
  });
  return (
    <>
      {ov.fiscal_years.length > 1 && (
        <Field label={t("budget.fin.esercizio")}>
          <Select
            className="field w-auto self-start"
            value={fyID}
            onChange={(e) => {
              guided.current = richiesta; // la scelta vale anche se la proposta arriva dopo
              setFY(e.target.value);
              setSelected(null);
            }}
          >
            {ov.fiscal_years.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name} ({date(f.start_date)} – {date(f.end_date)})
              </option>
            ))}
          </Select>
        </Field>
      )}
      {ov.fiscal_years.length === 0 && (
        <p className="m-0">
          {t("budget.fin.noFiscalYearCreateOne")}{" "}
          <Link to="/finance" search={{ tab: "structure" }}>
            {t("budget.fin.newFiscalYear")}
          </Link>
        </p>
      )}

      {fy && (
        <section className="flex flex-col gap-3">
          <SectionTitle
            aside={
              <Link to="/finance" search={{}} className="text-[12px] text-accent underline">
                {t("budget.fin.allRequests")}
              </Link>
            }
          >
            {t("budget.fin.budgetOf", { name: fy.name })}
            {` · ${richiesta}`}
          </SectionTitle>
          <ErrorNote error={budgets.error} />
          <Table
            cards
            head={
              <>
                <Th>{t("budget.fin.elemento")}</Th>
                <Th>{t("budget.fin.versione")}</Th>
                <Th>{t("budget.fin.stato")}</Th>
                <Th right>{t("budget.fin.totale")}</Th>
                <Th right hide="hidden md:table-cell">
                  {t("budget.fin.withTransfers")}
                </Th>
                <Th hide="hidden xl:table-cell">{t("budget.fin.approvedBy")}</Th>
              </>
            }
            empty={budgets.data && budgets.data.items.length === 0 ? t("budget.fin.noBudgets") : undefined}
          >
            {budgets.data?.items.map((b) => (
              <tr
                key={b.id}
                className={
                  b.restricted
                    ? "border-b border-hair"
                    : `cursor-pointer border-b border-hair hover:bg-sel ${selected === b.id ? "bg-sel" : ""}`
                }
                onClick={b.restricted ? undefined : () => setSelected(selected === b.id ? null : b.id)}
              >
                <Td>
                  {b.restricted ? (
                    <ConfidentialEntry />
                  ) : (
                    <span className="flex min-w-0 flex-col">
                      <button
                        className="touch-44 self-start text-left font-mono text-[12px] text-accent"
                        aria-expanded={selected === b.id}
                      >
                        {b.element_key}
                      </button>
                      <span className="min-w-0 break-words">{b.element_title}</span>
                    </span>
                  )}
                </Td>
                <Td mono>
                  <span className="mr-2 font-sans text-muted md:hidden">{t("budget.fin.versione")}</span>
                  {versionLabel(b.version, b.kind)}
                </Td>
                <Td>
                  <Status s={b.status} />
                  <OutcomeTag b={b as WithOutcome} />
                </Td>
                <Td right mono>
                  <span className="mr-2 font-sans text-muted md:hidden">{t("budget.fin.totale")}</span>
                  {money(b.total_cents, cur)}
                </Td>
                <Td right mono hide="hidden md:table-cell">
                  {b.effective_cents !== b.total_cents ? money(b.effective_cents, cur) : "—"}
                </Td>
                <Td hide="hidden xl:table-cell">{b.approved_by ? `${b.approved_by} · ${date(b.approved_at)}` : "—"}</Td>
              </tr>
            ))}
          </Table>
          {selected && (
            <BudgetDetail
              key={selected}
              id={selected}
              ov={ov}
              unsent={unsent?.id === selected ? unsent.error : undefined}
              onClose={() => setSelected(null)}
              onSelect={setSelected}
            />
          )}
          {ov.can_write && (
            <NewBudget
              key={`${fy.id}-${richiesta}`}
              ov={ov}
              fyID={fy.id}
              richiesta={richiesta}
              startOpen={
                !!guide && !guide.openBudgetId && guide.fiscalYearId === fy.id && !guide.hasBudgetIn.includes(fy.id)
              }
              onCreated={(id, error) => {
                setSelected(id);
                setUnsent(error ? { id, error } : null);
              }}
            />
          )}
        </section>
      )}
      {fy && <LineMoves ov={ov} fyID={fy.id} budgets={budgets.data?.items ?? []} />}
    </>
  );
}
