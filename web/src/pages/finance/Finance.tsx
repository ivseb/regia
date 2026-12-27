import { DecisionPath } from "../approvals/DecisionPath";
import { call } from "../../api";
import { EntitySelect, Select } from "../../components/select";
import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  financeApi,
  type Budget,
  type BudgetKind,
  type CostCategory,
  type CostFilter,
  type ExchangeRate,
  type FinOverview,
  type FiscalYear,
  type FundingSource,
  type FinOverviewBudget,
  type ImportMapping,
  type ImportRun,
  type ImportTarget,
  type LineInput,
  type Rate,
  type BudgetOverrun,
} from "../../api";
import { fmtDate, fmtDuration, fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { LatestChanges } from "../../configHub/LatestChanges";
import { SubmitError } from "../approvals/SubmitError";
import { ErrorNote, SectionTitle, date, euroRange, useModuleDraft, useSingleSubmission } from "../../components/ui";
import { BudgetSettingsForm } from "../budget/BudgetSettingsForm";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { BudgetSource, NO_NODE, type SourceLine } from "../budget/BudgetSource";
import { moneyExact } from "../../lib/money";
import {
  METHOD_KEYS,
  SOURCE_KEYS,
  SCurve,
  ConfidentialEntry,
  centsToInput,
  fmtMonth,
  versionLabel,
  methodLabel,
  money,
  parseMoney,
  pct,
  ratio,
  sourceLabel,
  statusLabel,
} from "../../components/finance-ui";
import { FinanceTabs, subTabActive, subTabClass } from "../../components/portfolio-ui";
import { WithdrawApproval } from "../approvals/WithdrawApproval";
import { OpenApproval, BudgetChiDecide } from "../budget/BudgetChiDecide";
import { COST_TYPES, ElementPick } from "../budget/ElementPick";
import { Markdown } from "../../components/markdown";

// Pagina Finanza (docs/development/demand.md §9-10): esercizi, budget e trasferimenti;
// voci di costo con filtri; import CSV in due tempi; tariffe e ore; earned value; struttura.
// Solo per chi ha finance.read; le modifiche chiedono finance.write (il server verifica).

export type FinTab = "budget" | "costs" | "import" | "rates" | "ev" | "structure";
const TABS: FinTab[] = ["budget", "costs", "import", "rates", "ev", "structure"];

export function Finance({ tab, richiesta }: { tab: FinTab; richiesta?: string }) {
  const t = useT();
  const ov = useQuery({ queryKey: ["finance", "overview"], queryFn: financeApi.overview, retry: false });
  // Le tariffe servono solo a dare un costo alle ore: a timesheet spento la scheda non c'è.
  const hoursOn = moduleOn(useMe().data, "timesheet");
  const active = tab === "rates" && !hoursOn ? "budget" : tab;
  const forbidden = ov.error instanceof ApiError && ov.error.status === 403;
  return (
    <>
      <PageHeader path={t("budget.crumb.finance")} title={t("budget.finance.title")} />
      <FinanceTabs
        sub={
          <div role="tablist" aria-label={t("budget.fin.sezione")} className="flex shrink-0 items-end gap-x-5">
            {TABS.filter((k) => k !== "rates" || hoursOn).map((k) => (
              <Link
                key={k}
                to="/finance"
                search={{ tab: k === "budget" ? undefined : k, request: richiesta }}
                role="tab"
                aria-selected={active === k}
                activeOptions={subTabActive}
                className={subTabClass(active === k)}
              >
                {t(`budget.fin.tab.${k}`)}
              </Link>
            ))}
          </div>
        }
      />
      <div className="flex flex-col gap-6 px-4 py-5 md:px-7">
        {forbidden ? <p className="text-muted">{t("budget.fin.forbidden")}</p> : <ErrorNote error={ov.error} />}
        {ov.data && active === "budget" && <BudgetTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "costs" && <CostsTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "import" && <ImportTab ov={ov.data} />}
        {ov.data && active === "rates" && <RatesTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "ev" && <EVTab ov={ov.data} richiesta={richiesta} />}
        {ov.data && tab === "structure" && <StructureTab ov={ov.data} />}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// Pezzi comuni
// ---------------------------------------------------------------------

function Field({ label, children, wide }: { label: string; children: ReactNode; wide?: boolean }) {
  return (
    <label className={`flex min-w-0 flex-col gap-1 ${wide ? "sm:col-span-2" : ""}`}>
      <span className="label text-muted">{label}</span>
      {children}
    </label>
  );
}

function Th({ children, right, hide }: { children?: ReactNode; right?: boolean; hide?: string }) {
  return (
    <th
      scope="col"
      className={`border-b-2 border-rule px-2 py-1.5 first:pl-0 ${right ? "text-right" : "text-left"} ${hide ?? ""}`}
    >
      {children}
    </th>
  );
}

function Td({
  children,
  right,
  mono,
  hide,
  className,
  colSpan,
}: {
  children?: ReactNode;
  right?: boolean;
  mono?: boolean;
  hide?: string;
  className?: string;
  colSpan?: number;
}) {
  return (
    <td
      colSpan={colSpan}
      className={`px-2 py-1.5 align-top first:pl-0 ${right ? "text-right" : ""} ${mono ? "font-mono" : ""} ${hide ?? ""} ${className ?? ""}`}
    >
      {children}
    </td>
  );
}

function Table({
  head,
  children,
  empty,
  cards = false,
}: {
  cards?: boolean;
  head: ReactNode;
  children: ReactNode;
  empty?: string;
}) {
  return (
    <div className="overflow-x-auto">
      <table className={`w-full border-collapse text-[13px] tabular ${cards ? "ux-budgets" : ""}`}>
        <thead>
          <tr className="label">{head}</tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
      {empty && <p className="m-0 py-2 text-muted">{empty}</p>}
    </div>
  );
}

/** Elimina una voce di costo dopo una conferma in pagina: «Elimina» chiede «Eliminare la voce?», con «Sì, elimina» e «Annulla». */
function ConfirmCostDelete({ label, pending, onConfirm }: { label: string; pending: boolean; onConfirm: () => void }) {
  const t = useT();
  const [ask, setAsk] = useState(false);
  if (!ask) {
    return (
      <button
        className="text-[12px] text-muted underline hover:text-danger"
        aria-label={label}
        onClick={() => setAsk(true)}
      >
        {t("budget.fin.elimina")}
      </button>
    );
  }
  return (
    <span
      className="inline-flex flex-wrap items-center justify-end gap-x-2 gap-y-1 text-[12px]"
      role="group"
      aria-label={t("budget.plafond.costDelete.ask")}
    >
      <span className="text-muted">{t("budget.plafond.costDelete.ask")}</span>
      <button
        className="font-semibold text-danger underline"
        disabled={pending}
        onClick={() => {
          onConfirm();
          setAsk(false);
        }}
      >
        {t("budget.plafond.costDelete.yes")}
      </button>
      <button className="text-muted underline" onClick={() => setAsk(false)}>
        {t("common.cancel")}
      </button>
    </span>
  );
}

/** L'ultimo esito di una bozza (respinto, rinviato, ritirato): last_outcome non è ancora nel tipo condiviso. */
type WithOutcome = { last_outcome?: "rejected" | "deferred" | "withdrawn" | null };

/** Accanto a «bozza»: un budget respinto, rinviato o ritirato non sembra più una bozza nuova. */
function OutcomeTag({ b }: { b: WithOutcome }) {
  const t = useT();
  if (!b.last_outcome) return null;
  return (
    <span
      className="ml-1.5 whitespace-nowrap text-[12px] text-muted"
      data-testid="last-outcome"
      data-outcome={b.last_outcome}
    >
      ({t(`budget.tetti.outcome.${b.last_outcome}`)})
    </span>
  );
}

function Status({ s }: { s: string }) {
  const strong = s === "approved" || s === "done";
  const weak = s === "superseded" || s === "rolled_back" || s === "rejected";
  return (
    <span
      className={`whitespace-nowrap ${strong ? "font-semibold" : weak ? "text-muted" : s === "submitted" || s === "pending" || s === "preview" ? "text-accent" : ""}`}
    >
      {statusLabel(s)}
    </span>
  );
}

function useInvalidate() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["finance"] });
}

const today = () => new Date().toISOString().slice(0, 10);

// i18n-ok: chiave di ruolo di esempio, non un testo dell'interfaccia
const ROLE_EXAMPLE = "backend";

// ---------------------------------------------------------------------
// Budget: esercizi, versioni, trasferimenti
// ---------------------------------------------------------------------

function BudgetTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const current = ov.fiscal_years.find((f) => f.start_date <= today() && f.end_date >= today()) ?? ov.fiscal_years[0];
  const [fyID, setFY] = useState(current?.id ?? "");
  useEffect(() => {
    if (!fyID && current) setFY(current.id);
  }, [current, fyID]);
  const fy = ov.fiscal_years.find((f) => f.id === fyID);
  const [selected, setSelected] = useState<string | null>(null);
  const [editingFY, setEditingFY] = useState(false);
  // L'invio di «Crea e invia» non riuscito: la bozza è nata e si apre, con l'errore scritto lì.
  const [unsent, setUnsent] = useState<{ id: string; error: unknown } | null>(null);
  // Percorso guidato dalla richiesta: con «?request=» si apre l'esercizio giusto (quello del
  // budget già avviato, o del periodo di competenza della richiesta) e la bozza aperta o il modulo nuovo.
  const guide = useBudgetGuide(ov, richiesta);
  const guided = useRef("");
  useEffect(() => {
    // Una volta per richiesta: dopo, l'esercizio e la riga scelti a mano restano.
    if (!guide || guided.current === richiesta) return;
    guided.current = richiesta ?? "";
    if (guide.fiscalYearId) setFY(guide.fiscalYearId);
    setSelected(guide.openBudgetId);
  }, [guide, richiesta]);
  const budgets = useQuery({
    queryKey: ["finance", "budgets", fyID, richiesta ?? ""],
    queryFn: () => financeApi.budgets({ fiscal_year: fyID, element: richiesta }),
    enabled: !!fyID,
  });
  const invalidate = useInvalidate();
  const [submittedOnly, setSubmittedOnly] = useState(false);
  const submitted = (budgets.data?.items ?? []).filter((b) => b.status === "submitted");
  const filtering = !richiesta && submitted.length > 0 && submittedOnly;
  const feeds = ov.settings.portfolio_fiscal_year_id === fyID;
  const link = useMutation({
    mutationFn: () => financeApi.saveSettings(feeds ? { clear_portfolio: true } : { portfolio_fiscal_year_id: fyID }),
    onSuccess: invalidate,
  });

  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle
          aside={
            <span className="flex flex-wrap items-center gap-x-4 gap-y-1">
              {fy && ov.can_write && (
                <button
                  type="button"
                  className="touch-44 text-[12px] text-accent underline"
                  aria-expanded={editingFY}
                  onClick={() => setEditingFY(!editingFY)}
                  data-testid="esercizio-modifica"
                >
                  {t("budget.fin.editFiscalYear")}
                </button>
              )}
              <NewFiscalYear ov={ov} onDone={(id) => setFY(id)} />
            </span>
          }
        >
          {t("budget.fin.esercizio")}
        </SectionTitle>
        {fy && ov.can_write && editingFY && <EditFiscalYear key={fy.id} fy={fy} onDone={() => setEditingFY(false)} />}
        {ov.fiscal_years.length === 0 ? (
          <p className="m-0 text-muted">{t("budget.fin.noFiscalYearCreateOne")}</p>
        ) : (
          <div className="flex flex-wrap items-end gap-x-8 gap-y-3">
            <Field label={t("budget.fin.esercizio")}>
              <Select
                className="field w-auto"
                value={fyID}
                onChange={(e) => {
                  setFY(e.target.value);
                  setSelected(null);
                  setSubmittedOnly(false);
                }}
              >
                {ov.fiscal_years.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.name} ({date(f.start_date)} – {date(f.end_date)})
                  </option>
                ))}
              </Select>
            </Field>
            {fy && (
              <dl className="ux-money m-0">
                {(
                  [
                    ["envelope", t("budget.fin.fy.envelope"), money(fy.envelope_cents, cur)],
                    ["allocated", t("budget.fin.fy.allocated"), money(fy.allocated_cents, cur)],
                    ["requested", t("budget.fin.fy.requested"), money(fy.requested_cents, cur)],
                    ["residual", t("budget.fin.fy.residual"), money(fy.residual_cents, cur)],
                  ] as const
                ).map(([id, label, v]) => (
                  <div key={id} className="flex flex-col">
                    <dt className="label text-muted">{label}</dt>
                    <dd
                      className={`m-0 font-mono text-[17px] font-semibold tabular ${id === "residual" && (fy.residual_cents ?? 0) < 0 ? "text-danger" : ""}`}
                    >
                      {v}
                    </dd>
                  </div>
                ))}
              </dl>
            )}
            {fy && ov.can_write && (
              <div className="flex flex-col gap-1">
                <EnvelopeEditor fyID={fy.id} value={fy.envelope_cents} currency={cur} />
              </div>
            )}
          </div>
        )}
        {fy && (
          <p className="m-0 flex flex-wrap items-center gap-2 text-[12.5px] text-muted">
            {feeds
              ? t("budget.financeView.feeds", {
                  basis:
                    ov.settings.portfolio_basis === "residual"
                      ? t("budget.fin.basis.residual")
                      : t("budget.fin.basis.envelope"),
                })
              : t("budget.financeView.manualBudget")}
            {ov.can_write && (
              <button
                className="touch-44 text-accent underline"
                onClick={() => link.mutate()}
                disabled={link.isPending}
              >
                {feeds ? t("budget.fin.unlink") : t("budget.financeView.useForPortfolio")}
              </button>
            )}
            <Link to="/control-room" className="text-accent underline max-md:py-2.5">
              {t("shell.menu.portfolio")}
            </Link>
          </p>
        )}
        <ErrorNote error={link.error} />
      </section>

      {fy && (
        <section className="flex flex-col gap-3">
          <SectionTitle
            aside={
              richiesta ? (
                <Link to="/finance" search={{}} className="text-[12px] text-accent underline">
                  {t("budget.fin.allRequests")}
                </Link>
              ) : undefined
            }
          >
            {t("budget.fin.budgetOf", { name: fy.name })}
            {richiesta ? ` · ${richiesta}` : ""}
          </SectionTitle>
          <ErrorNote error={budgets.error} />
          {!richiesta && submitted.length > 0 && (
            <label className="flex min-h-11 items-center gap-2 text-[13px]">
              <input
                type="checkbox"
                checked={filtering}
                onChange={(e) => {
                  setSubmittedOnly(e.target.checked);
                  if (e.target.checked && !submitted.some((b) => b.id === selected)) setSelected(null);
                }}
              />
              {t("budget.fin.submittedOnly", { n: submitted.length })}
            </label>
          )}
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
            {(filtering ? submitted : budgets.data?.items)?.map((b) => (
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
              key={`${fy.id}-${richiesta ?? ""}`}
              ov={ov}
              fyID={fy.id}
              richiesta={richiesta}
              startOpen={
                !!guide && !guide.openBudgetId && guide.fiscalYearId === fy.id && !guide.hasBudgetIn.includes(fy.id)
              }
              onCreated={(id, error) => {
                setSubmittedOnly(false);
                setSelected(id);
                setUnsent(error ? { id, error } : null);
              }}
            />
          )}
        </section>
      )}
      {fy && <Transfers ov={ov} fyID={fy.id} budgets={budgets.data?.items ?? []} />}
    </>
  );
}

function EnvelopeEditor({ fyID, value, currency }: { fyID: string; value: number | null; currency: string }) {
  const t = useT();
  const hintId = useId();
  const [text, setText] = useState(centsToInput(value));
  useEffect(() => setText(centsToInput(value)), [value]);
  const invalidate = useInvalidate();
  const save = useMutation({
    mutationFn: () => {
      const c = parseMoney(text);
      return financeApi.updateFiscalYear(fyID, c == null ? { clear_envelope: true } : { envelope_cents: c });
    },
    onSuccess: invalidate,
  });
  return (
    <form
      className="flex items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.envelopeLabel", { currency })}>
        <input
          className="field w-32 text-right tabular"
          inputMode="decimal"
          value={text}
          onChange={(e) => setText(e.target.value)}
          aria-describedby={`${hintId}`}
        />
        <span
          id={hintId}
          className="text-right font-mono text-[12px] text-muted tabular"
          data-testid="envelope-formatted"
        >
          {parseMoney(text) != null ? money(parseMoney(text), currency, true) : " "}
        </span>
      </Field>
      <button className="btn" disabled={save.isPending || text === centsToInput(value)}>
        {t("budget.fin.salva")}
      </button>
      <ErrorNote error={save.error} />
    </form>
  );
}

/** «Modifica l'esercizio»: nome, date e stato. Chiuderlo o riaprirlo chiede conferma in pagina e dice cosa cambia. */
function EditFiscalYear({ fy, onDone }: { fy: FiscalYear; onDone: () => void }) {
  const t = useT();
  const [name, setName] = useState(fy.name);
  const [start, setStart] = useState(fy.start_date);
  const [end, setEnd] = useState(fy.end_date);
  const [status, setStatus] = useState<string>(fy.status);
  const [ask, setAsk] = useState(false);
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => financeApi.updateFiscalYear(fy.id, { name, start_date: start, end_date: end, status }),
    onSuccess: () => {
      invalidate();
      onDone();
    },
  });
  const closing = status === "closed" && fy.status !== "closed";
  const reopening = fy.status === "closed" && status !== "closed";
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-3"
      data-testid="esercizio-form"
      onSubmit={(e) => {
        e.preventDefault();
        if ((closing || reopening) && !ask) setAsk(true);
        else save.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-4 sm:items-end">
        <Field label={t("budget.fin.nome")}>
          <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.inizio")}>
          <input className="field" type="date" required value={start} onChange={(e) => setStart(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.fine")}>
          <input className="field" type="date" required value={end} onChange={(e) => setEnd(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.stato")}>
          <Select className="field" value={status} onChange={(e) => (setStatus(e.target.value), setAsk(false))}>
            {fy.status === "planning" && <option value="planning">{t("budget.fin.stato.planning")}</option>}
            <option value="open">{t("budget.fin.stato.open")}</option>
            <option value="closed">{t("budget.fin.stato.closed")}</option>
          </Select>
        </Field>
      </div>
      {ask && (
        <div
          role="alertdialog"
          aria-labelledby={`fy-ask-${fy.id}`}
          className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="esercizio-conferma"
        >
          <p id={`fy-ask-${fy.id}`} className="m-0 font-semibold">
            {t(closing ? "budget.fin.close.titolo" : "budget.fin.riapri.titolo", { name: fy.name })}
          </p>
          <p className="m-0 text-[13px]">{t(closing ? "budget.fin.close.effect" : "budget.fin.riapri.effect")}</p>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={save.isPending}>
          {ask ? t(closing ? "budget.fin.close.vai" : "budget.fin.riapri.vai") : t("budget.fin.salva")}
        </button>
        <button type="button" className="btn touch-44" onClick={onDone}>
          {t("budget.fin.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

function NewFiscalYear({ ov, onDone }: { ov: FinOverview; onDone: (id: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const y = new Date().getFullYear() + 1;
  const [name, setName] = useState(String(y));
  const [start, setStart] = useState(`${y}-01-01`);
  const [end, setEnd] = useState(`${y}-12-31`);
  const [env, setEnv] = useState("");
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () =>
      financeApi.createFiscalYear({ name, start_date: start, end_date: end, envelope_cents: parseMoney(env) }),
    onSuccess: (f) => {
      invalidate();
      setOpen(false);
      onDone(f.id);
    },
  });
  if (!ov.can_write) return null;
  if (!open)
    return (
      <button className="text-[12px] text-accent underline" onClick={() => setOpen(true)}>
        {t("budget.fin.newFiscalYear")}
      </button>
    );
  return (
    <form
      className="fixed inset-x-4 top-24 z-50 grid gap-3 border border-rule bg-bg p-4 sm:static sm:inset-auto sm:z-auto sm:grid-cols-5 sm:items-end sm:border-0 sm:p-0"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.nome")}>
        <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.inizio")}>
        <input className="field" type="date" required value={start} onChange={(e) => setStart(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.fine")}>
        <input className="field" type="date" required value={end} onChange={(e) => setEnd(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.envelopeLabel", { currency: ov.settings.base_currency })}>
        <input
          className="field text-right tabular"
          inputMode="decimal"
          value={env}
          onChange={(e) => setEnv(e.target.value)}
        />
      </Field>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("budget.fin.crea")}
        </button>
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t("budget.fin.annulla")}
        </button>
      </div>
      <div className="sm:col-span-5">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

type EditLine = { cost_category_id: string; funding_source_id: string; period: string; amount: string; note: string };
const toEdit = (l: {
  cost_category_id: string;
  funding_source_id: string | null;
  period: string | null;
  amount_cents: number;
  note: string | null;
}): EditLine => ({
  cost_category_id: l.cost_category_id,
  funding_source_id: l.funding_source_id ?? "",
  period: l.period ? l.period.slice(0, 7) : "",
  amount: centsToInput(l.amount_cents),
  note: l.note ?? "",
});
const fromEdit = (l: EditLine): LineInput => ({
  cost_category_id: l.cost_category_id,
  funding_source_id: l.funding_source_id || null,
  period: l.period || null,
  amount_cents: parseMoney(l.amount) ?? 0,
  note: l.note || null,
});

const sourceLines = (ls: EditLine[]): SourceLine[] =>
  ls.map((l) => ({ period: l.period, cents: parseMoney(l.amount) ?? 0 }));

/** Righe del budget: categoria, mese (vuoto = intero esercizio), fonte, importo. */
function LinesEditor({
  ov,
  lines,
  setLines,
}: {
  ov: FinOverview;
  lines: EditLine[];
  setLines: (l: EditLine[]) => void;
}) {
  const t = useT();
  const cats = ov.categories.filter((c) => c.active);
  const set = (i: number, patch: Partial<EditLine>) =>
    setLines(lines.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  const total = lines.reduce((s, l) => s + (parseMoney(l.amount) ?? 0), 0);
  return (
    <div className="flex flex-col gap-2">
      {lines.map((l, i) => (
        <div
          key={i}
          className="grid grid-cols-2 gap-2 border-b border-hair pb-2 sm:grid-cols-[minmax(0,2fr)_9rem_minmax(0,1.3fr)_8rem_auto] sm:items-end"
        >
          <Field label={t("budget.fin.categoria")}>
            <Select
              className="field"
              value={l.cost_category_id}
              onChange={(e) => set(i, { cost_category_id: e.target.value })}
            >
              {cats.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name} · {c.nature.toUpperCase()}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.mese")}>
            <input
              className="field"
              type="month"
              value={l.period}
              onChange={(e) => set(i, { period: e.target.value })}
            />
          </Field>
          <Field label={t("budget.fin.fonte")}>
            <Select
              className="field"
              value={l.funding_source_id}
              onChange={(e) => set(i, { funding_source_id: e.target.value })}
            >
              <option value="">—</option>
              {ov.funding_sources
                .filter((f) => f.active || f.id === l.funding_source_id)
                .map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.active ? f.name : t("budget.fin.sourceOff", { name: f.name })}
                  </option>
                ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.amountLabel", { currency: ov.settings.base_currency })}>
            <input
              className="field text-right tabular"
              inputMode="decimal"
              required
              value={l.amount}
              onChange={(e) => set(i, { amount: e.target.value })}
            />
          </Field>
          <button
            type="button"
            className="btn btn-danger justify-center"
            aria-label={t("budget.fin.removeLineN", { n: i + 1 })}
            onClick={() => setLines(lines.filter((_, j) => j !== i))}
          >
            {t("budget.fin.remove")}
          </button>
        </div>
      ))}
      <div className="flex items-center justify-between gap-3">
        <button
          type="button"
          className="text-[12.5px] text-accent underline"
          onClick={() =>
            setLines([
              ...lines,
              { cost_category_id: cats[0]?.id ?? "", funding_source_id: "", period: "", amount: "", note: "" },
            ])
          }
        >
          {t("budget.fin.addLine")}
        </button>
        <span className="text-[12.5px]">
          {t("budget.fin.totale")}{" "}
          <span className="font-mono font-semibold tabular">{money(total, ov.settings.base_currency, true)}</span>
        </span>
      </div>
    </div>
  );
}

function BudgetDetail({
  id,
  ov,
  unsent,
  onClose,
  onSelect,
}: {
  id: string;
  ov: FinOverview;
  unsent?: unknown;
  onClose: () => void;
  onSelect: (id: string) => void;
}) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const b = useQuery({ queryKey: ["finance", "budget", id], queryFn: () => financeApi.budget(id) });
  const [lines, setLines] = useState<EditLine[] | null>(null);
  const [note, setNote] = useState("");
  useEffect(() => {
    if (b.data) {
      setLines(b.data.lines?.map(toEdit) ?? []);
      setNote(b.data.note);
    }
  }, [b.data]);
  const invalidate = useInvalidate();
  const save = useMutation({
    mutationFn: () => financeApi.saveLines(id, (lines ?? []).map(fromEdit), note),
    onSuccess: invalidate,
  });
  const submit = useMutation({
    mutationFn: async () => {
      await financeApi.saveLines(id, (lines ?? []).map(fromEdit), note);
      return financeApi.submitBudget(id);
    },
    onSuccess: invalidate,
  });
  const del = useMutation({
    mutationFn: () => financeApi.deleteBudget(id),
    onSuccess: () => {
      invalidate();
      onClose();
    },
  });
  const derive = useSingleSubmission({
    mutationFn: (kind: BudgetKind) =>
      financeApi.createBudget({ element: b.data!.element_id, fiscal_year_id: b.data!.fiscal_year_id, kind }),
    onSuccess: (nb) => {
      invalidate();
      onSelect(nb.id);
    },
  });
  if (b.error) return <ErrorNote error={b.error} />;
  if (!b.data || !lines) return null;
  const d: Budget = b.data;
  return (
    <section
      aria-label={t("budget.fin.budgetDetail", { key: d.element_key, version: d.version })}
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h3 className="m-0 text-[17px] font-bold">
          <Link
            to="/e/$key"
            params={{ key: d.element_key }}
            className="font-mono text-accent no-underline hover:underline"
          >
            {d.element_key}
          </Link>{" "}
          {versionLabel(d.version, d.kind)}
        </h3>
        <Status s={d.status} />
        <OutcomeTag b={d as WithOutcome} />
        <button className="ml-auto text-[12px] text-muted underline hover:text-fg" onClick={onClose}>
          {t("budget.fin.close")}
        </button>
      </div>
      {d.decision_note && d.status === "draft" && (
        <div className="flex flex-col gap-0.5 border-l-2 border-danger pl-3 text-[13px]">
          <span className="font-semibold" data-testid="decision-note-head">
            {t(
              `budget.plafond.note.${(d as WithOutcome).last_outcome ?? (d.approval_status === "cancelled" ? "withdrawn" : "rejected")}`,
            )}
          </span>
          <Markdown text={d.decision_note} />
        </div>
      )}
      {(d as Budget & { presented_cents?: number | null }).presented_cents != null && d.status !== "draft" && (
        <p className="m-0 text-[13px] font-semibold" data-testid="budget-ridotto">
          {t("budget.importo.reduced", {
            presented: moneyExact((d as Budget & { presented_cents?: number | null }).presented_cents),
            approved: moneyExact(d.total_cents),
          })}
        </p>
      )}
      {d.status === "submitted" && (
        <div className="flex flex-col gap-2">
          <BudgetChiDecide elementKey={d.element_key} requestId={d.approval_request_id} onDone={invalidate} />
          {ov.can_write && d.approval_request_id && (
            <WithdrawApproval requestId={d.approval_request_id} kind="budget" onDone={invalidate} />
          )}
        </div>
      )}
      <BudgetSource
        cur={cur}
        canWrite={ov.can_write}
        kind={d.kind}
        budget={{ id: d.id, status: d.status }}
        lines={sourceLines(lines)}
      />
      {d.can_edit ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <LinesEditor ov={ov} lines={lines} setLines={setLines} />
          <Field label={t("budget.fin.nota")}>
            <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={save.isPending}>
              {t("budget.fin.saveTheDraft")}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={submit.isPending || lines.length === 0}
              onClick={() => submit.mutate()}
            >
              {d.kind === "forecast" ? t("budget.fin.publishForecast") : t("budget.fin.sendApproval")}
            </button>
            <button type="button" className="btn btn-danger" disabled={del.isPending} onClick={() => del.mutate()}>
              {t("budget.fin.deleteDraft")}
            </button>
          </div>
        </form>
      ) : (
        <Table
          head={
            <>
              <Th>{t("budget.fin.categoria")}</Th>
              <Th hide="hidden sm:table-cell">{t("budget.fin.mese")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.fonte")}</Th>
              <Th right>{t("budget.fin.importo")}</Th>
              <Th right>{t("budget.fin.real")}</Th>
            </>
          }
        >
          {d.lines?.map((l) => (
            <tr key={l.id} className="border-b border-hair">
              <Td>
                {l.category} <span className="font-mono text-[10.5px] text-muted uppercase">{l.nature}</span>
              </Td>
              <Td hide="hidden sm:table-cell">{l.period ? fmtMonth(l.period) : t("budget.fin.wholeYear")}</Td>
              <Td hide="hidden md:table-cell">{l.funding_source ?? "—"}</Td>
              <Td right mono>
                {money(l.amount_cents, cur, true)}
              </Td>
              <Td right mono className={l.effective_cents !== l.amount_cents ? "font-semibold" : "text-muted"}>
                {money(l.effective_cents, cur, true)}
                {l.pending_out_cents > 0 && (
                  <span className="block text-[11px] font-normal text-accent">
                    −{money(l.pending_out_cents, cur, true)} {t("budget.fin.pendingLabel")}
                  </span>
                )}
              </Td>
            </tr>
          ))}
        </Table>
      )}
      {ov.can_write && d.status === "approved" && (
        <div className="flex flex-wrap gap-2">
          {d.kind !== "forecast" && (
            <button className="btn" disabled={derive.isPending} onClick={() => derive.mutate("revised")}>
              {t("budget.fin.newReview")}
            </button>
          )}
          <button className="btn" disabled={derive.isPending} onClick={() => derive.mutate("forecast")}>
            {t("budget.fin.newForecastToFinish")}
          </button>
        </div>
      )}
      <SubmitError
        error={save.error ?? submit.error ?? del.error ?? derive.error ?? (submit.isIdle ? unsent : undefined)}
        elementKey={d.element_key}
      />
    </section>
  );
}

/** Da dove parte il percorso guidato di una richiesta: esercizio, bozza già aperta, esercizi con un budget. */
type BudgetGuide = { fiscalYearId: string | undefined; openBudgetId: string | null; hasBudgetIn: string[] };

function useBudgetGuide(ov: FinOverview, richiesta?: string): BudgetGuide | null {
  const mine = useQuery({
    queryKey: ["finance", "budgets", "element", richiesta ?? ""],
    queryFn: () => financeApi.budgets({ element: richiesta, all: true }),
    enabled: !!richiesta,
  });
  const el = useQuery({
    queryKey: ["element", richiesta ?? ""],
    queryFn: () => api.element(richiesta!),
    enabled: !!richiesta,
    retry: false,
  });
  return useMemo(() => {
    if (!richiesta || !mine.data || el.isPending) return null;
    const items = mine.data.items;
    const open = items.find((b) => b.status === "draft" || b.status === "submitted");
    const periodId = el.data?.demand?.budget_period_id;
    const periodFY = periodId
      ? (ov as FinOverviewBudget).periods?.find((p) => p.id === periodId)?.fiscal_year_id
      : undefined;
    const usable = (id?: string) =>
      id && ov.fiscal_years.some((f) => f.id === id && f.status !== "closed") ? id : undefined;
    const today_ = today();
    const current = ov.fiscal_years.find(
      (f) => f.start_date <= today_ && f.end_date >= today_ && f.status !== "closed",
    )?.id;
    return {
      fiscalYearId: open?.fiscal_year_id ?? usable(periodFY) ?? usable(items[0]?.fiscal_year_id) ?? current,
      openBudgetId: open?.id ?? null,
      hasBudgetIn: [...new Set(items.map((b) => b.fiscal_year_id))],
    };
  }, [richiesta, mine.data, el.isPending, el.data, ov]);
}

type NewBudgetDraft = { open: boolean; element: string; lines: EditLine[]; allocId: string };

function NewBudget({
  ov,
  fyID,
  richiesta,
  startOpen,
  onCreated,
}: {
  ov: FinOverview;
  fyID: string;
  richiesta?: string;
  startOpen?: boolean;
  onCreated: (id: string, error?: unknown) => void;
}) {
  const t = useT();
  // Il modulo aperto, l'elemento e le righe restano cambiando scheda; uscendo dalla pagina con
  // righe scritte si chiede conferma (useBozzaModulo).
  const bozza = useModuleDraft<NewBudgetDraft>(
    { open: false, element: richiesta ?? "", lines: [], allocId: "" },
    `nuovo-budget.${fyID}.${richiesta ?? ""}`,
    {
      modified: (d) =>
        d.open &&
        (d.lines.length > 1 ||
          d.lines.some((l) => l.amount.trim() !== "" || l.note.trim() !== "") ||
          d.element !== (richiesta ?? "") ||
          d.allocId !== ""),
    },
  );
  const { open, element, lines, allocId } = bozza.draft;
  const setOpen = (v: boolean) => (v ? bozza.patch({ open: true }) : bozza.discard());
  const setElement = (v: string) => bozza.patch({ element: v });
  const setLines = (v: EditLine[]) => bozza.patch({ lines: v });
  const setAllocId = (v: string) => bozza.patch({ allocId: v });
  const invalidate = useInvalidate();
  const pers = ov.categories.find((c) => c.code === "PERS")?.id ?? ov.categories[0]?.id ?? "";
  const start = () => {
    if (open) return;
    bozza.patch({
      open: true,
      lines: [{ cost_category_id: pers, funding_source_id: "", period: "", amount: "", note: "" }],
    });
  };
  useEffect(() => {
    if (startOpen) start();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [startOpen]);
  // La stima della richiesta: si mostra e diventa la prima riga (la stima massima), una volta per richiesta.
  const el = useQuery({
    queryKey: ["element", element],
    queryFn: () => api.element(element),
    enabled: open && !!element,
    retry: false,
  });
  const dm = el.data?.demand;
  const estimate = dm?.estimate_high_cents ?? dm?.estimate_low_cents ?? null;
  const prefilled = useRef("");
  useEffect(() => {
    if (!open || estimate == null || prefilled.current === element) return;
    prefilled.current = element;
    if (lines.length === 1 && lines[0].amount.trim() === "")
      setLines([{ ...lines[0], amount: centsToInput(estimate) }]);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, estimate, element]);
  // «Crea e invia»: la bozza nasce e va subito in approvazione, un passo invece di due.
  const create = useSingleSubmission({
    mutationFn: async (send: boolean) => {
      const b = await financeApi.createBudget({
        element,
        fiscal_year_id: fyID,
        kind: "requested",
        lines: lines.map(fromEdit),
        allocation_id: allocId === "" ? null : allocId === NO_NODE ? "" : allocId,
      });
      if (!send) return b;
      try {
        return await financeApi.submitBudget(b.id);
      } catch (e) {
        // La bozza c'è: si apre il dettaglio con l'errore dell'invio, senza crearne un'altra.
        invalidate();
        bozza.discard();
        onCreated(b.id, e);
        throw e;
      }
    },
    onSuccess: (b) => {
      invalidate();
      bozza.discard();
      onCreated(b.id);
    },
  });
  if (!open)
    return (
      <button className="btn self-start" onClick={start}>
        {t("budget.fin.newBudget")}
      </button>
    );
  const fy = ov.fiscal_years.find((f) => f.id === fyID);
  return (
    <form
      className="flex flex-col gap-3 border-t-2 border-rule pt-3"
      data-testid="nuovo-budget"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(false);
      }}
    >
      <h3 className="label m-0">{t("budget.fin.newProposedBudget")}</h3>
      {richiesta && (
        <p className="m-0 text-[12.5px] text-muted">{t("selectors.budget.guida", { fy: fy?.name ?? "" })}</p>
      )}
      <Field label={t("selectors.budget.elemento")}>
        <ElementPick
          className="field max-w-md"
          required
          value={element}
          onChange={(v) => {
            setElement(v);
            setAllocId("");
          }}
          aria-label={t("selectors.budget.elemento")}
          data-testid="budget-elemento"
        />
      </Field>
      {dm && (
        <p className="m-0 flex flex-col gap-0.5 border-l-2 border-accent pl-3 text-[13px]" data-testid="budget-stima">
          {estimate != null ? (
            <>
              <span className="font-semibold">
                {t("budget.whoDecides.estimate", { range: euroRange(dm.estimate_low_cents, dm.estimate_high_cents) })}
              </span>
              <span className="text-[12.5px] text-muted">{t("budget.whoDecides.estimateUsed")}</span>
            </>
          ) : (
            <span className="text-muted">{t("budget.whoDecides.noEstimate")}</span>
          )}
        </p>
      )}
      <BudgetSource
        cur={ov.settings.base_currency}
        canWrite
        kind="requested"
        lines={sourceLines(lines)}
        element={element}
        fiscalYear={fyID}
        value={allocId}
        onChange={setAllocId}
      />
      <LinesEditor ov={ov} lines={lines} setLines={setLines} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={create.isPending || !element || lines.length === 0}
          onClick={() => create.mutate(true)}
        >
          {t("selectors.budget.createAndSend")}
        </button>
        <button className="btn" disabled={create.isPending || !element}>
          {t("budget.fin.createDraft")}
        </button>
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t("budget.fin.annulla")}
        </button>
      </div>
      <ErrorNote error={create.error} />
    </form>
  );
}

function Transfers({ ov, fyID, budgets }: { ov: FinOverview; fyID: string; budgets: Budget[] }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const list = useQuery({ queryKey: ["finance", "transfers", fyID], queryFn: () => financeApi.transfers(fyID) });
  const approved = budgets.filter((b) => b.status === "approved" && b.kind !== "forecast" && !b.restricted);
  const [fromB, setFromB] = useState("");
  const [toB, setToB] = useState("");
  const [fromL, setFromL] = useState("");
  const [toL, setToL] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const cents = parseMoney(amount) ?? 0;
  const route = useQuery({
    queryKey: ["finance", "transfer-preview", fromL, cents],
    enabled: !!fromL && cents > 0,
    queryFn: () =>
      call<import("../../api/projectsApi").DecisionRoute | null>("POST", "/finance/transfers/preview", {
        from_line_id: fromL,
        amount_cents: cents,
      }),
  });
  const fromD = useQuery({
    queryKey: ["finance", "budget", fromB],
    queryFn: () => financeApi.budget(fromB),
    enabled: !!fromB,
  });
  const toD = useQuery({ queryKey: ["finance", "budget", toB], queryFn: () => financeApi.budget(toB), enabled: !!toB });
  const invalidate = useInvalidate();
  const create = useSingleSubmission({
    mutationFn: () =>
      financeApi.createTransfer({
        from_line_id: fromL,
        to_line_id: toL,
        amount_cents: parseMoney(amount) ?? 0,
        reason,
      }),
    onSuccess: () => {
      invalidate();
      setAmount("");
      setReason("");
    },
  });
  const lineOpt = (b?: Budget) =>
    b?.lines?.map((l) => (
      <option key={l.id} value={l.id}>
        {l.category}
        {l.period ? ` · ${fmtMonth(l.period)}` : ""} ·{" "}
        {t("budget.fin.available", { amount: money(l.effective_cents - l.pending_out_cents, cur, true) })}
      </option>
    ));
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("budget.fin.trasferimenti")}</SectionTitle>
      <ErrorNote error={list.error} />
      <Table
        head={
          <>
            <Th>{t("budget.fin.data")}</Th>
            <Th>Da</Th>
            <Th>A</Th>
            <Th right>{t("budget.fin.importo")}</Th>
            <Th>{t("budget.fin.stato")}</Th>
            <Th hide="hidden md:table-cell">{t("budget.fin.motivazione")}</Th>
          </>
        }
        empty={list.data && list.data.items.length === 0 ? t("budget.fin.noTransfers") : undefined}
      >
        {list.data?.items.map((t) => (
          <tr key={t.id} className="border-b border-hair">
            <Td mono>{date(t.created_at)}</Td>
            <Td>
              {t.from_restricted ? (
                <ConfidentialEntry />
              ) : (
                <span className="font-mono text-accent">{t.from_element}</span>
              )}{" "}
              <span className="text-muted">{t.from_category}</span>
            </Td>
            <Td>
              {t.to_restricted ? <ConfidentialEntry /> : <span className="font-mono text-accent">{t.to_element}</span>}{" "}
              <span className="text-muted">{t.to_category}</span>
            </Td>
            <Td right mono>
              {money(t.amount_cents, cur, true)}
            </Td>
            <Td>
              <Status s={t.status} />
              {t.decided_by && <span className="block text-[11.5px] text-muted">{t.decided_by}</span>}
              {ov.can_write && t.status === "pending" && t.approval_request_id && (
                <WithdrawApproval requestId={t.approval_request_id} kind="transfer" onDone={invalidate} short />
              )}
              {t.status === "pending" && t.approval_request_id && !t.from_restricted && (
                <OpenApproval elementKey={t.from_element} />
              )}
            </Td>
            <Td hide="hidden md:table-cell">
              <span className="block max-w-80 break-words">{t.reason}</span>
            </Td>
          </tr>
        ))}
      </Table>
      {ov.can_write && approved.length > 0 && (
        <form
          className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-2 lg:grid-cols-4 lg:items-end"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <Field label={t("budget.fin.daBudget")}>
            <Select
              className="field"
              required
              value={fromB}
              onChange={(e) => {
                setFromB(e.target.value);
                setFromL("");
              }}
            >
              <option value="">—</option>
              {approved.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.element_key} v{b.version}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.sourceRow")}>
            <Select className="field" required value={fromL} onChange={(e) => setFromL(e.target.value)}>
              <option value="">—</option>
              {lineOpt(fromD.data)}
            </Select>
          </Field>
          <Field label={t("budget.fin.aBudget")}>
            <Select
              className="field"
              required
              value={toB}
              onChange={(e) => {
                setToB(e.target.value);
                setToL("");
              }}
            >
              <option value="">—</option>
              {approved.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.element_key} v{b.version}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.targetRow")}>
            <Select className="field" required value={toL} onChange={(e) => setToL(e.target.value)}>
              <option value="">—</option>
              {lineOpt(toD.data)?.filter((o) => o.key !== fromL)}
            </Select>
          </Field>
          <Field label={t("budget.fin.amountLabel", { currency: cur })}>
            <input
              className="field text-right tabular"
              inputMode="decimal"
              required
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
            />
          </Field>
          <Field label={t("budget.fin.reasonRequiredInAudit")} wide>
            <input className="field" required value={reason} onChange={(e) => setReason(e.target.value)} />
          </Field>
          <button className="btn btn-primary justify-center" disabled={create.isPending || !reason.trim()}>
            {t("budget.fin.transferIt")}
          </button>
          <p className="m-0 text-[12px] text-muted sm:col-span-2 lg:col-span-4">
            {route.data ? (
              route.data.entries.length ? (
                <DecisionPath route={route.data} />
              ) : route.data.limit ? (
                t("projects.governance.threshold", { amount: (route.data.limit / 100).toLocaleString(), cur })
              ) : (
                t("projects.governance.noSign")
              )
            ) : (
              t("budget.fin.transferHelp")
            )}
          </p>
          <div className="sm:col-span-2 lg:col-span-4">
            <ErrorNote error={create.error} />
          </div>
        </form>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Voci di costo
// ---------------------------------------------------------------------

function CostsTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const [draft, setDraft] = useState<CostFilter>({ element: richiesta });
  const [filter, setFilter] = useState<CostFilter>({ element: richiesta });
  useEffect(() => {
    setDraft((d) => ({ ...d, element: richiesta }));
    setFilter((f) => ({ ...f, element: richiesta }));
  }, [richiesta]);
  const list = useInfiniteQuery({
    queryKey: ["finance", "costs", filter],
    queryFn: ({ pageParam }) => financeApi.costs(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next,
  });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const head = list.data?.pages[0];
  const invalidate = useInvalidate();
  const del = useMutation({ mutationFn: financeApi.deleteCost, onSuccess: invalidate });
  const set = (k: keyof CostFilter, v: string) => setDraft({ ...draft, [k]: v || undefined });
  return (
    <>
      <form
        className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-[8rem_minmax(0,1fr)_8rem_8rem_9rem_9rem_minmax(0,1fr)_auto] lg:items-end"
        onSubmit={(e) => {
          e.preventDefault();
          setFilter(draft);
        }}
        aria-label={t("budget.fin.filtri")}
      >
        <Field label={t("budget.fin.richiesta")}>
          <ElementPick
            types={COST_TYPES}
            noneLabel="—"
            value={draft.element ?? ""}
            onChange={(v) => set("element", v)}
            aria-label={t("budget.fin.richiesta")}
          />
        </Field>
        <Field label={t("budget.fin.categoria")}>
          <Select className="field" value={draft.category ?? ""} onChange={(e) => set("category", e.target.value)}>
            <option value="">{t("budget.fin.tutte")}</option>
            {ov.categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budget.fin.tipo")}>
          <Select className="field" value={draft.kind ?? ""} onChange={(e) => set("kind", e.target.value)}>
            <option value="">{t("budget.fin.tutti")}</option>
            <option value="actual">{t("budget.fin.consuntivo")}</option>
            <option value="committed">{t("budget.fin.impegnato")}</option>
          </Select>
        </Field>
        <Field label={t("budget.fin.origine")}>
          <Select className="field" value={draft.source ?? ""} onChange={(e) => set("source", e.target.value)}>
            <option value="">{t("budget.fin.tutte")}</option>
            {SOURCE_KEYS.map((k) => (
              <option key={k} value={k}>
                {sourceLabel(k)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budget.fin.dal")}>
          <input className="field" type="date" value={draft.from ?? ""} onChange={(e) => set("from", e.target.value)} />
        </Field>
        <Field label={t("budget.fin.to")}>
          <input className="field" type="date" value={draft.to ?? ""} onChange={(e) => set("to", e.target.value)} />
        </Field>
        <Field label={t("budget.fin.testo")}>
          <input
            className="field"
            placeholder={t("budget.fin.supplierDescriptionNumber")}
            value={draft.q ?? ""}
            onChange={(e) => set("q", e.target.value)}
          />
        </Field>
        <button className="btn btn-primary justify-center">{t("budget.fin.applyFilter")}</button>
      </form>
      {head && (
        <dl className="m-0 flex flex-wrap gap-x-8 gap-y-2 border-b-2 border-rule pb-3">
          {[
            [t("budget.fin.entries"), fmtNumber(head.count)],
            [t("budget.fin.actualCap"), money(head.actual_base_cents, cur)],
            [t("budget.fin.committedCap"), money(head.committed_base_cents, cur)],
            [t("budget.fin.totalCap"), money(head.total_base_cents, cur)],
          ].map(([k, v]) => (
            <div key={k} className="flex flex-col">
              <dt className="label text-muted">{k}</dt>
              <dd className="m-0 font-mono text-[17px] font-semibold tabular">{v}</dd>
            </div>
          ))}
        </dl>
      )}
      <ErrorNote error={list.error ?? del.error} />
      <Table
        head={
          <>
            <Th>{t("budget.fin.data")}</Th>
            <Th hide="hidden sm:table-cell">{t("budget.fin.richiesta")}</Th>
            <Th hide="hidden md:table-cell">{t("budget.fin.categoria")}</Th>
            <Th>{t("budget.fin.descrizione")}</Th>
            <Th hide="hidden lg:table-cell">{t("budget.fin.origine")}</Th>
            <Th right hide="hidden sm:table-cell">
              {t("budget.fin.importo")}
            </Th>
            <Th right>{t("budget.fin.inCurrency", { currency: cur })}</Th>
            <Th />
          </>
        }
        empty={list.data && items.length === 0 ? t("budget.fin.noEntries") : undefined}
      >
        {items.map((c) => (
          <tr key={c.id} className="border-b border-hair">
            <Td mono className="whitespace-nowrap text-[12px] sm:text-[13px]">
              {fmtDate(c.entry_date, { day: "2-digit", month: "2-digit", year: "2-digit" })}
            </Td>
            <Td mono={!c.restricted} hide="hidden sm:table-cell">
              {c.restricted ? (
                <ConfidentialEntry />
              ) : (
                <Link to="/e/$key" params={{ key: c.element_key }} className="text-accent no-underline hover:underline">
                  {c.element_key}
                </Link>
              )}
            </Td>
            <Td hide="hidden md:table-cell">{c.category}</Td>
            <Td>
              {c.restricted ? (
                <ConfidentialEntry className="text-[11.5px] sm:hidden" />
              ) : (
                <span className="font-mono text-[11.5px] text-accent sm:hidden">{c.element_key} </span>
              )}
              <span className="block max-w-[46vw] break-words sm:max-w-80">
                {c.member ? `${c.member} · ${fmtNumber(c.hours)} ${t("budget.fin.hoursUnit")}` : c.description || "—"}
              </span>
              <span className="block text-[11.5px] text-muted">
                {c.kind === "committed" ? t("budget.fin.impegnato") : t("budget.fin.consuntivo")}
                {c.supplier ? ` · ${c.supplier}` : ""}
                {c.source_ref && c.source !== "work_log"
                  ? ` · ${c.source_ref.replace(/^ref:/, "").replace(/^sha:.*/, t("budget.fin.noNumber"))}`
                  : ""}
                {c.hourly_cents != null
                  ? ` · ${money(c.hourly_cents, c.currency, true)}/${t("budget.fin.hoursUnit")}`
                  : ""}
                {c.capitalizable ? ` · ${t("budget.fin.capitalizableLower")}` : ""}
              </span>
            </Td>
            <Td hide="hidden lg:table-cell">{sourceLabel(c.source)}</Td>
            <Td right mono hide="hidden sm:table-cell">
              {c.currency !== cur ? money(c.amount_cents, c.currency, true) : ""}
            </Td>
            <Td right mono>
              {money(c.amount_base_cents, cur, true)}
            </Td>
            <Td right>
              {ov.can_write && c.source !== "work_log" && !c.restricted && (
                <ConfirmCostDelete
                  label={t("budget.fin.deleteEntryOf", { date: date(c.entry_date) })}
                  pending={del.isPending}
                  onConfirm={() => del.mutate(c.id)}
                />
              )}
            </Td>
          </tr>
        ))}
      </Table>
      {list.hasNextPage && (
        <button className="btn self-start" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t("budget.fin.otherEntries")}
        </button>
      )}
      {ov.can_write && <NewCost ov={ov} richiesta={filter.element} />}
    </>
  );
}

function NewCost({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const cons = ov.categories.find((c) => c.code === "CONS")?.id ?? ov.categories[0]?.id ?? "";
  const blank = () => ({
    element: richiesta ?? "",
    cost_category_id: cons,
    source: "invoice",
    kind: "actual",
    entry_date: today(),
    amount: "",
    currency: ov.settings.base_currency,
    description: "",
    supplier: "",
    source_ref: "",
    capitalizable: false,
  });
  const [f, setF] = useState(blank);
  // Sforamento segnalato dall'ultima voce registrata: resta in vista finché non se ne registra un'altra.
  const [overrun, setOverrun] = useState<BudgetOverrun | null>(null);
  const invalidate = useInvalidate();
  const create = useSingleSubmission({
    mutationFn: () =>
      financeApi.createCost({
        element: f.element.trim(),
        cost_category_id: f.cost_category_id,
        source: f.source,
        kind: f.kind,
        entry_date: f.entry_date,
        amount_cents: parseMoney(f.amount) ?? 0,
        currency: f.currency,
        description: f.description,
        supplier: f.supplier || null,
        source_ref: f.source_ref || null,
        capitalizable: f.capitalizable,
      }),
    onSuccess: (c) => {
      invalidate();
      setF(blank());
      setOverrun(c.budget_overrun ?? null);
    },
  });
  if (!open)
    return (
      <button className="btn self-start" onClick={() => setOpen(true)}>
        {t("budget.fin.newEntry")}
      </button>
    );
  return (
    <form
      className="grid gap-3 border-t-2 border-rule pt-3 sm:grid-cols-2 lg:grid-cols-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <h3 className="label m-0 sm:col-span-2 lg:col-span-4">{t("budget.fin.newCostItem")}</h3>
      <Field label={t("budget.fin.richiesta")}>
        <ElementPick
          types={COST_TYPES}
          required
          value={f.element}
          onChange={(v) => setF({ ...f, element: v })}
          aria-label={t("budget.fin.richiesta")}
        />
      </Field>
      <Field label={t("budget.fin.categoria")}>
        <Select
          className="field"
          value={f.cost_category_id}
          onChange={(e) => setF({ ...f, cost_category_id: e.target.value })}
        >
          {ov.categories
            .filter((c) => c.active)
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
        </Select>
      </Field>
      <Field label={t("budget.fin.origine")}>
        <Select className="field" value={f.source} onChange={(e) => setF({ ...f, source: e.target.value })}>
          {["invoice", "purchase_order", "recurring", "manual"].map((k) => (
            <option key={k} value={k}>
              {sourceLabel(k)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t("budget.fin.tipo")}>
        <Select className="field" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
          <option value="actual">{t("budget.fin.consuntivo")}</option>
          <option value="committed">{t("budget.fin.impegnato")}</option>
        </Select>
      </Field>
      <Field label={t("budget.fin.data")}>
        <input
          className="field"
          type="date"
          required
          value={f.entry_date}
          onChange={(e) => setF({ ...f, entry_date: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.importo")}>
        <input
          className="field text-right tabular"
          inputMode="decimal"
          required
          value={f.amount}
          onChange={(e) => setF({ ...f, amount: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.valuta")}>
        <input
          className="field font-mono uppercase"
          maxLength={3}
          value={f.currency}
          onChange={(e) => setF({ ...f, currency: e.target.value.toUpperCase() })}
        />
      </Field>
      <Field label={t("budget.fin.documentNumber")}>
        <input className="field" value={f.source_ref} onChange={(e) => setF({ ...f, source_ref: e.target.value })} />
      </Field>
      <Field label={t("budget.fin.descrizione")} wide>
        <input className="field" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
      </Field>
      <Field label={t("budget.fin.fornitore")}>
        <input className="field" value={f.supplier} onChange={(e) => setF({ ...f, supplier: e.target.value })} />
      </Field>
      <label className="flex items-center gap-2 self-end pb-2">
        <input
          type="checkbox"
          checked={f.capitalizable}
          onChange={(e) => setF({ ...f, capitalizable: e.target.checked })}
        />
        {t("budget.fin.capitalizzabile")}
      </label>
      <div className="flex gap-2 sm:col-span-2 lg:col-span-4">
        <button className="btn btn-primary" disabled={create.isPending}>
          {t("budget.fin.registra")}
        </button>
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t("budget.fin.close")}
        </button>
      </div>
      <div className="sm:col-span-2 lg:col-span-4">
        <ErrorNote error={create.error} />
      </div>
      {overrun && (
        <p
          role="alert"
          className="m-0 text-[13px] font-semibold text-danger sm:col-span-2 lg:col-span-4"
          data-testid="voce-sforamento"
        >
          {t("budget.fin.overrunSaved", {
            key: overrun.element_key || t("projects.restricted"),
            exposure: moneyExact(overrun.exposure_cents, overrun.currency),
            over: moneyExact(overrun.over_cents, overrun.currency),
            approved: moneyExact(overrun.approved_cents, overrun.currency),
          })}
        </p>
      )}
    </form>
  );
}

// ---------------------------------------------------------------------
// Import CSV in due tempi
// ---------------------------------------------------------------------

const DATE_FORMATS = ["AAAA-MM-GG", "GG/MM/AAAA", "GG.MM.AAAA", "GG-MM-AAAA", "MM/GG/AAAA"];

/** Import CSV: si sceglie che cosa si importa (costi od ore), poi lo stesso flusso. */
export function ImportTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const [target, setTarget] = useState<ImportTarget>("cost_entries");
  const hoursOn = moduleOn(useMe().data, "timesheet");
  return (
    <>
      {hoursOn && (
        <nav
          aria-label={t("import.ore.target.label")}
          className="flex flex-wrap items-center gap-2"
          data-testid="import-target"
        >
          <span className="label">{t("import.ore.target.label")}</span>
          {(["cost_entries", "work_logs"] as const).map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={target === k}
              className={`btn ${target === k ? "border-accent bg-sel font-semibold" : ""}`}
              onClick={() => setTarget(k)}
            >
              {t(k === "cost_entries" ? "import.ore.target.costs" : "import.ore.target.hours")}
            </button>
          ))}
        </nav>
      )}
      {target === "work_logs" && <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("import.ore.help")}</p>}
      <ImportFlow key={target} ov={ov} target={target} />
    </>
  );
}

function ImportFlow({ ov, target }: { ov: FinOverview; target: ImportTarget }) {
  const t = useT();
  const hours = target === "work_logs";
  const cur = ov.settings.base_currency;
  const profiles = useQuery({ queryKey: ["finance", "profiles", target], queryFn: () => financeApi.profiles(target) });
  const runs = useQuery({ queryKey: ["finance", "imports", target], queryFn: () => financeApi.imports(target) });
  // Etichetta di un campo della mappatura: per le ore dal catalogo, per i costi dal server.
  const fieldLabel = (k: string) =>
    hours ? t(`import.ore.field.${k}` as "import.ore.field.element") : (ov.import_fields[k] ?? k);
  const [profileID, setProfileID] = useState("");
  const [file, setFile] = useState<{ name: string; text: string } | null>(null);
  const [run, setRun] = useState<ImportRun | null>(null);
  const [skip, setSkip] = useState(false);
  const [editing, setEditing] = useState(false);
  const invalidate = useInvalidate();
  useEffect(() => {
    if (!profileID && profiles.data?.items[0]) setProfileID(profiles.data.items[0].id);
  }, [profiles.data, profileID]);
  const header = useMemo(() => {
    if (!file) return [] as string[];
    const first = file.text.replace(/^﻿/, "").split(/\r?\n/)[0] ?? "";
    const delim =
      (first.match(/;/g)?.length ?? 0) > (first.match(/,/g)?.length ?? 0) ? ";" : first.includes("\t") ? "\t" : ",";
    return first
      .split(delim)
      .map((h) => h.trim().replace(/^"|"$/g, ""))
      .filter(Boolean);
  }, [file]);
  const preview = useMutation({
    mutationFn: () => financeApi.previewImport({ profile_id: profileID, file_name: file!.name, csv: file!.text }),
    onSuccess: (r) => {
      setRun(r);
      setSkip(false);
      invalidate();
    },
  });
  const confirm = useSingleSubmission({
    mutationFn: () => financeApi.confirmImport(run!.id, file!.text, skip),
    onSuccess: (r) => {
      setRun(r);
      invalidate();
    },
  });
  const rollback = useMutation({
    mutationFn: financeApi.rollbackImport,
    onSuccess: (r) => {
      if (run?.id === r.id) setRun(r);
      invalidate();
    },
  });
  const profile = profiles.data?.items.find((p) => p.id === profileID);

  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.1Test")}</SectionTitle>
        <div className="flex flex-wrap items-end gap-3">
          <Field label={t("budget.fin.mappingProfile")}>
            <Select className="field w-auto min-w-52" value={profileID} onChange={(e) => setProfileID(e.target.value)}>
              {profiles.data?.items.length === 0 && <option value="">{t("budget.fin.noProfile")}</option>}
              {profiles.data?.items.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          {ov.can_write && (
            <button className="text-[12.5px] text-accent underline" onClick={() => setEditing((v) => !v)}>
              {editing
                ? t("budget.fin.closeProfile")
                : profile
                  ? t("budget.fin.editOrNewProfile")
                  : t("budget.fin.newProfile")}
            </button>
          )}
          <Field label={t("budget.fin.fileCsv")}>
            <input
              className="field w-auto"
              type="file"
              accept=".csv,text/csv,text/plain"
              onChange={async (e) => {
                const f = e.target.files?.[0];
                setRun(null);
                setFile(f ? { name: f.name, text: await f.text() } : null);
              }}
            />
          </Field>
          <button
            className="btn btn-primary"
            disabled={!file || !profileID || preview.isPending || !ov.can_write}
            onClick={() => preview.mutate()}
          >
            {t("budget.fin.tryNoSave")}
          </button>
        </div>
        {editing && (
          <ProfileEditor
            target={target}
            fields={profiles.data?.fields ?? ov.import_fields}
            fieldLabel={fieldLabel}
            header={header}
            profile={profile}
            onSaved={(id) => {
              setProfileID(id);
              setEditing(false);
            }}
          />
        )}
        <ErrorNote error={preview.error} />
      </section>

      {run && (
        <section className="flex flex-col gap-3" aria-live="polite">
          <SectionTitle aside={<Status s={run.status} />}>
            {t("budget.fin.outcomeOf", { name: run.file_name })}
          </SectionTitle>
          <dl className="ux-money m-0">
            {(
              [
                ["rows", t("budget.fin.rowsCap"), run.rows_total],
                ["ok", run.status === "preview" ? t("budget.fin.toImport") : t("budget.fin.imported"), run.rows_ok],
                ["dup", t("budget.fin.alreadyPresent"), run.rows_duplicate],
                ["err", t("budget.fin.withErrors"), run.rows_error],
              ] as const
            ).map(([id, label, v]) => (
              <div key={id} className="flex flex-col">
                <dt className="label text-muted">{label}</dt>
                <dd
                  className={`m-0 font-mono text-[17px] font-semibold tabular ${id === "err" && Number(v) > 0 ? "text-danger" : ""}`}
                >
                  {v}
                </dd>
              </div>
            ))}
          </dl>
          {run.errors.length > 0 && (
            <Table
              head={
                <>
                  <Th>{t("budget.fin.riga")}</Th>
                  <Th>{t("budget.fin.campo")}</Th>
                  <Th>{t("budget.fin.errore")}</Th>
                </>
              }
            >
              {run.errors.slice(0, 50).map((e, i) => (
                <tr key={i} className="border-b border-hair">
                  <Td mono>{e.row}</Td>
                  <Td>{e.field ? fieldLabel(e.field) : "—"}</Td>
                  <Td className="text-danger">{e.message}</Td>
                </tr>
              ))}
            </Table>
          )}
          {run.preview.length > 0 && (
            <>
              <h3 className="label m-0 text-muted">{t("budget.fin.previewFirst", { count: run.preview.length })}</h3>
              {hours ? (
                <Table
                  head={
                    <>
                      <Th>{t("budget.fin.riga")}</Th>
                      <Th>{t("budget.fin.data")}</Th>
                      <Th>{t("import.ore.col.activity")}</Th>
                      <Th>{t("import.ore.col.person")}</Th>
                      <Th right>{t("import.ore.col.hours")}</Th>
                      <Th hide="hidden md:table-cell">{t("import.ore.col.type")}</Th>
                      <Th hide="hidden lg:table-cell">{t("budget.fin.descrizione")}</Th>
                    </>
                  }
                >
                  {run.preview.map((p) => (
                    <tr key={p.row} className={`border-b border-hair ${p.duplicate ? "text-muted" : ""}`}>
                      <Td mono>{p.row}</Td>
                      <Td mono>{date(p.entry_date)}</Td>
                      <Td mono>
                        {p.element_key}
                        {p.duplicate && (
                          <span className="ml-1.5 font-sans text-[11px]">{t("import.ore.alreadyImported")}</span>
                        )}
                      </Td>
                      <Td>{p.person}</Td>
                      <Td right mono>
                        {fmtDuration(p.minutes ?? 0)}
                      </Td>
                      <Td hide="hidden md:table-cell">{p.activity_type}</Td>
                      <Td hide="hidden lg:table-cell">
                        <span className="block max-w-72 break-words">{p.description || "—"}</span>
                      </Td>
                    </tr>
                  ))}
                </Table>
              ) : (
                <Table
                  head={
                    <>
                      <Th>{t("budget.fin.riga")}</Th>
                      <Th>{t("budget.fin.data")}</Th>
                      <Th>{t("budget.fin.richiesta")}</Th>
                      <Th hide="hidden md:table-cell">{t("budget.fin.categoria")}</Th>
                      <Th hide="hidden lg:table-cell">{t("budget.fin.descrizione")}</Th>
                      <Th right>{t("budget.fin.importo")}</Th>
                      <Th right hide="hidden sm:table-cell">
                        In {cur}
                      </Th>
                    </>
                  }
                >
                  {run.preview.map((p) => (
                    <tr key={p.row} className={`border-b border-hair ${p.duplicate ? "text-muted" : ""}`}>
                      <Td mono>{p.row}</Td>
                      <Td mono>{date(p.entry_date)}</Td>
                      <Td mono>
                        {p.element_key}
                        {p.duplicate && (
                          <span className="ml-1.5 font-sans text-[11px]">{t("budget.fin.alreadyImported")}</span>
                        )}
                      </Td>
                      <Td hide="hidden md:table-cell">{p.category}</Td>
                      <Td hide="hidden lg:table-cell">
                        <span className="block max-w-72 break-words">{p.description || "—"}</span>
                      </Td>
                      <Td right mono>
                        {money(p.amount_cents, p.currency, true)}
                      </Td>
                      <Td right mono hide="hidden sm:table-cell">
                        {money(p.amount_base_cents, cur, true)}
                      </Td>
                    </tr>
                  ))}
                </Table>
              )}
            </>
          )}
          {run.status === "preview" && ov.can_write && (
            <div className="flex flex-wrap items-center gap-3">
              {run.rows_error > 0 && (
                <label className="flex items-center gap-2">
                  <input type="checkbox" checked={skip} onChange={(e) => setSkip(e.target.checked)} />
                  {t("budget.fin.skipErrors", { count: run.rows_error })}
                </label>
              )}
              <button
                className="btn btn-primary"
                disabled={confirm.isPending || !file || (run.rows_error > 0 && !skip) || run.rows_ok === 0}
                onClick={() => confirm.mutate()}
              >
                {t("budget.fin.confirmImport", { count: run.rows_ok })}
              </button>
            </div>
          )}
          <ErrorNote error={confirm.error} />
        </section>
      )}

      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.recentImports")}</SectionTitle>
        <ErrorNote error={runs.error ?? rollback.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.data")}</Th>
              <Th>{t("budget.fin.file")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.profilo")}</Th>
              <Th>{t("budget.fin.stato")}</Th>
              <Th right>{t("budget.fin.imported")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budget.fin.alreadyPresent")}
              </Th>
              <Th />
            </>
          }
          empty={runs.data && runs.data.items.length === 0 ? t("budget.fin.noImports") : undefined}
        >
          {runs.data?.items.map((r) => (
            <tr key={r.id} className="border-b border-hair">
              <Td mono className="whitespace-nowrap">
                {date(r.created_at)}
              </Td>
              <Td>
                <span className="block max-w-56 [overflow-wrap:anywhere]">{r.file_name}</span>
              </Td>
              <Td hide="hidden md:table-cell">{r.profile ?? "—"}</Td>
              <Td>
                <Status s={r.status} />
              </Td>
              <Td right mono>
                {r.status === "preview" ? "—" : r.rows_ok}
              </Td>
              <Td right mono hide="hidden sm:table-cell">
                {r.rows_duplicate}
              </Td>
              <Td right>
                {r.status === "done" && ov.can_write && (
                  <button
                    className="text-[12px] text-muted underline hover:text-danger"
                    onClick={() => rollback.mutate(r.id)}
                  >
                    {t("budget.fin.annulla")}
                  </button>
                )}
              </Td>
            </tr>
          ))}
        </Table>
      </section>
    </>
  );
}

function ProfileEditor({
  target,
  fields,
  fieldLabel,
  header,
  profile,
  onSaved,
}: {
  target: ImportTarget;
  fields: Record<string, string>;
  fieldLabel: (k: string) => string;
  header: string[];
  profile?: { id: string; name: string; mapping: ImportMapping };
  onSaved: (id: string) => void;
}) {
  const t = useT();
  const [asNew, setAsNew] = useState(!profile);
  const [name, setName] = useState(profile?.name ?? "");
  const [m, setM] = useState<ImportMapping>(
    profile?.mapping ?? { columns: {}, date_format: "GG/MM/AAAA", decimal: ",", delimiter: ";", defaults: {} },
  );
  // Colonne: quelle del profilo più quelle lette dal file scelto.
  const cols = Array.from(new Set([...Object.keys(m.columns), ...header]));
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => financeApi.saveProfile(asNew ? null : profile!.id, name, m, target),
    onSuccess: (p) => {
      invalidate();
      onSaved(p.id);
    },
  });
  const setCol = (c: string, f: string) => {
    const next = { ...m.columns };
    if (f) next[c] = f;
    else delete next[c];
    setM({ ...m, columns: next });
  };
  const setDef = (f: string, v: string) => setM({ ...m, defaults: { ...(m.defaults ?? {}), [f]: v } });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-4">
        <Field label={t("budget.fin.profileName")}>
          <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.separator")}>
          <Select
            className="field"
            value={m.delimiter ?? ""}
            onChange={(e) => setM({ ...m, delimiter: e.target.value })}
          >
            <option value="">{t("budget.fin.automatico")}</option>
            <option value=";">{t("budget.fin.semicolon")}</option>
            <option value=",">{t("budget.fin.comma")}</option>
            <option value={"\t"}>{t("budget.fin.tabulation")}</option>
          </Select>
        </Field>
        <Field label={t("budget.fin.dateFormat")}>
          <Select
            className="field"
            value={m.date_format ?? ""}
            onChange={(e) => setM({ ...m, date_format: e.target.value })}
          >
            {DATE_FORMATS.map((d) => (
              <option key={d} value={d}>
                {d}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budget.fin.decimalSeparator")}>
          <Select className="field" value={m.decimal ?? ","} onChange={(e) => setM({ ...m, decimal: e.target.value })}>
            <option value=",">{t("budget.fin.commaDecimal")}</option>
            <option value=".">{t("budget.fin.dotDecimal")}</option>
          </Select>
        </Field>
      </div>
      <h4 className="label m-0 text-muted">{t("budget.fin.fileColumnsFields")}</h4>
      {cols.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.chooseAFileThe")}</p>}
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {cols.map((c) => (
          <label key={c} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] items-center gap-2">
            <span className="min-w-0 font-mono text-[12.5px] [overflow-wrap:anywhere]" title={c}>
              {c}
            </span>
            <Select className="field" value={m.columns[c] ?? ""} onChange={(e) => setCol(c, e.target.value)}>
              <option value="">{t("budget.fin.doNotImport")}</option>
              {Object.keys(fields).map((k) => (
                <option key={k} value={k}>
                  {fieldLabel(k)}
                </option>
              ))}
            </Select>
          </label>
        ))}
      </div>
      {target === "work_logs" ? (
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={t("import.ore.defaultElement")}>
            <input
              className="field font-mono"
              placeholder="PRJ-12"
              value={m.defaults?.element ?? ""}
              onChange={(e) => setDef("element", e.target.value.toUpperCase())}
            />
          </Field>
          <Field label={t("import.ore.defaultMember")}>
            <input
              className="field"
              type="email"
              value={m.defaults?.member ?? ""}
              onChange={(e) => setDef("member", e.target.value)}
            />
          </Field>
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={t("budget.fin.elementIfColumn")}>
            <input
              className="field font-mono"
              placeholder="DEM-12"
              value={m.defaults?.element ?? ""}
              onChange={(e) => setDef("element", e.target.value.toUpperCase())}
            />
          </Field>
          <Field label={t("budget.fin.categoryIfNoCode")}>
            <input
              className="field font-mono"
              placeholder="CONS"
              value={m.defaults?.category ?? ""}
              onChange={(e) => setDef("category", e.target.value)}
            />
          </Field>
          <Field label={t("budget.fin.typeIfMissing")}>
            <Select className="field" value={m.defaults?.kind ?? ""} onChange={(e) => setDef("kind", e.target.value)}>
              <option value="">{t("budget.fin.consuntivo")}</option>
              <option value="committed">{t("budget.fin.impegnato")}</option>
            </Select>
          </Field>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-3">
        {profile && (
          <label className="flex items-center gap-2 text-[12.5px]">
            <input type="checkbox" checked={asNew} onChange={(e) => setAsNew(e.target.checked)} />{" "}
            {t("budget.fin.saveAsNewProfile")}
          </label>
        )}
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("budget.fin.saveProfile")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

// ---------------------------------------------------------------------
// Tariffe e ore
// ---------------------------------------------------------------------

function RatesTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const rates = useQuery({ queryKey: ["finance", "rates"], queryFn: financeApi.rates });
  const logs = useQuery({
    queryKey: ["finance", "worklogs", richiesta ?? ""],
    queryFn: () => financeApi.workLogs(richiesta),
  });
  const [edit, setEdit] = useState<Rate | null>(null);
  const invalidate = useInvalidate();
  const del = useMutation({ mutationFn: financeApi.deleteRate, onSuccess: invalidate });
  const delLog = useMutation({ mutationFn: financeApi.deleteWorkLog, onSuccess: invalidate });
  const recompute = useMutation({ mutationFn: financeApi.recompute, onSuccess: invalidate });
  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.hourlyRates")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.ratesHelp")}</p>
        <ErrorNote error={rates.error ?? del.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.personOrRole")}</Th>
              <Th right>{t("budget.fin.rate")}</Th>
              <Th>{t("budget.fin.validity")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budget.fin.voci")}
              </Th>
              <Th />
            </>
          }
          empty={rates.data && rates.data.items.length === 0 ? t("budget.fin.noRates") : undefined}
        >
          {rates.data?.items.map((r) => (
            <tr key={r.id} className={`border-b border-hair ${r.valid_to && r.valid_to < today() ? "text-muted" : ""}`}>
              <Td>
                {r.member ? (
                  r.member
                ) : (
                  <span>
                    {t("budget.fin.role2")} <span className="font-mono">{r.role_key}</span>
                  </span>
                )}
                {r.note && <span className="block text-[11.5px] text-muted">{r.note}</span>}
              </Td>
              <Td right mono>
                {money(r.hourly_cents, r.currency, true)}/{t("budget.fin.hoursUnit")}
              </Td>
              <Td mono className="whitespace-nowrap">
                {date(r.valid_from)} → {r.valid_to ? date(r.valid_to) : t("budget.fin.ongoing")}
              </Td>
              <Td right mono hide="hidden sm:table-cell">
                {r.uses}
              </Td>
              <Td right>
                {ov.can_write && (
                  <span className="flex justify-end gap-3 text-[12px]">
                    <button className="text-accent underline" onClick={() => setEdit(r)}>
                      {t("budget.fin.modifica")}
                    </button>
                    <button className="text-muted underline hover:text-danger" onClick={() => del.mutate(r.id)}>
                      {t("budget.fin.elimina")}
                    </button>
                  </span>
                )}
              </Td>
            </tr>
          ))}
        </Table>
        {ov.can_write && <RateForm key={edit?.id ?? "nuova"} rate={edit} currency={cur} onDone={() => setEdit(null)} />}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle
          aside={
            ov.can_write ? (
              <button
                className="text-[12px] text-accent underline"
                disabled={recompute.isPending}
                onClick={() => recompute.mutate()}
              >
                {t("budget.fin.recompute")}
              </button>
            ) : undefined
          }
        >
          {t("budget.fin.hoursLogged")}
          {richiesta ? ` · ${richiesta}` : ""}
        </SectionTitle>
        {recompute.data && (
          <p className="m-0 text-[12.5px]">
            {t("budget.fin.recomputed", { costed: recompute.data.costed, missing: recompute.data.without_rate })}
          </p>
        )}
        <ErrorNote error={logs.error ?? delLog.error ?? recompute.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.data")}</Th>
              <Th>{t("budget.fin.richiesta")}</Th>
              <Th>{t("budget.fin.persona")}</Th>
              <Th right>{t("budget.fin.ore")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.ruolo")}</Th>
              <Th right>{t("budget.fin.costo")}</Th>
              <Th />
            </>
          }
          empty={logs.data && logs.data.items.length === 0 ? t("budget.fin.noHours") : undefined}
        >
          {logs.data?.items.map((w) => (
            <tr key={w.id} className="border-b border-hair">
              <Td mono className="whitespace-nowrap">
                {date(w.work_date)}
              </Td>
              <Td mono={!w.restricted}>
                {w.restricted ? <ConfidentialEntry /> : <span className="text-accent">{w.element_key}</span>}
              </Td>
              <Td>{w.member}</Td>
              <Td right mono>
                {fmtNumber(w.hours)}
              </Td>
              <Td hide="hidden md:table-cell">{w.role_key ?? "—"}</Td>
              <Td right mono>
                {w.cost_base_cents != null ? (
                  money(w.cost_base_cents, cur, true)
                ) : (
                  <span className="font-sans text-danger">{t("budget.fin.noRate")}</span>
                )}
                {w.hourly_cents != null && (
                  <span className="block font-sans text-[11px] text-muted">
                    {money(w.hourly_cents, w.rate_currency ?? cur, true)}/{t("budget.fin.hoursUnit")} ·{" "}
                    {w.rate_kind === "member" ? t("budget.fin.persona2") : t("budget.fin.role2")}
                  </span>
                )}
              </Td>
              <Td right>
                {ov.can_write && !w.restricted && (
                  <button
                    className="text-[12px] text-muted underline hover:text-danger"
                    onClick={() => delLog.mutate(w.id)}
                  >
                    {t("budget.fin.elimina")}
                  </button>
                )}
              </Td>
            </tr>
          ))}
        </Table>
        {ov.can_write && <WorkLogForm richiesta={richiesta} />}
      </section>
    </>
  );
}

function RateForm({ rate, currency, onDone }: { rate: Rate | null; currency: string; onDone: () => void }) {
  const t = useT();
  const [subject, setSubject] = useState<"role" | "member">(rate?.member_id ? "member" : "role");
  const [role, setRole] = useState(rate?.role_key ?? "");
  const [member, setMember] = useState(rate?.member_id ?? "");
  const [hourly, setHourly] = useState(rate ? centsToInput(rate.hourly_cents) : "");
  const [cur, setCur] = useState(rate?.currency ?? currency);
  const [from, setFrom] = useState(rate?.valid_from ?? today());
  const [to, setTo] = useState(rate?.valid_to ?? "");
  const [note, setNote] = useState(rate?.note ?? "");
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => {
      const r = {
        member_id: subject === "member" ? member : null,
        role_key: subject === "role" ? role : null,
        hourly_cents: parseMoney(hourly) ?? 0,
        currency: cur,
        valid_from: from,
        valid_to: to || null,
        note,
      };
      return rate ? financeApi.updateRate(rate.id, r) : financeApi.createRate(r);
    },
    onSuccess: () => {
      invalidate();
      onDone();
    },
  });
  return (
    <form
      className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-3 lg:grid-cols-[9rem_minmax(0,1fr)_8rem_5rem_9rem_9rem_auto] lg:items-end"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.per")}>
        <Select className="field" value={subject} onChange={(e) => setSubject(e.target.value as "role" | "member")}>
          <option value="role">{t("budget.fin.role2")}</option>
          <option value="member">{t("budget.fin.persona2")}</option>
        </Select>
      </Field>
      {subject === "role" ? (
        <Field label={t("budget.fin.ruolo")}>
          <input
            className="field font-mono"
            required
            placeholder={ROLE_EXAMPLE}
            value={role}
            onChange={(e) => setRole(e.target.value)}
          />
        </Field>
      ) : (
        <Field label={t("budget.fin.persona")}>
          <EntitySelect
            kind="member"
            noneLabel="—"
            className="field"
            required
            value={member}
            onChange={(v) => setMember(v)}
          />
        </Field>
      )}
      <Field label={t("budget.fin.hourlyRate")}>
        <input
          className="field text-right tabular"
          inputMode="decimal"
          required
          value={hourly}
          onChange={(e) => setHourly(e.target.value)}
        />
      </Field>
      <Field label={t("budget.fin.valuta")}>
        <input
          className="field font-mono uppercase"
          maxLength={3}
          value={cur}
          onChange={(e) => setCur(e.target.value.toUpperCase())}
        />
      </Field>
      <Field label={t("budget.fin.dal")}>
        <input className="field" type="date" required value={from} onChange={(e) => setFrom(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.inProgressEmpty")}>
        <input className="field" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
      </Field>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {rate ? t("budget.fin.salva") : t("budget.fin.add")}
        </button>
        {rate && (
          <button type="button" className="btn" onClick={onDone}>
            {t("budget.fin.annulla")}
          </button>
        )}
      </div>
      <Field label={t("budget.fin.nota")} wide>
        <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
      </Field>
      <div className="sm:col-span-3 lg:col-span-7">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

function WorkLogForm({ richiesta }: { richiesta?: string }) {
  const t = useT();
  const [f, setF] = useState({
    element: richiesta ?? "",
    member_id: "",
    work_date: today(),
    hours: "8",
    role_key: "",
    capitalizable: false,
  });
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () =>
      financeApi.createWorkLog({
        element: f.element.trim(),
        member_id: f.member_id || undefined,
        work_date: f.work_date,
        hours: Number(f.hours.replace(",", ".")),
        role_key: f.role_key || null,
        capitalizable: f.capitalizable,
      }),
    onSuccess: invalidate,
  });
  return (
    <form
      className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-3 lg:grid-cols-[8rem_minmax(0,1fr)_9rem_5rem_8rem_auto_auto] lg:items-end"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.richiesta")}>
        <ElementPick
          types={COST_TYPES}
          required
          value={f.element}
          onChange={(v) => setF({ ...f, element: v })}
          aria-label={t("budget.fin.richiesta")}
        />
      </Field>
      <Field label={t("budget.fin.persona")}>
        <EntitySelect
          kind="member"
          noneLabel={t("budget.fin.me")}
          className="field"
          value={f.member_id}
          onChange={(v) => setF({ ...f, member_id: v })}
        />
      </Field>
      <Field label={t("budget.fin.data")}>
        <input
          className="field"
          type="date"
          required
          value={f.work_date}
          onChange={(e) => setF({ ...f, work_date: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.ore")}>
        <input
          className="field text-right tabular"
          inputMode="decimal"
          required
          value={f.hours}
          onChange={(e) => setF({ ...f, hours: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.ruolo")}>
        <input
          className="field font-mono"
          placeholder={ROLE_EXAMPLE}
          value={f.role_key}
          onChange={(e) => setF({ ...f, role_key: e.target.value })}
        />
      </Field>
      <label className="flex items-center gap-2 pb-2">
        <input
          type="checkbox"
          checked={f.capitalizable}
          onChange={(e) => setF({ ...f, capitalizable: e.target.checked })}
        />
        {t("budget.fin.capitalizzabile")}
      </label>
      <button className="btn btn-primary" disabled={save.isPending}>
        {t("budget.fin.logHours")}
      </button>
      <div className="sm:col-span-3 lg:col-span-7">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------
// Earned value
// ---------------------------------------------------------------------

function EVTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const list = useQuery({ queryKey: ["finance", "ev"], queryFn: financeApi.projects });
  const [sel, setSel] = useState(richiesta ?? "");
  useEffect(() => {
    if (!sel && list.data?.items[0]) setSel(list.data.items[0].key);
  }, [list.data, sel]);
  const [activate, setActivate] = useState("");
  const invalidate = useInvalidate();
  const on = useMutation({
    mutationFn: () => financeApi.saveProject(activate.trim(), { ev_enabled: true }),
    onSuccess: (p) => {
      invalidate();
      setSel(p.key);
      setActivate("");
    },
  });
  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.projectsWithEarnedValue")}</SectionTitle>
        <ErrorNote error={list.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.progetto")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.metodo")}</Th>
              <Th right>{t("budget.fin.completion2")}</Th>
              <Th right>CPI</Th>
              <Th right>SPI</Th>
              <Th right hide="hidden sm:table-cell">
                EAC
              </Th>
            </>
          }
          empty={list.data && list.data.items.length === 0 ? t("budget.fin.evOptional") : undefined}
        >
          {list.data?.items.map((p) => {
            const l = p.latest;
            return (
              <tr
                key={p.key}
                className={`cursor-pointer border-b border-hair hover:bg-sel ${sel === p.key ? "bg-sel" : ""}`}
                onClick={() => setSel(p.key)}
              >
                <Td>
                  <span className="font-mono text-[12px] text-accent">{p.key}</span>{" "}
                  <span className="block max-w-72 break-words">{p.title}</span>
                </Td>
                <Td hide="hidden md:table-cell">{p.ev_method ? methodLabel(p.ev_method) : "—"}</Td>
                <Td right mono>
                  {pct(l?.percent_complete, 1)}
                </Td>
                <Td right mono className={l?.cpi != null && l.cpi < 1 ? "text-danger" : ""}>
                  {ratio(l?.cpi)}
                </Td>
                <Td right mono className={l?.spi != null && l.spi < 1 ? "text-danger" : ""}>
                  {ratio(l?.spi)}
                </Td>
                <Td right mono hide="hidden sm:table-cell">
                  {money(l?.eac_cents, cur)}
                </Td>
              </tr>
            );
          })}
        </Table>
        {ov.can_write && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              on.mutate();
            }}
          >
            <Field label={t("budget.fin.activateOnARequest")}>
              <ElementPick
                className="field w-72"
                required
                value={activate}
                onChange={setActivate}
                aria-label={t("budget.fin.activateOnARequest")}
              />
            </Field>
            <button className="btn" disabled={on.isPending}>
              {t("budget.fin.attiva")}
            </button>
            <ErrorNote error={on.error} />
          </form>
        )}
      </section>
      {sel && <EVDetail key={sel} refKey={sel} currency={cur} />}
    </>
  );
}

function EVDetail({ refKey, currency }: { refKey: string; currency: string }) {
  const t = useT();
  const p = useQuery({ queryKey: ["finance", "ev", refKey], queryFn: () => financeApi.project(refKey) });
  const [method, setMethod] = useState("");
  const [pc, setPc] = useState("");
  useEffect(() => {
    if (p.data) {
      setMethod(p.data.ev_method ?? "percent_complete");
      setPc(String(p.data.percent_complete));
    }
  }, [p.data]);
  const invalidate = useInvalidate();
  const save = useMutation({
    mutationFn: () =>
      financeApi.saveProject(refKey, {
        ev_enabled: true,
        ev_method: method,
        percent_complete: Number(pc.replace(",", ".")),
      }),
    onSuccess: invalidate,
  });
  const off = useMutation({
    mutationFn: () => financeApi.saveProject(refKey, { ev_enabled: false }),
    onSuccess: invalidate,
  });
  const snap = useMutation({ mutationFn: () => financeApi.snapshot(refKey), onSuccess: invalidate });
  if (p.error) return <ErrorNote error={p.error} />;
  if (!p.data) return null;
  const d = p.data;
  const l = d.latest;
  const kpis: [string, string, boolean?][] = [
    ["BAC", money(d.bac_cents, currency)],
    ["PV", money(l?.pv_cents, currency)],
    ["EV", money(l?.ev_cents, currency)],
    ["AC", money(l?.ac_cents, currency)],
    ["CPI", ratio(l?.cpi), l?.cpi != null && l.cpi < 1],
    ["SPI", ratio(l?.spi), l?.spi != null && l.spi < 1],
    ["EAC", money(l?.eac_cents, currency), l?.eac_cents != null && l.eac_cents > d.bac_cents],
  ];
  return (
    <section className="flex flex-col gap-4" aria-label={t("budget.fin.evOf", { key: d.key })}>
      <SectionTitle
        aside={
          <Link to="/e/$key" params={{ key: d.key }} className="text-[12px] text-accent underline">
            {t("budget.fin.openRequest")}
          </Link>
        }
      >
        {d.key} · {d.title}
      </SectionTitle>
      {d.message && <p className="m-0 text-[12.5px] text-muted">{d.message}</p>}
      <dl className="m-0 grid grid-cols-4 gap-x-6 gap-y-2 sm:grid-cols-7">
        {kpis.map(([k, v, bad]) => (
          <div key={k} className="flex flex-col">
            <dt className="label text-muted">{k}</dt>
            <dd className={`m-0 font-mono text-[15px] font-semibold tabular ${bad ? "text-danger" : ""}`}>{v}</dd>
          </div>
        ))}
      </dl>
      {d.curve && d.curve.length > 0 ? (
        <SCurve project={d} currency={currency} />
      ) : (
        <p className="m-0 text-muted">{t("budget.fin.noPlannedDatesDoNot")}</p>
      )}
      {d.snapshots && d.snapshots.length > 0 && (
        <details>
          <summary className="cursor-pointer text-[12.5px] text-muted hover:text-fg">
            {t("budget.fin.snapshotsTable", { count: d.snapshots.length })}
          </summary>
          <Table
            head={
              <>
                <Th>{t("budget.fin.mese")}</Th>
                <Th right>PV</Th>
                <Th right>EV</Th>
                <Th right>AC</Th>
                <Th right>%</Th>
                <Th right>CPI</Th>
                <Th right>SPI</Th>
              </>
            }
          >
            {d.snapshots.map((s) => (
              <tr key={s.period_end} className="border-b border-hair">
                <Td mono>
                  {fmtMonth(s.period_end)}
                  {s.manual ? (
                    <span className="ml-1 font-sans text-[11px] text-muted">{t("budget.fin.manuale")}</span>
                  ) : null}
                </Td>
                <Td right mono>
                  {money(s.pv_cents, currency)}
                </Td>
                <Td right mono>
                  {money(s.ev_cents, currency)}
                </Td>
                <Td right mono>
                  {money(s.ac_cents, currency)}
                </Td>
                <Td right mono>
                  {pct(s.percent_complete, 1)}
                </Td>
                <Td right mono>
                  {ratio(s.cpi)}
                </Td>
                <Td right mono>
                  {ratio(s.spi)}
                </Td>
              </tr>
            ))}
          </Table>
        </details>
      )}
      {d.can_edit && (
        <form
          className="flex flex-wrap items-end gap-3 border-t border-hair pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <Field label={t("budget.fin.metodo")}>
            <Select className="field w-auto" value={method} onChange={(e) => setMethod(e.target.value)}>
              {METHOD_KEYS.map((k) => (
                <option key={k} value={k}>
                  {methodLabel(k)}
                </option>
              ))}
            </Select>
          </Field>
          {method === "percent_complete" && (
            <Field label={t("budget.fin.completion")}>
              <input
                className="field w-24 text-right tabular"
                inputMode="decimal"
                value={pc}
                onChange={(e) => setPc(e.target.value)}
              />
            </Field>
          )}
          <button className="btn btn-primary" disabled={save.isPending}>
            {t("budget.fin.saveAndUpdate")}
          </button>
          <button type="button" className="btn" disabled={snap.isPending} onClick={() => snap.mutate()}>
            {t("budget.fin.todaySnapshot")}
          </button>
          <button type="button" className="btn btn-danger" disabled={off.isPending} onClick={() => off.mutate()}>
            {t("budget.fin.deactivate")}
          </button>
          <ErrorNote error={save.error ?? snap.error ?? off.error} />
        </form>
      )}
      <p className="m-0 text-[12px] text-muted">{t("budget.fin.evHelp")}</p>
    </section>
  );
}

// ---------------------------------------------------------------------
// Struttura: categorie, fonti, cambi, impostazioni
// ---------------------------------------------------------------------

/** Una fonte di finanziamento: nome e codice, con «Rinomina» e «Disattiva»/«Riattiva» per chi scrive. */
function FundingSourceRow({ f, canWrite }: { f: FundingSource; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [edit, setEdit] = useState<{ name: string; code: string } | null>(null);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateFundingSource(f.id, p),
    onSuccess: () => {
      setEdit(null);
      invalidate();
    },
  });
  if (edit)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={3}>
          <form
            className="flex flex-wrap items-end gap-2"
            aria-label={t("budget.fin.renameSource", { name: f.name })}
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate({ name: edit.name, code: edit.code });
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field w-64"
                required
                autoFocus
                value={edit.name}
                onChange={(e) => setEdit({ ...edit, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field w-28 font-mono"
                value={edit.code}
                onChange={(e) => setEdit({ ...edit, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("budget.fin.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEdit(null)}>
              {t("budget.fin.annulla")}
            </button>
            <ErrorNote error={save.error} />
          </form>
        </Td>
      </tr>
    );
  return (
    <tr className={`border-b border-hair ${f.active ? "" : "text-muted"}`}>
      <Td>
        {f.name}
        {!f.active && <span className="ml-2 text-[12px]">{t("budget.fin.spenta")}</span>}
      </Td>
      <Td mono>{f.code ?? "—"}</Td>
      <Td right>
        {canWrite && (
          <span className="inline-flex gap-3">
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              aria-label={t("budget.fin.renameSource", { name: f.name })}
              onClick={() => {
                save.reset();
                setEdit({ name: f.name, code: f.code ?? "" });
              }}
            >
              {t("budget.fin.rename")}
            </button>
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              disabled={save.isPending}
              onClick={() => save.mutate({ active: !f.active })}
            >
              {f.active ? t("budget.fin.deactivate") : t("budget.fin.reactivate")}
            </button>
          </span>
        )}
        {!edit && save.error ? <ErrorNote error={save.error} /> : null}
      </Td>
    </tr>
  );
}

/** Una categoria di costo: nome e codice si rinominano, si spegne e si riaccende. Natura e origine restano quelle. */
function CategoryRow({ c, canWrite }: { c: CostCategory; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [edit, setEdit] = useState<{ name: string; code: string } | null>(null);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateCategory(c.id, p),
    onSuccess: () => {
      setEdit(null);
      invalidate();
    },
  });
  if (edit)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={5}>
          <form
            className="flex flex-wrap items-end gap-2"
            aria-label={t("budget.fin.renameCategory", { name: c.name })}
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate({ name: edit.name, code: edit.code });
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field w-64"
                required
                autoFocus
                value={edit.name}
                onChange={(e) => setEdit({ ...edit, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field w-28 font-mono"
                value={edit.code}
                onChange={(e) => setEdit({ ...edit, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("budget.fin.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEdit(null)}>
              {t("budget.fin.annulla")}
            </button>
            <ErrorNote error={save.error} />
          </form>
        </Td>
      </tr>
    );
  return (
    <tr className={`border-b border-hair ${c.active ? "" : "text-muted"}`}>
      <Td>{c.name}</Td>
      <Td mono>{c.code ?? "—"}</Td>
      <Td mono>{c.nature.toUpperCase()}</Td>
      <Td hide="hidden sm:table-cell">
        {c.sourcing === "internal" ? t("budget.fin.interna") : t("budget.fin.esterna")}
      </Td>
      <Td right>
        {canWrite && (
          <span className="inline-flex gap-3">
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              aria-label={t("budget.fin.renameCategory", { name: c.name })}
              onClick={() => {
                save.reset();
                setEdit({ name: c.name, code: c.code ?? "" });
              }}
            >
              {t("budget.fin.rename")}
            </button>
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              disabled={save.isPending}
              onClick={() => save.mutate({ active: !c.active })}
            >
              {c.active ? t("budget.fin.deactivate") : t("budget.fin.reactivate")}
            </button>
          </span>
        )}
        {save.error ? <ErrorNote error={save.error} /> : null}
      </Td>
    </tr>
  );
}

/** Un cambio: chi scrive lo toglie se è un errore; se un costo l'ha già usato, il server rifiuta e la riga dice perché. */
function ExchangeRateRow({ x, base, canWrite }: { x: ExchangeRate; base: string; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const drop = useMutation({
    mutationFn: () => financeApi.deleteExchangeRate(x),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["finance", "fx"] }),
  });
  return (
    <tr className="border-b border-hair">
      <Td mono>{x.currency}</Td>
      <Td mono>{date(x.valid_on)}</Td>
      <Td right mono>
        {fmtNumber(x.rate_to_base, { maximumFractionDigits: 6 })} {base}
      </Td>
      {canWrite && (
        <Td right>
          <button
            className="text-[12px] text-muted underline hover:text-danger"
            aria-label={t("budget.fin.removeFxOf", { currency: x.currency, date: date(x.valid_on) })}
            disabled={drop.isPending}
            onClick={() => drop.mutate()}
          >
            {t("budget.fin.removeFx")}
          </button>
          {drop.error ? <ErrorNote error={drop.error} /> : null}
        </Td>
      )}
    </tr>
  );
}

function StructureTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const invalidate = useInvalidate();
  const rates = useQuery({ queryKey: ["finance", "fx"], queryFn: financeApi.exchangeRates });
  const [cat, setCat] = useState({ name: "", code: "", nature: "opex", sourcing: "external" });
  const addCat = useSingleSubmission({
    mutationFn: () => financeApi.createCategory(cat),
    onSuccess: () => {
      invalidate();
      setCat({ ...cat, name: "", code: "" });
    },
  });
  const [fs, setFs] = useState("");
  const addFs = useSingleSubmission({
    mutationFn: () => financeApi.createFundingSource(fs),
    onSuccess: () => {
      invalidate();
      setFs("");
    },
  });
  const [fx, setFx] = useState({ currency: "USD", valid_on: today(), rate: "" });
  const addFx = useMutation({
    mutationFn: () =>
      financeApi.setExchangeRate({
        currency: fx.currency,
        valid_on: fx.valid_on,
        rate_to_base: Number(fx.rate.replace(",", ".")),
      }),
    onSuccess: invalidate,
  });
  const [labor, setLabor] = useState(ov.settings.labor_category_id ?? "");
  const [basis, setBasis] = useState(ov.settings.portfolio_basis);
  const [th, setTh] = useState(ov.settings.alert_thresholds.join(", "));
  const saveSettings = useMutation({
    mutationFn: () =>
      financeApi.saveSettings({
        labor_category_id: labor || undefined,
        portfolio_basis: basis,
        alert_thresholds: th
          .split(/[,\s]+/)
          .filter(Boolean)
          .map(Number),
      }),
    onSuccess: invalidate,
  });
  const w = ov.can_write;
  return (
    <>
      <BudgetSettingsForm canWrite={w} currency={ov.settings.base_currency} />
      <section
        className="flex min-w-0 flex-col gap-3"
        aria-label={t("whoApproves.approva.tab")}
        data-testid="chi-approva-budget"
      >
        <SectionTitle>{t("whoApproves.approva.tab")}</SectionTitle>
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("whoApproves.approva.nota.budget")}</p>
        <WhoApproves stage="@budget" />
        <WhoApproves stage="@budget_transfer" />
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.impostazioni")}</SectionTitle>
        <form
          className="grid gap-3 sm:grid-cols-4 sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            saveSettings.mutate();
          }}
        >
          <Field label={t("budget.fin.valutaBase")}>
            <input
              className="field font-mono"
              disabled
              value={ov.settings.base_currency}
              title={t("budget.fin.chosenAtCreation")}
            />
          </Field>
          <Field label={t("budget.fin.costCategoryOf")}>
            <Select className="field" disabled={!w} value={labor} onChange={(e) => setLabor(e.target.value)}>
              {ov.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.financeView.portfolioBudget")}>
            <Select
              className="field"
              disabled={!w}
              value={basis}
              onChange={(e) => setBasis(e.target.value as "envelope" | "residual")}
            >
              <option value="residual">{t("budget.fin.residualBasis")}</option>
              <option value="envelope">{t("budget.fin.fiscalYearCeiling")}</option>
            </Select>
          </Field>
          <Field label={t("budget.fin.alertThresholds")}>
            <input className="field font-mono" disabled={!w} value={th} onChange={(e) => setTh(e.target.value)} />
          </Field>
          {w && (
            <button className="btn btn-primary justify-self-start" disabled={saveSettings.isPending}>
              {t("budget.fin.salva")}
            </button>
          )}
          <div className="sm:col-span-4">
            <ErrorNote error={saveSettings.error} />
          </div>
        </form>
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.costCategories")}</SectionTitle>
        <Table
          head={
            <>
              <Th>{t("budget.fin.nome")}</Th>
              <Th>{t("budget.fin.codice")}</Th>
              <Th>{t("budget.fin.nature")}</Th>
              <Th hide="hidden sm:table-cell">{t("budget.fin.source")}</Th>
              <Th />
            </>
          }
        >
          {ov.categories.map((c) => (
            <CategoryRow key={c.id} c={c} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="grid gap-2 sm:grid-cols-5 sm:items-end"
            onSubmit={(e) => {
              e.preventDefault();
              addCat.mutate();
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field"
                required
                value={cat.name}
                onChange={(e) => setCat({ ...cat, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field font-mono"
                value={cat.code}
                onChange={(e) => setCat({ ...cat, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <Field label={t("budget.fin.nature")}>
              <Select className="field" value={cat.nature} onChange={(e) => setCat({ ...cat, nature: e.target.value })}>
                <option value="opex">OPEX</option>
                <option value="capex">CAPEX</option>
              </Select>
            </Field>
            <Field label={t("budget.fin.source")}>
              <Select
                className="field"
                value={cat.sourcing}
                onChange={(e) => setCat({ ...cat, sourcing: e.target.value })}
              >
                <option value="internal">{t("budget.fin.interna")}</option>
                <option value="external">{t("budget.fin.esterna")}</option>
              </Select>
            </Field>
            <button className="btn" disabled={addCat.isPending}>
              {t("budget.fin.add")}
            </button>
            <div className="sm:col-span-5">
              <ErrorNote error={addCat.error} />
            </div>
          </form>
        )}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.fundingSources")}</SectionTitle>
        {/* ogni fonte si rinomina e si disattiva; quella spenta resta sulle righe che la usano. */}
        <Table
          head={
            <>
              <Th>{t("budget.fin.nome")}</Th>
              <Th>{t("budget.fin.codice")}</Th>
              <Th />
            </>
          }
          empty={ov.funding_sources.length === 0 ? t("budget.fin.noSource") : undefined}
        >
          {ov.funding_sources.map((f) => (
            <FundingSourceRow key={f.id} f={f} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              addFs.mutate();
            }}
          >
            <Field label={t("budget.fin.newSource")}>
              <input className="field w-64" required value={fs} onChange={(e) => setFs(e.target.value)} />
            </Field>
            <button className="btn" disabled={addFs.isPending}>
              {t("budget.fin.add")}
            </button>
            <ErrorNote error={addFs.error} />
          </form>
        )}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.fxTitle", { currency: ov.settings.base_currency })}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.everyEntryUsesThe")}</p>
        <ErrorNote error={rates.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.valuta")}</Th>
              <Th>{t("budget.fin.dal")}</Th>
              <Th right>{t("budget.fin.oneUnit")}</Th>
              {w && <Th />}
            </>
          }
          empty={rates.data && rates.data.items.length === 0 ? t("budget.fin.noFx") : undefined}
        >
          {rates.data?.items.map((x) => (
            <ExchangeRateRow key={x.currency + x.valid_on} x={x} base={ov.settings.base_currency} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              addFx.mutate();
            }}
          >
            <Field label={t("budget.fin.valuta")}>
              <input
                className="field w-20 font-mono uppercase"
                maxLength={3}
                required
                value={fx.currency}
                onChange={(e) => setFx({ ...fx, currency: e.target.value.toUpperCase() })}
              />
            </Field>
            <Field label={t("budget.fin.dal")}>
              <input
                className="field"
                type="date"
                required
                value={fx.valid_on}
                onChange={(e) => setFx({ ...fx, valid_on: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.fxIn", { currency: ov.settings.base_currency })}>
              <input
                className="field w-28 text-right tabular"
                inputMode="decimal"
                required
                value={fx.rate}
                onChange={(e) => setFx({ ...fx, rate: e.target.value })}
              />
            </Field>
            <button className="btn" disabled={addFx.isPending}>
              {t("budget.fin.saveChange")}
            </button>
            <ErrorNote error={addFx.error} />
          </form>
        )}
      </section>
      <LatestChanges area="finance" enabled={w} />
    </>
  );
}
