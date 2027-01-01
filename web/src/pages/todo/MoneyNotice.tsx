import type { ReactNode } from "react";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { moneyExact } from "../../lib/money";

const EVENTS = [
  "budget_rejected",
  "budget_deferred",
  "budget_freed",
  "money_asked",
  "money_granted",
  "money_refused",
  "days_granted",
  "close_proposed",
];

/** Gli avvisi sui soldi e sui giorni chiesti in più (internal/engine/notify/money_asks.go). */
export const isMoneyNotice = (event: string) => EVENTS.includes(event);

export function MoneyNotice({
  event,
  p,
  item,
}: {
  event: string;
  p: Record<string, unknown>;
  /** La richiesta o il progetto, con il suo collegamento. */ item: ReactNode;
}) {
  const t = useT();
  const amount = Number(p.amount_cents) || 0;
  const asked = Number(p.asked_cents) || 0;
  const variant = amount < 0 ? "Less" : event === "money_granted" && amount !== asked ? "Part" : "";
  return (
    <>
      {item}{" "}
      {t(`moneyAsk.notif.${event}${variant}` as Key, {
        amount: moneyExact(Math.abs(amount)),
        asked: moneyExact(asked),
        count: Number(p.days) || 0,
      })}
      {p.note ? ` «${String(p.note)}»` : ""}
    </>
  );
}
