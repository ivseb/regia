import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { financeApi, type EVProject } from "../../api";
import { SCurve, fmtMonth, ratio } from "../../components/finance-ui";
import { OptionSelect } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { Field } from "../budget/budget-ui";
import { Table, Td, Th } from "./finance-parts";
import { parsePercent, valueView, type ValueView } from "./value-model";

type Method = NonNullable<EVProject["ev_method"]>;
type Change = { ev_enabled: boolean; ev_method?: Method; percent_complete?: number };
const METHODS: Method[] = ["percent_complete", "work_packages", "milestones"];

/**
 * Il lavoro rispetto al piano e al budget (earned value), detto in parole: è facoltativo, e lo accende chi segue il progetto.
 * Chi non lo può accendere non vede niente finché non c'è.
 */
export function WorkValue({
  refKey,
  cur,
  used,
  planned,
}: {
  refKey: string;
  cur: string;
  used: number;
  planned?: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const q = useQuery({ queryKey: ["finance", "ev", refKey], queryFn: () => financeApi.project(refKey) });
  const save = useSingleSubmission({
    mutationFn: (change: Change) => financeApi.saveProject(refKey, change),
    onSuccess: (_, change) => {
      setEditing(change.ev_enabled && !change.ev_method);
      for (const k of ["finance", "projects"]) void qc.invalidateQueries({ queryKey: [k] });
    },
  });
  if (q.error) return <ErrorNote error={q.error} />;
  const d = q.data;
  if (!d) return null;
  if (!d.ev_enabled) {
    if (!d.can_edit || d.bac_cents <= 0) return null;
    return (
      <div className="flex flex-col items-start gap-2">
        <h3 className="m-0 text-[15px] font-bold">{t("workValue.title")}</h3>
        <p className="m-0 max-w-2xl text-[13.5px]">{t("workValue.offer")}</p>
        <button
          type="button"
          className="btn"
          disabled={save.isPending}
          // Con un piano la misura viene dalle attività; senza, la prima cosa da fare è scrivere a che punto si è.
          onClick={() => save.mutate(planned ? { ev_enabled: true, ev_method: "work_packages" } : { ev_enabled: true })}
        >
          {t("workValue.start")}
        </button>
        <ErrorNote error={save.error} />
      </div>
    );
  }
  const view = valueView(d, used);
  return (
    <div className="flex flex-col gap-3" data-testid="rispetto-al-piano">
      <div className="flex flex-wrap items-baseline gap-3">
        <h3 className="m-0 text-[15px] font-bold">{t("workValue.title")}</h3>
        {d.can_edit && !editing && (
          <button type="button" className="text-[13px] text-accent underline" onClick={() => setEditing(true)}>
            {t("workValue.edit")}
          </button>
        )}
      </div>
      {view ? <InWords v={view} cur={cur} /> : <p className="m-0 text-[13.5px]">{t("workValue.noBudget")}</p>}
      {editing && (
        <ValueForm
          key={`${d.ev_method}-${d.percent_complete}`}
          d={d}
          pending={save.isPending}
          onSave={(change) => save.mutate(change)}
          onCancel={() => setEditing(false)}
        />
      )}
      <ErrorNote error={save.error} />
      {view && <Months d={d} cur={cur} />}
    </div>
  );
}

/** A che punto è il lavoro, quanto è costato rispetto a ciò che vale, e dove si va a finire. */
function InWords({ v, cur }: { v: ValueView; cur: string }) {
  const t = useT();
  const eur = (n: number) => moneyExact(Math.abs(n), cur);
  // Una previsione al centesimo promette una precisione che non ha.
  const about = (n: number) => eur(Math.round(n / 100) * 100);
  const cost = v.extra > 0 ? "costMore" : v.extra < 0 ? "costLess" : "costSame";
  const end = v.end && (v.end.over > 0 ? "endOver" : v.end.over < 0 ? "endUnder" : "endSame");
  return (
    <div className="flex max-w-2xl flex-col gap-1.5 text-[14px]">
      <p className="m-0">
        <strong>{t("workValue.done", { done: v.done })}</strong>{" "}
        <span className={v.pace === "late" ? "text-danger" : ""}>
          {v.pace ? t(`workValue.${v.pace}`, { planned: v.planned ?? 0 }) : t("workValue.noDates")}
        </span>
      </p>
      <p className="m-0">
        {v.spent === 0
          ? t("workValue.noSpend")
          : t(`workValue.${cost}`, {
              month: fmtMonth(v.month, true),
              spent: eur(v.spent),
              worth: eur(v.worth),
              diff: eur(v.extra),
            })}
      </p>
      {v.end && end && (
        <p className={`m-0 ${v.end.over > 0 ? "font-semibold text-danger" : ""}`}>
          {t(`workValue.${end}`, { total: about(v.end.total), diff: about(v.end.over) })}
        </p>
      )}
    </div>
  );
}

/** Come si misura il lavoro fatto e, se lo si scrive a mano, a che punto è. */
function ValueForm({
  d,
  pending,
  onSave,
  onCancel,
}: {
  d: EVProject;
  pending: boolean;
  onSave: (change: Change) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [method, setMethod] = useState<Method>(d.ev_method ?? "percent_complete");
  const [text, setText] = useState(String(d.percent_complete).replace(".", ","));
  const percent = parsePercent(text);
  const byHand = method === "percent_complete";
  return (
    <form
      className="flex flex-col gap-3"
      aria-label={t("workValue.how")}
      onSubmit={(e) => {
        e.preventDefault();
        onSave({ ev_enabled: true, ev_method: method, percent_complete: byHand ? (percent ?? undefined) : undefined });
      }}
    >
      <div className="flex flex-wrap items-start gap-3">
        <Field label={t("workValue.how")} className="w-full max-w-md">
          <OptionSelect
            value={method}
            onChange={(v) => setMethod(v as Method)}
            options={METHODS.map((m) => ({ value: m, label: t(`workValue.method.${m}`) }))}
          />
        </Field>
        {byHand && (
          <Field label={t("workValue.percent")}>
            <input
              className="field w-28 text-right tabular"
              inputMode="decimal"
              value={text}
              aria-invalid={percent == null}
              onChange={(e) => setText(e.target.value)}
            />
          </Field>
        )}
      </div>
      {byHand && percent == null && (
        <p className="m-0 text-[13px] text-danger" role="alert">
          {t("workValue.percentBad")}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <button className="btn btn-primary" disabled={pending || (byHand && percent == null)}>
          {t("workValue.save")}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t("common.cancel")}
        </button>
        <button type="button" className="btn ml-auto" disabled={pending} onClick={() => onSave({ ev_enabled: false })}>
          {t("workValue.stop")}
        </button>
      </div>
    </form>
  );
}

/** Il grafico e i mesi, chiusi: servono a chi vuole vedere da dove vengono le frasi. */
function Months({ d, cur }: { d: EVProject; cur: string }) {
  const t = useT();
  const months = d.snapshots ?? [];
  const eur = (n: number) => moneyExact(n, cur);
  return (
    <details>
      <summary className="cursor-pointer text-[13px]">{t("workValue.months")}</summary>
      <div className="flex flex-col gap-4 pt-3">
        {d.curve && d.curve.length > 0 && <SCurve project={d} currency={cur} />}
        <Table
          head={
            <>
              <Th>{t("workValue.month")}</Th>
              <Th right>{t("budget.fui.pv")}</Th>
              <Th right>{t("budget.fui.ev")}</Th>
              <Th right>{t("budget.fui.ac")}</Th>
            </>
          }
        >
          {months.map((m) => (
            <tr key={m.period_end} className="border-b border-hair">
              <Td>{fmtMonth(m.period_end)}</Td>
              <Td right>{d.plan_start ? eur(m.pv_cents) : "—"}</Td>
              <Td right>{eur(m.ev_cents)}</Td>
              <Td right>{eur(m.ac_cents)}</Td>
            </tr>
          ))}
        </Table>
        {d.latest?.cpi != null && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("workValue.indexes", { cpi: ratio(d.latest.cpi), spi: ratio(d.latest.spi) })}
          </p>
        )}
      </div>
    </details>
  );
}
