import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { financeApi, type CostFilter, type FinOverview, type BudgetOverrun } from "../../api";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { ErrorNote, date, useSingleSubmission } from "../../components/ui";
import { moneyExact, parseAmount } from "../../lib/money";
import { SOURCE_KEYS, ConfidentialEntry, money, sourceLabel } from "../../components/finance-ui";
import { COST_TYPES, ElementPick } from "../budget/ElementPick";
import { ConfirmCostDelete, Field, Table, Td, Th, today, useInvalidate } from "./finance-parts";

// Scheda «Costi»: le voci di costo con i filtri e la registrazione a mano.

// Voci di costo
export function CostsTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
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
        amount_cents: parseAmount(f.amount) ?? 0,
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
        <MoneyInput required value={f.amount} onValue={(text) => setF({ ...f, amount: text })} />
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
