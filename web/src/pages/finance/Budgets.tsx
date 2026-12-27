import { MoneyInput } from "../../components/MoneyInput";
import { DecisionPath } from "../approvals/DecisionPath";
import {
  call,
  api,
  financeApi,
  type Budget,
  type BudgetKind,
  type FinOverview,
  type FinOverviewBudget,
  type LineInput,
} from "../../api";
import { Select } from "../../components/select";
import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { SubmitError } from "../approvals/SubmitError";
import { ErrorNote, SectionTitle, date, euroRange, useModuleDraft, useSingleSubmission } from "../../components/ui";
import { BudgetSource, NO_NODE, type SourceLine } from "../budget/BudgetSource";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { ConfidentialEntry, fmtMonth, versionLabel, money } from "../../components/finance-ui";
import { WithdrawApproval } from "../approvals/WithdrawApproval";
import { OpenApproval, BudgetChiDecide } from "../budget/BudgetChiDecide";
import { ElementPick } from "../budget/ElementPick";
import { Markdown } from "../../components/markdown";
import { Field, OutcomeTag, Status, Table, Td, Th, type WithOutcome, today, useInvalidate } from "./finance-parts";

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
      {fy && <Transfers ov={ov} fyID={fy.id} budgets={budgets.data?.items ?? []} />}
    </>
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
  amount: amountText(l.amount_cents),
  note: l.note ?? "",
});
const fromEdit = (l: EditLine): LineInput => ({
  cost_category_id: l.cost_category_id,
  funding_source_id: l.funding_source_id || null,
  period: l.period || null,
  amount_cents: parseAmount(l.amount) ?? 0,
  note: l.note || null,
});

const sourceLines = (ls: EditLine[]): SourceLine[] =>
  ls.map((l) => ({ period: l.period, cents: parseAmount(l.amount) ?? 0 }));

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
  const total = lines.reduce((s, l) => s + (parseAmount(l.amount) ?? 0), 0);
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
            <MoneyInput required value={l.amount} onValue={(text) => set(i, { amount: text })} />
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

export function BudgetDetail({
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

export function NewBudget({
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
    if (lines.length === 1 && lines[0].amount.trim() === "") setLines([{ ...lines[0], amount: amountText(estimate) }]);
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
  const cents = parseAmount(amount) ?? 0;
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
        amount_cents: parseAmount(amount) ?? 0,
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
            <MoneyInput required value={amount} onValue={setAmount} />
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
