import { api, financeApi, type Budget, type FinOverview } from "../../api";
import { moneyExact } from "../../lib/money";
import { Select } from "../../components/select";
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { ConfidentialEntry } from "../../components/finance-ui";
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
  const el = useQuery({
    queryKey: ["element", richiesta],
    queryFn: () => api.element(richiesta),
    retry: false,
  });
  const project = el.data?.element.type === "project";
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
              <Link to="/e/$key" params={{ key: richiesta }} className="text-[13px] text-accent underline">
                {t(project ? "budgetVersions.backProject" : "budgetVersions.back")}
              </Link>
            }
          >
            {t("budgetVersions.title", { year: fy.name, title: el.data?.element.title ?? richiesta })}
          </SectionTitle>
          <ErrorNote error={budgets.error} />
          {budgets.data?.items.length === 0 && !ov.can_write && (
            <p className="m-0 text-muted">{t("budgetVersions.empty")}</p>
          )}
          {!!budgets.data?.items.length && (
            <VersionTable
              items={budgets.data.items}
              cur={cur}
              selected={selected}
              onSelect={(id) => setSelected(selected === id ? null : id)}
            />
          )}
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
          {ov.can_write && budgets.data && !budgets.data.items.some((b) => b.kind !== "forecast") && (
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
      {fy && <LineMoves key={`${fy.id}-${richiesta}`} ov={ov} fyID={fy.id} budgets={budgets.data?.items ?? []} />}
    </>
  );
}

function VersionTable({
  items,
  cur,
  selected,
  onSelect,
}: {
  items: Budget[];
  cur: string;
  selected: string | null;
  onSelect: (id: string) => void;
}) {
  const t = useT();
  const moved = items.some((b) => b.effective_cents !== b.total_cents);
  return (
    <Table
      cards
      head={
        <>
          <Th>{t("budgetVersions.version")}</Th>
          <Th>{t("budget.fin.stato")}</Th>
          <Th right>{t("budget.fin.totale")}</Th>
          {moved && <Th right>{t("budgetVersions.after")}</Th>}
          <Th hide="hidden md:table-cell">{t("budget.fin.approvedBy")}</Th>
        </>
      }
    >
      {items.map((b) => (
        <tr key={b.id} className={`border-b border-hair ${selected === b.id ? "bg-sel" : ""}`}>
          <Td>
            {b.restricted ? (
              <ConfidentialEntry />
            ) : (
              <button
                type="button"
                className="touch-44 text-left text-accent underline"
                aria-expanded={selected === b.id}
                onClick={() => onSelect(b.id)}
              >
                {t(b.kind === "forecast" ? "budgetVersions.forecastN" : "budgetVersions.budgetN", { n: b.version })}
              </button>
            )}
          </Td>
          <Td>
            <Status s={b.status} />
            <OutcomeTag b={b as WithOutcome} />
          </Td>
          <Td right>
            <span className="mr-2 text-muted md:hidden">{t("budget.fin.totale")}</span>
            {moneyExact(b.total_cents, cur)}
          </Td>
          {moved && (
            <Td right>
              <span className="mr-2 text-muted md:hidden">{t("budgetVersions.after")}</span>
              {moneyExact(b.effective_cents, cur)}
            </Td>
          )}
          <Td hide="hidden md:table-cell">{b.approved_by ? `${b.approved_by}, ${date(b.approved_at)}` : "—"}</Td>
        </tr>
      ))}
    </Table>
  );
}
