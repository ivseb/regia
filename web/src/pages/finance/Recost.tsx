// Conferme che cambiano il costo delle ore: eliminare una tariffa e ricalcolare tutto. I numeri li calcola il server quando si apre la domanda.
import { useQuery } from "@tanstack/react-query";
import { financeApi, type Rate } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { money } from "../../components/finance-ui";
import { ErrorNote, Loading, date } from "../../components/ui";
import { fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { today } from "./finance-parts";

function RecostEffects({ rate, cur }: { rate?: string; cur: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["finance", "recompute-preview", rate ?? ""],
    queryFn: () => financeApi.recomputePreview(rate),
    gcTime: 0,
  });
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading rows={1} />;
  const d = q.data;
  if (!d.changed_hours && !d.uncosted_hours)
    return <p className="m-0 text-[13px]">{t(rate ? "budget.fin.rateUnused" : "budget.fin.recomputeNothing")}</p>;
  return (
    <div className="flex flex-col gap-1 text-[13px]">
      <p className="m-0 font-semibold">{t("common.whatHappens")}</p>
      <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
        {d.changed_hours > 0 && <li>{t("budget.fin.hoursChange", { hours: fmtNumber(d.changed_hours) })}</li>}
        {d.uncosted_hours > 0 && <li>{t("budget.fin.hoursLose", { hours: fmtNumber(d.uncosted_hours) })}</li>}
        <li>
          {t("budget.fin.hoursMoney", {
            before: money(d.before_cents, cur, true),
            after: money(d.after_cents, cur, true),
          })}
        </li>
        {d.closed_periods.length > 0 && (
          <li>{t("budget.fin.closedChange", { periods: d.closed_periods.join(", ") })}</li>
        )}
      </ul>
    </div>
  );
}

/** Elimina una tariffa; se vale ancora si propone la data di fine, che lascia il costo alle ore già registrate. */
export function DeleteRate({
  rate,
  cur,
  disabled,
  onDelete,
  onEnd,
}: {
  rate: Rate;
  cur: string;
  disabled: boolean;
  onDelete: () => void;
  onEnd: () => void;
}) {
  const t = useT();
  const running = rate.valid_from <= today() && (!rate.valid_to || rate.valid_to > today());
  return (
    <ConfirmStep
      link
      danger
      className="text-left"
      label={t("budget.fin.elimina")}
      question={t("budget.fin.deleteRateAsk", {
        who: rate.member ?? `${t("budget.fin.role2")} ${rate.role_key ?? ""}`,
        rate: money(rate.hourly_cents, rate.currency, true),
      })}
      confirmLabel={t("budget.fin.deleteRateYes")}
      disabled={disabled}
      testId={`elimina-tariffa-${rate.id}`}
      onConfirm={onDelete}
    >
      <RecostEffects rate={rate.id} cur={cur} />
      {running && rate.uses > 0 && (
        <p className="m-0 text-[13px]">
          {t("budget.fin.endRateInstead", { date: date(today()) })}{" "}
          <button type="button" className="touch-44 text-accent underline" onClick={onEnd}>
            {t("budget.fin.endRate")}
          </button>
        </p>
      )}
    </ConfirmStep>
  );
}

/** Ricalcola il costo di tutte le ore con le tariffe e i cambi di adesso. */
export function RecomputeCosts({
  cur,
  disabled,
  onConfirm,
}: {
  cur: string;
  disabled: boolean;
  onConfirm: () => void;
}) {
  const t = useT();
  return (
    <ConfirmStep
      link
      className="text-[12px]"
      label={t("budget.fin.recompute")}
      question={t("budget.fin.recomputeAsk")}
      confirmLabel={t("budget.fin.recompute")}
      disabled={disabled}
      testId="ricalcola-ore"
      onConfirm={onConfirm}
    >
      <RecostEffects cur={cur} />
    </ConfirmStep>
  );
}
