// I soldi chiesti in più per un lavoro già approvato, dove li cerca chi li aspetta: il portale, la richiesta e il progetto.
import { useQuery } from "@tanstack/react-query";
import { moneyAskApi, moneyAskKeys, type AskBlocked, type MoneyAsk } from "../../api/moneyAskApi";
import { date } from "../../components/ui";
import { errorText } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { asksToShow, asSentence } from "./money-asks-model";

/** Il motivo per cui il budget non è partito, in parole. */
export function blockedText(b: AskBlocked): string {
  const params = b.params as Record<string, string | number> | undefined;
  return asSentence(errorText(b.code, String(params?.detail ?? ""), params));
}

/** Mostra le domande ancora aperte; se non ce ne sono, com'è finita l'ultima. Senza domande non mostra niente. */
export function MoneyAsks({ refKey }: { refKey: string }) {
  const t = useT();
  const q = useQuery({ queryKey: moneyAskKeys.of(refKey), queryFn: () => moneyAskApi.of(refKey) });
  const asks = asksToShow(q.data?.items ?? []);
  if (asks.length === 0) return null;
  return (
    <section
      className="flex max-w-3xl flex-col gap-2"
      aria-label={t("moneyAsk.title")}
      data-testid="soldi-chiesti"
      role="status"
    >
      {asks.map((a) => (
        <AskNote key={a.id} ask={a} />
      ))}
    </section>
  );
}

const TONE: Record<MoneyAsk["status"], string> = {
  to_send: "border-flag",
  submitted: "border-accent",
  approved: "border-ok",
  rejected: "border-flag",
  withdrawn: "border-hair",
};

function AskNote({ ask }: { ask: MoneyAsk }) {
  const t = useT();
  const less = ask.delta_cents < 0;
  const amount = moneyExact(Math.abs(ask.delta_cents));
  const open = ask.status === "to_send" || ask.status === "submitted";
  const granted = ask.granted_cents ?? ask.delta_cents;
  const title = () => {
    switch (ask.status) {
      case "submitted":
        return t(less ? "moneyAsk.waitingLess" : "moneyAsk.waiting", {
          amount,
          who: ask.waiting_on.join(", ") || t("moneyAsk.someone"),
        });
      case "to_send":
        return t(less ? "moneyAsk.stuckLess" : "moneyAsk.stuck", { amount });
      case "approved":
        if (less) return t("moneyAsk.grantedLess", { amount: moneyExact(Math.abs(granted)) });
        return granted === ask.delta_cents
          ? t("moneyAsk.granted", { amount })
          : t("moneyAsk.grantedPart", { amount: moneyExact(granted), asked: amount });
      default:
        return t(less ? "moneyAsk.refusedLess" : "moneyAsk.refused", { amount });
    }
  };
  return (
    <div
      className={`flex flex-col gap-0.5 border-l-[3px] bg-sel/40 px-3 py-2 ${TONE[ask.status]}`}
      data-testid={`soldi-chiesti-${ask.status}`}
    >
      <p className="m-0 font-semibold">{title()}</p>
      {ask.status === "to_send" && (
        <p className="m-0 text-[13.5px]">
          {ask.blocked && <>{t("moneyAsk.stuckWhy", { why: blockedText(ask.blocked) })} </>}
          {t("moneyAsk.stuckNext")}
        </p>
      )}
      {open && <p className="m-0 text-[13.5px]">{t("moneyAsk.meanwhile")}</p>}
      {!open && ask.decision_note && <p className="m-0 text-[13.5px] break-words">«{ask.decision_note}»</p>}
      <p className="m-0 text-[12.5px] break-words text-muted">
        {t("moneyAsk.by", { who: ask.asked_by || t("projects.common.none"), day: date(ask.asked_at) })}
        {ask.reason && ` · ${ask.reason}`}
      </p>
    </div>
  );
}
