// «Chiedi il ritiro o una modifica». Dopo la presa in carico il richiedente
// non ha più passaggi sulla richiesta e non sa come chiedere di ritirarla o di cambiarla. Qui lo scrive:
// la domanda va nei commenti con una menzione al demand manager, che la ritira («Ritira su richiesta del
// richiedente», nel processo di partenza) o la rimanda in bozza. Nessun passaggio nuovo per il richiedente:
// decide chi gestisce la domanda.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { collab, type ElementDetail } from "../../api";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { MutError } from "../../components/adminUi";

const REQUESTER_ROLES = ["requester", "business_owner"];

export function AskWithdrawal({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const me = useMe();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [kind, setKind] = useState<"withdraw" | "change">("withdraw");
  const [text, setText] = useState("");
  const [sent, setSent] = useState(false);
  const el = detail.element;
  const key = el.key || el.id;
  const memberId = me.data?.active_tenant?.member_id;
  const managers = detail.stakeholders.filter((s) => s.role === "demand_manager" && s.member_id).map((s) => s.name);
  const send = useMutation({
    mutationFn: () => {
      const tag = managers.map((n) => `@${n}`).join(" ");
      const head = t(kind === "withdraw" ? "askWithdrawal.bodyWithdraw" : "askWithdrawal.bodyChange");
      return collab.addComment(key, `${tag ? tag + " " : ""}${head}\n\n${text.trim()}`);
    },
    onSuccess: () => {
      setSent(true);
      setOpen(false);
      setText("");
      void qc.invalidateQueries({ queryKey: ["comments", key] });
      void qc.invalidateQueries({ queryKey: ["activity"] });
    },
  });
  const mine = detail.stakeholders.some(
    (s) => memberId && s.member_id === memberId && REQUESTER_ROLES.includes(s.role),
  );
  // Solo a chi ha chiesto, a lavoro avviato (dopo Inviata) e quando non ha più passaggi suoi.
  const working = el.state_category === "in_progress";
  if (el.type !== "business_request" || !mine || !working || detail.transitions.length > 0) return null;
  const who = managers.length ? managers.join(", ") : t("askWithdrawal.dm");
  if (sent) {
    return (
      <div role="status" className="border-l-2 border-accent pl-3 text-[13px]" data-testid="chiedi-ritiro-fatto">
        {t("askWithdrawal.done", { who })}
      </div>
    );
  }
  return (
    <section
      aria-labelledby="chiedi-ritiro"
      className={`flex max-w-2xl min-w-0 flex-col gap-2 border-l-2 pl-3 text-[13px] ${open ? "border-flag" : "border-hair"}`}
      data-testid="chiedi-ritiro"
    >
      <h3 id="chiedi-ritiro" className={`m-0 text-[13px] ${open ? "font-semibold" : "font-normal text-muted"}`}>
        {t("askWithdrawal.title")}
      </h3>
      {!open ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-muted">{t("askWithdrawal.teaser", { who })}</span>
          <button type="button" className="btn" onClick={() => setOpen(true)}>
            {t("askWithdrawal.open")}
          </button>
        </div>
      ) : (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (text.trim()) send.mutate();
          }}
        >
          <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
            <legend className="label mb-1">{t("askWithdrawal.what")}</legend>
            <label className="flex items-center gap-2">
              <input
                type="radio"
                name="chiedi-ritiro-tipo"
                checked={kind === "withdraw"}
                onChange={() => setKind("withdraw")}
              />
              {t("askWithdrawal.withdraw")}
            </label>
            <label className="flex items-center gap-2">
              <input
                type="radio"
                name="chiedi-ritiro-tipo"
                checked={kind === "change"}
                onChange={() => setKind("change")}
              />
              {t("askWithdrawal.change")}
            </label>
          </fieldset>
          <label className="flex flex-col gap-1">
            <span className="label">{t("askWithdrawal.why")}</span>
            <textarea
              className="field min-h-[64px]"
              required
              value={text}
              maxLength={4000}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <p className="m-0 text-muted">
            {t(kind === "withdraw" ? "askWithdrawal.nextWithdraw" : "askWithdrawal.nextChange", { who })}
          </p>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary" disabled={!text.trim() || send.isPending}>
              {t("askWithdrawal.send")}
            </button>
            <button type="button" className="btn" onClick={() => setOpen(false)}>
              {t("askWithdrawal.cancel")}
            </button>
          </div>
          <MutError errors={[send.error]} />
        </form>
      )}
    </section>
  );
}
