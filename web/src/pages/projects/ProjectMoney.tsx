import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { fundsApi, type MoneyYear, type ProjectMoney as Money } from "../../api/fundsApi";
import { projectKeys } from "../../api/projectsApi";
import { isoDay } from "../../api/tempoApi";
import { trancheKeys } from "../../api/trancheApi";
import { MoneyInput } from "../../components/MoneyInput";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { fmtDate, fmtDayMonth } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { amountText, moneyExact } from "../../lib/money";
import { BeforeRelease } from "./PlanMoneyLine";
import { isLate, nextInstallment, splitRest, written, type InstallmentTexts } from "./installments-model";

const moneyKey = (ref: string) => ["finance", "project-money", ref] as const;

/**
 * «Soldi del progetto»: chi li ha dati, quanti per ogni anno e le rate con cui arrivano. Se il budget è di un anno solo, di un
 * reparto e disponibile da subito, lo dicono già i numeri di «Budget e costi» e questa sezione non c'è.
 */
export function ProjectMoney({ refKey, currency }: { refKey: string; currency: string }) {
  const t = useT();
  const q = useQuery({ queryKey: moneyKey(refKey), queryFn: () => fundsApi.ofProject(refKey) });
  if (q.error) return <ErrorNote error={q.error} />;
  const m = q.data;
  if (!m?.can_see || !m.approved_cents) return null;
  if (!m.in_installments && !m.decided_by && !m.left_out && m.years.length < 2) return null;
  const eur = (v: number) => moneyExact(v, currency);
  const figures: [string, number][] = [
    [t("projectMoney.approvedBy", { payer: m.payers.join(", ") }), m.approved_cents],
    ...(m.asked_cents > m.approved_cents ? [[t("projectMoney.asked"), m.asked_cents] as [string, number]] : []),
  ];
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-label={t("projectMoney.title")}
      data-testid="soldi-del-progetto"
    >
      <SectionTitle>{t("projectMoney.title")}</SectionTitle>
      <dl className="m-0 flex flex-wrap gap-x-10 gap-y-3">
        {figures.map(([label, value]) => (
          <div key={label}>
            <dt className="text-[13px] text-muted">{label}</dt>
            <dd className="m-0">
              <span className="text-[20px] font-bold tabular">{eur(value)}</span>
              {m.years.length > 1 && (
                <span className="block text-[13px] text-muted">
                  {t("projectMoney.overYears", { count: m.years.length })}
                </span>
              )}
            </dd>
          </div>
        ))}
      </dl>
      {m.left_out && (
        <p className="m-0">
          {t("projectMoney.leftOut", { what: m.left_out })}{" "}
          {m.decided_by && t("projectMoney.decidedBy", { who: m.decided_by })}
        </p>
      )}
      <Years m={m} eur={eur} />
      {m.can_release && m.years.some((y) => nextInstallment(y) != null) && (
        <BeforeRelease check={m.check} currency={currency} />
      )}
      {m.years
        .filter((y) => y.installments.length > 0)
        .map((y) => (
          <Installments key={y.year_id} y={y} refKey={refKey} canRelease={m.can_release} eur={eur} />
        ))}
    </section>
  );
}

function Years({ m, eur }: { m: Money; eur: (v: number) => string }) {
  const t = useT();
  const cell = "border-b border-hair py-2 pr-4 align-top";
  const head = `${cell} text-left text-[13px] font-semibold text-muted`;
  return (
    <div className="flex flex-col gap-1">
      <h4 className="m-0 text-[14px] font-bold">{t("projectMoney.years")}</h4>
      <table className="w-full max-w-3xl border-collapse text-[14px]" aria-label={t("projectMoney.years")}>
        <thead>
          <tr>
            <th className={head}>{t("projectMoney.year")}</th>
            <th className={`${head} text-right`}>{t("projectMoney.assigned")}</th>
            {m.in_installments && <th className={`${head} text-right`}>{t("projectMoney.released")}</th>}
            <th className={`${head} pr-0 text-right`}>{t("projectMoney.spent")}</th>
          </tr>
        </thead>
        <tbody>
          {m.years.map((y) => {
            const promised = y.promised_cents > 0;
            return (
              <tr key={y.year_id || y.name} data-year={y.name}>
                <td className={cell}>
                  <strong>{y.name}</strong>
                  {promised && <span className="block text-[13px] text-flag">{t("projectMoney.promised")}</span>}
                </td>
                <td className={`${cell} text-right tabular`}>{eur(y.assigned_cents + y.promised_cents)}</td>
                {m.in_installments && (
                  <td className={`${cell} text-right tabular`}>{y.assigned_cents ? eur(y.released_cents) : ""}</td>
                )}
                <td className={`${cell} pr-0 text-right tabular`}>
                  {y.assigned_cents || y.spent_cents ? eur(y.spent_cents) : ""}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

/** Le rate di un anno: chi segue il fondo ne cambia gli importi e sblocca la prossima; gli altri le leggono. */
function Installments({
  y,
  refKey,
  canRelease,
  eur,
}: {
  y: MoneyYear;
  refKey: string;
  canRelease: boolean;
  eur: (v: number) => string;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [texts, setTexts] = useState<InstallmentTexts>({});
  const now = written(y, texts);
  const act = useMutation({
    mutationFn: (position?: number) =>
      position
        ? fundsApi.release(refKey, y.year_id, position)
        : fundsApi.saveInstallments(refKey, y.year_id, now.amounts),
    onSuccess: (m) => {
      setTexts({});
      qc.setQueryData(moneyKey(refKey), m);
      for (const queryKey of [trancheKeys.of(refKey), projectKeys.overview(refKey), ["todo"], ["todo-count"]])
        void qc.invalidateQueries({ queryKey });
    },
  });
  const next = nextInstallment(y);
  const today = isoDay(new Date());
  const open = y.installments.filter((r) => !r.released_at).length;
  const width = (v: number) => `${(100 * Math.max(0, Math.min(v, y.assigned_cents))) / Math.max(1, y.assigned_cents)}%`;
  return (
    <div className="flex max-w-3xl flex-col gap-3" data-testid={`rate-${y.name}`}>
      <h4 className="m-0 text-[14px] font-bold">{t("projectMoney.installments", { year: y.name })}</h4>
      <span
        role="img"
        className="relative block h-2.5 bg-hair"
        aria-label={t("projectMoney.bar", {
          spent: eur(y.spent_cents),
          released: eur(y.released_cents),
          total: eur(y.assigned_cents),
        })}
      >
        <span className="absolute inset-y-0 left-0 bg-muted/60" style={{ width: width(y.released_cents) }} />
        <span className="absolute inset-y-0 left-0 bg-fg" style={{ width: width(y.spent_cents) }} />
      </span>
      <p className={`m-0 ${y.spent_cents > y.released_cents ? "font-semibold text-danger" : ""}`}>
        {t("projectMoney.canUse", { released: eur(y.released_cents), total: eur(y.assigned_cents) })}{" "}
        {y.spent_cents > 0 && t("projectMoney.spentSoFar", { spent: eur(y.spent_cents) })}
      </p>
      {y.earlier_cents > 0 && (
        <p className="m-0 text-[13px] text-muted">{t("projectMoney.earlier", { amount: eur(y.earlier_cents) })}</p>
      )}
      <ol className="m-0 list-none p-0">
        {y.installments.map((r) => (
          <li
            key={r.position}
            data-installment={r.position}
            className="grid grid-cols-[minmax(0,1fr)_8rem_7rem] items-center gap-3 border-b border-hair py-2"
          >
            <span className="flex flex-col">
              <strong>{t("projectMoney.nth", { n: r.position })}</strong>
              <span className="text-[13px] text-muted">
                {t("projectMoney.when", { from: fmtDayMonth(r.due_on), to: fmtDayMonth(r.ends_on) })}
              </span>
              {isLate(r, today) && (
                <span className="text-[13px] font-semibold text-danger">{t("projectMoney.late")}</span>
              )}
              <span className="text-[13px] text-muted empty:hidden">
                {canRelease && r.position === next && r.due_on > today ? t("projectMoney.early") : ""}
              </span>
            </span>
            {canRelease && !r.released_at ? (
              <MoneyInput
                className="w-full"
                aria-label={t("projectMoney.amountOf", { n: r.position })}
                value={texts[r.position] ?? amountText(r.amount_cents)}
                onValue={(v) => setTexts((x) => ({ ...x, [r.position]: v }))}
              />
            ) : (
              <strong className="text-right tabular">{eur(r.amount_cents)}</strong>
            )}
            {r.released_at ? (
              <span className="text-[13px] font-semibold text-ok" title={r.released_by || undefined}>
                {t("projectMoney.releasedOn", { date: fmtDate(r.released_at) })}
              </span>
            ) : canRelease && r.position === next ? (
              <button
                type="button"
                className="btn btn-primary justify-center"
                disabled={act.isPending || now.missing !== 0 || now.changed}
                onClick={() => act.mutate(r.position)}
              >
                {t("projectMoney.release")}
              </button>
            ) : (
              <span className="text-[13px] text-muted">{r.amount_cents ? t("projectMoney.planned") : ""}</span>
            )}
          </li>
        ))}
      </ol>
      {canRelease && open > 0 && (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
          <strong className={now.missing === 0 ? "text-ok" : "text-danger"} aria-live="polite">
            {now.missing == null
              ? ""
              : now.missing > 0
                ? t("projectMoney.missing", { amount: eur(now.missing), total: eur(y.assigned_cents) })
                : now.missing < 0
                  ? t("projectMoney.tooMuch", { amount: eur(-now.missing), total: eur(y.assigned_cents) })
                  : t("projectMoney.covered", { total: eur(y.assigned_cents) })}
          </strong>
          {open > 1 && (
            <button type="button" className="text-accent underline" onClick={() => setTexts(splitRest(y))}>
              {t("projectMoney.split")}
            </button>
          )}
          {now.changed && (
            <span className="flex flex-wrap gap-2">
              <button
                type="button"
                className="btn btn-primary"
                disabled={act.isPending || now.missing == null}
                onClick={() => act.mutate(undefined)}
              >
                {t("projectMoney.save")}
              </button>
              <button type="button" className="btn" onClick={() => setTexts({})}>
                {t("common.cancel")}
              </button>
            </span>
          )}
        </div>
      )}
      <ErrorNote error={act.error} />
    </div>
  );
}
