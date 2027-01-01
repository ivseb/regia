import { tr } from "../../../i18n/core";
import { moneyExact } from "../../../lib/money";
import { isMoneyNotice, MoneyNotice } from "../MoneyNotice";
import { Rich, type NotificationText } from "./NotificationText";
import { str } from "./groups";

const moneyText = (cents: unknown) => moneyExact(Number(cents) || 0);

export function budgetNotice({ n, p, event, actor, key, t }: NotificationText) {
  // «Chiedi il budget alla finanza» (internal/api/todo/todo_budget.go).
  if (event === "budget_requested") return <Rich k="budget.notif.requested" slots={{ actor, key }} />;
  if (event === "area_assigned")
    return (
      <>
        {tr("budgetAreas.notif.assigned", {
          area: str(p.node),
          period: str(p.period),
          amount: moneyText(p.amount_cents),
        })}
      </>
    );
  if (event === "budget_reduced")
    return (
      <>
        {key}{" "}
        {tr("budget.notif.reduced", {
          approved: moneyText(p.approved_cents),
          presented: moneyText(p.presented_cents),
        })}
        {p.note ? ` «${str(p.note)}»` : ""}
      </>
    );
  if (event === "transfer_done")
    return (
      <>
        <span className="font-semibold text-flag">{tr("budget.notif.transferDoneLabel")}</span>{" "}
        {tr("budget.notif.transferDone", { amount: moneyText(p.amount_cents), from: str(p.from), to: str(p.to) })}
      </>
    );
  if (
    event === "promise_confirmed" ||
    event === "promise_removed" ||
    event === "promise_restored" ||
    event === "installment_released" ||
    event === "budget_lost"
  )
    return (
      <>
        {tr(`projectMoney.notif.${event}`, {
          project: n.element_key || t("work.notifications.anItem"),
          amount: moneyText(p.amount_cents),
          year: str(p.year),
        })}
        {p.note ? ` «${str(p.note)}»` : ""}
      </>
    );
  if (event === "budget_threshold")
    return (
      <>
        {tr("budget.notif.threshold", {
          key: str(p.key),
          percent: Number(p.percent) || 0,
          exposure: moneyText(p.exposure_cents),
          approved: moneyText(p.approved_cents),
        })}
      </>
    );
  if (event === "beyond_unlocked")
    return (
      <>
        {tr("budget.notif.beyondUnlocked", {
          key: str(p.key),
          spent: moneyText(p.spent_cents),
          unlocked: moneyText(p.unlocked_cents),
        })}
      </>
    );
  if (isMoneyNotice(event)) return <MoneyNotice event={event} p={p} item={key} />;
  if (event === "budget_overrun")
    return (
      <>
        <span className="font-semibold text-danger">{tr("budget.notif.overrunLabel")}</span>{" "}
        {tr("budget.notif.overrun", {
          key: str(p.key),
          exposure: moneyText(p.exposure_cents),
          approved: moneyText(p.approved_cents),
        })}
      </>
    );
  return (
    <>
      <span className="font-semibold text-flag">{tr("budget.notif.closing")}</span>{" "}
      {tr("budget.notif.text", {
        amount: moneyText(p.residual_cents),
        node: str(p.node),
        period: str(p.period),
        count: Number(p.days) || 0,
      })}
    </>
  );
}
