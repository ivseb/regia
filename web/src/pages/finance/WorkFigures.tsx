import type { WorkMoney } from "../../api";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** I soldi di un lavoro in cinque parole, le stesse ovunque: stima, approvato, ordinato, speso, resta. */
export function WorkFigures({
  w,
  currency,
}: {
  w: Pick<
    WorkMoney,
    "estimate_low_cents" | "estimate_high_cents" | "approved_cents" | "ordered_cents" | "spent_cents" | "left_cents"
  >;
  currency: string;
}) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, currency);
  const { estimate_low_cents: low, estimate_high_cents: high } = w;
  const estimate =
    !low && !high
      ? t("money.noneF")
      : low && high && low !== high
        ? t("money.range", { from: eur(low), to: eur(high) })
        : eur(high || low);
  const over = w.left_cents < 0;
  const figures = [
    ["estimate", estimate, "estimate"],
    ["approved", w.approved_cents ? eur(w.approved_cents) : t("money.none"), "approved"],
    ["ordered", eur(w.ordered_cents), "ordered"],
    ["spent", eur(w.spent_cents), "spent"],
    [over ? "over" : "left", eur(Math.abs(w.left_cents)), over ? "over" : "left"],
  ] as const;
  return (
    <dl className="m-0 grid grid-cols-[repeat(auto-fit,minmax(8rem,1fr))] gap-x-5 gap-y-3" data-testid="cinque-numeri">
      {figures.map(([word, value, hint]) => (
        <div key={word} className="flex min-w-0 flex-col">
          <dt className="text-[12.5px]">{t(`money.word.${word}`)}</dt>
          <dd
            className={`m-0 text-[17px] leading-tight font-bold break-words tabular ${word === "over" ? "text-danger" : ""}`}
          >
            {value}
          </dd>
          <dd className="m-0 text-[12px] text-muted">{t(`money.hint.${hint}`)}</dd>
        </div>
      ))}
    </dl>
  );
}
