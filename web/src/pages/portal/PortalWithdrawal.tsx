import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api } from "../../api";
import { reportApi, type PortalRequest } from "../../api/reportApi";
import { ErrorNote, date } from "../../components/ui";
import { useT } from "../../i18n/react";

/** «Non mi serve più»: ritira subito con la conferma, oppure chiede di chiuderla a chi la segue. */
export function WithdrawBox({ r, onDone }: { r: PortalRequest; onDone: () => void }) {
  const t = useT();
  const w = r.withdraw!;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const m = useMutation({
    mutationFn: async () => {
      if (w.mode === "now") await api.transition(r.id, w.to!, text.trim() || undefined);
      else await reportApi.askClose(r.key, text.trim());
    },
    onSuccess: () => {
      setOpen(false);
      setText("");
      onDone();
    },
  });
  const required = w.mode === "ask" || !!w.comment_required;
  const who = w.decider;
  if (w.mode === "ask" && w.pending) {
    return (
      <div
        className="flex max-w-2xl flex-col gap-1 border-l-2 border-flag pl-3 text-[14px]"
        data-testid="ritiro-chiesto"
      >
        <span>{t("requesterWithdrawal.pending", { when: date(w.pending.at), who })}</span>
        <span className="text-[12.5px] text-muted">
          {t("requesterWithdrawal.pendingReason", { reason: w.pending.reason })}
        </span>
      </div>
    );
  }
  return (
    <div className="flex max-w-2xl flex-col gap-2" data-testid="ritiro">
      {w.mode === "ask" && w.last?.answer === "declined" && (
        <p className="m-0 border-l-2 border-hair pl-3 text-[13px]" data-testid="ritiro-risposta">
          {w.last.answered_by
            ? t("requesterWithdrawal.declined", { who: w.last.answered_by, note: w.last.answer_note ?? "" })
            : t("requesterWithdrawal.declinedNoBy", { note: w.last.answer_note ?? "" })}
        </p>
      )}
      {!open ? (
        <button
          type="button"
          className="btn min-h-[44px] self-start md:min-h-0"
          onClick={() => setOpen(true)}
          data-testid="ritiro-apri"
        >
          {t("requesterWithdrawal.button")}
        </button>
      ) : (
        <form
          className="flex flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t(w.mode === "now" ? "requesterWithdrawal.now.title" : "requesterWithdrawal.ask.title")}
          onSubmit={(e) => {
            e.preventDefault();
            if (!required || text.trim()) m.mutate();
          }}
        >
          <h3 className="m-0 text-[14px] font-semibold">
            {t(w.mode === "now" ? "requesterWithdrawal.now.title" : "requesterWithdrawal.ask.title")}
          </h3>
          <p className="m-0 text-[13px]">
            {w.mode === "now"
              ? t("requesterWithdrawal.now.what", { to: w.to ?? "" })
              : t("requesterWithdrawal.ask.what", { who })}
          </p>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">
              {t(
                w.mode === "ask"
                  ? "requesterWithdrawal.ask.why"
                  : required
                    ? "requesterWithdrawal.now.whyRequired"
                    : "requesterWithdrawal.now.why",
              )}
            </span>
            <textarea
              className="field min-h-16"
              required={required}
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary min-h-[44px] md:min-h-0"
              disabled={m.isPending || (required && !text.trim())}
            >
              {t(w.mode === "now" ? "requesterWithdrawal.now.confirm" : "requesterWithdrawal.ask.confirm")}
            </button>
            <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setOpen(false)}>
              {t("requesterWithdrawal.cancel")}
            </button>
          </div>
          <ErrorNote error={m.error} />
        </form>
      )}
    </div>
  );
}
