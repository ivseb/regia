// Le azioni di due voci del «Da fare»:
// - «Il richiedente chiede di chiuderla»: chi segue la richiesta la chiude o risponde senza chiuderla;
// - «Proposta per il comitato»: il segretario la aggiunge alla prossima seduta o dice perché no.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { portfolioApi } from "../../api";
import { reportApi } from "../../api/reportApi";
import type { TodoItem } from "../../api/todoApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { useRefreshTodo, type DoneMsg } from "./TodoParts";

type Mode = null | "close" | "reply";

export function CloseAskedActions({
  it,
  onDone,
  open,
}: {
  it: TodoItem;
  onDone: (msg: DoneMsg) => void;
  open: React.ReactNode;
}) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [mode, setMode] = useState<Mode>(null);
  const [note, setNote] = useState("");
  const m = useMutation({
    mutationFn: () => reportApi.answerClose(it.id, mode === "close" ? "close" : "decline", note.trim()),
    onSuccess: () => {
      onDone(t("requesterWithdrawal.todo.done", { key: it.key ?? it.title }));
      refresh();
    },
  });
  const canClose = !!it.step;
  return (
    <div className="flex flex-col gap-2">
      <div role="group" className="flex flex-wrap items-center gap-2">
        {canClose && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            aria-expanded={mode === "close"}
            onClick={() => setMode(mode === "close" ? null : "close")}
          >
            {t("requesterWithdrawal.todo.close")}
          </button>
        )}
        <button
          type="button"
          className={`btn touch-44 ${canClose ? "" : "btn-primary"}`}
          aria-expanded={mode === "reply"}
          onClick={() => setMode(mode === "reply" ? null : "reply")}
        >
          {t("requesterWithdrawal.todo.reply")}
        </button>
        {open}
      </div>
      {!canClose && <p className="m-0 text-[12.5px] text-muted">{t("requesterWithdrawal.todo.noClose")}</p>}
      {mode && (
        <form
          className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t(
            mode === "close" ? "requesterWithdrawal.todo.closeTitle" : "requesterWithdrawal.todo.replyTitle",
            {
              key: it.key ?? "",
            },
          )}
          onSubmit={(e) => {
            e.preventDefault();
            if (mode === "close" || note.trim()) m.mutate();
          }}
        >
          <p className="m-0 text-[13px]">
            {t(mode === "close" ? "requesterWithdrawal.todo.closeWhat" : "requesterWithdrawal.todo.replyWhat")}
          </p>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">{t("requesterWithdrawal.todo.note")}</span>
            <textarea
              className="field min-h-16"
              required={mode === "reply"}
              maxLength={2000}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={m.isPending || (mode === "reply" && !note.trim())}>
              {t(mode === "close" ? "requesterWithdrawal.todo.close" : "requesterWithdrawal.todo.replySend")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setMode(null)}>
              {t("requesterWithdrawal.cancel")}
            </button>
          </div>
          <ErrorNote error={m.error} />
        </form>
      )}
    </div>
  );
}

export function MeetingProposalActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [declining, setDeclining] = useState(false);
  const [note, setNote] = useState("");
  const add = useMutation({
    mutationFn: () => portfolioApi.addProposal(it.id),
    onSuccess: (m) => {
      onDone({
        text: t("committee.todo.added", { key: it.key ?? it.title, date: fmtDate(m.scheduled_at) }),
        link: { label: t("committee.todo.openMeeting"), to: "/governance/meetings/$id", params: { id: m.id } },
      });
      refresh();
    },
  });
  const decline = useMutation({
    mutationFn: () => portfolioApi.declineProposal(it.id, note.trim()),
    onSuccess: () => {
      onDone(t("requesterWithdrawal.todo.done", { key: it.key ?? it.title }));
      refresh();
    },
  });
  return (
    <div className="flex flex-col gap-2">
      <div role="group" className="flex flex-wrap items-center gap-2">
        {it.context_id ? (
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={add.isPending}
            onClick={() => add.mutate()}
          >
            {t("committee.todo.add")}
          </button>
        ) : (
          <>
            <span className="text-[12.5px] text-muted">{t("committee.todo.noMeeting")}</span>
            <Link to="/governance" className="btn touch-44 no-underline">
              {t("committee.todo.calendar")}
            </Link>
          </>
        )}
        <button
          type="button"
          className="btn touch-44"
          aria-expanded={declining}
          onClick={() => setDeclining(!declining)}
        >
          {t("committee.todo.decline")}
        </button>
      </div>
      <ErrorNote error={add.error} />
      {declining && (
        <form
          className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t("committee.todo.declineWhy")}
          onSubmit={(e) => {
            e.preventDefault();
            if (note.trim()) decline.mutate();
          }}
        >
          <p className="m-0 text-[13px]">{t("committee.todo.declineWhat")}</p>
          <label className="flex flex-col gap-1">
            <span className="label text-muted">{t("committee.todo.declineWhy")}</span>
            <textarea
              className="field min-h-16"
              required
              maxLength={2000}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={decline.isPending || !note.trim()}>
              {t("committee.todo.declineSend")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setDeclining(false)}>
              {t("requesterWithdrawal.cancel")}
            </button>
          </div>
          <ErrorNote error={decline.error} />
        </form>
      )}
    </div>
  );
}
