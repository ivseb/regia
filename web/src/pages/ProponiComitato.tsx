// «Proponi al comitato» (verifica di usabilità, C33). Sulla richiesta, chi la segue (demand manager, PMO,
// amministratore) sceglie il comitato con sedute in programma e scrive che cosa chiede di decidere; la proposta
// arriva al segretario come cosa da fare e qui si vede a che punto è («la mette all'ordine del giorno il
// segretario…»). Non è un passaggio di fase: la richiesta resta dov'è.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi } from "../api";
import type { ElementDetail } from "../api";
import { ErrorNote } from "../ui";
import { Select } from "../select";
import { useT } from "../i18n/react";
import { fmtDate } from "../i18n/format";

/** Le proposte della richiesta e se chi guarda può proporla: la stessa query per il riquadro e per «Altro». */
export function useProposteComitato(detail: ElementDetail) {
  const el = detail.element;
  const key = el.key || el.id;
  const eligible = el.type === "business_request" && el.state_category !== "done" && el.state_category !== "cancelled";
  const q = useQuery({
    queryKey: ["comitato-proposte", key],
    queryFn: () => portfolioApi.proposals(key),
    enabled: eligible,
  });
  return { key, eligible, q, canPropose: eligible && !!q.data?.can_propose && q.data.bodies.length > 0 };
}

/**
 * Il riquadro sta nella testata solo quando serve: se c'è una proposta da seguire o se chi segue la richiesta ha
 * scelto «Proponi al comitato…» dal menu «Altro» (struttura delle pagine: le azioni secondarie stanno in «Altro»).
 */
export function ProponiComitato({
  detail,
  open,
  setOpen,
}: {
  detail: ElementDetail;
  open: boolean;
  setOpen: (v: boolean) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const { key, eligible, q } = useProposteComitato(detail);
  const [bodyId, setBodyId] = useState("");
  const [ask, setAsk] = useState("");
  // «Ritira la proposta»: chiede conferma in pagina (id della proposta in attesa di conferma).
  const [askWithdraw, setAskWithdraw] = useState<string | null>(null);
  const withdraw = useMutation({
    mutationFn: (id: string) => portfolioApi.withdrawProposal(id),
    onSuccess: () => {
      setAskWithdraw(null);
      void qc.invalidateQueries({ queryKey: ["comitato-proposte", key] });
      void qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  const send = useMutation({
    mutationFn: () => portfolioApi.propose(key, bodyId || q.data!.bodies[0]?.id, ask.trim()),
    onSuccess: () => {
      setOpen(false);
      setAsk("");
      void qc.invalidateQueries({ queryKey: ["comitato-proposte", key] });
    },
  });
  if (!eligible || !q.data) return null;
  const v = q.data;
  if (v.proposals.length === 0 && !(open && v.can_propose)) return null;
  const chosen = v.bodies.find((b) => b.id === (bodyId || v.bodies[0]?.id));
  return (
    <section
      aria-labelledby="proponi-comitato"
      className={`flex max-w-2xl min-w-0 flex-col gap-2 border-l-2 pl-3 text-[13px] ${open ? "border-flag" : "border-hair"}`}
      data-testid="proponi-comitato"
    >
      <h3 id="proponi-comitato" className={`m-0 text-[13px] ${open ? "font-semibold" : "font-normal text-muted"}`}>
        {t("comitato.status.title")}
      </h3>
      {v.proposals.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {v.proposals.map((p) => (
            <li key={p.id} className="flex flex-col gap-0.5" data-testid={`proposta-${p.status}`}>
              <span>
                {p.status === "open" &&
                  t("comitato.status.open", {
                    body: p.body,
                    when: fmtDate(p.created_at),
                    who: t(p.decider_role === "chair" ? "comitato.role.chair" : "comitato.role.secretary", {
                      name: p.decider,
                    }),
                  })}
                {p.status === "added" &&
                  t("comitato.status.added", { body: p.body, when: p.meeting_at ? fmtDate(p.meeting_at) : "" })}
                {p.status === "declined" &&
                  (p.resolved_by
                    ? t("comitato.status.declined", { who: p.resolved_by, body: p.body, note: p.resolved_note })
                    : t("comitato.status.declinedNoBy", { body: p.body, note: p.resolved_note }))}
                {p.status === "withdrawn" && t("comitato.status.withdrawn", { body: p.body })}
                {p.status === "added" && p.meeting_id && (
                  <>
                    {" "}
                    <Link to="/governance/sedute/$id" params={{ id: p.meeting_id }} className="text-accent underline">
                      {t("comitato.status.addedLink")}
                    </Link>
                  </>
                )}
              </span>
              <span className="text-[12.5px] text-muted">{t("comitato.status.ask", { ask: p.ask })}</span>
              {p.can_withdraw && askWithdraw !== p.id && (
                <button
                  type="button"
                  className="touch-44 self-start text-[12.5px] text-accent underline"
                  onClick={() => setAskWithdraw(p.id)}
                  data-testid="proposta-ritira"
                >
                  {t("comitato.withdraw.open")}
                </button>
              )}
              {p.can_withdraw && askWithdraw === p.id && (
                <div
                  role="alertdialog"
                  aria-labelledby={`ritira-${p.id}`}
                  className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
                  data-testid="proposta-ritira-conferma"
                >
                  <p id={`ritira-${p.id}`} className="m-0">
                    {t("comitato.withdraw.confirm", { body: p.body, who: p.decider })}
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      className="btn btn-primary touch-44"
                      disabled={withdraw.isPending}
                      onClick={() => withdraw.mutate(p.id)}
                    >
                      {t("comitato.withdraw.yes")}
                    </button>
                    <button type="button" className="btn touch-44" onClick={() => setAskWithdraw(null)}>
                      {t("comitato.withdraw.no")}
                    </button>
                  </div>
                  <ErrorNote error={withdraw.error} />
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {v.can_propose && !open && v.bodies.length > 0 && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <button
            type="button"
            className="btn touch-44"
            disabled={v.bodies.length === 0}
            onClick={() => setOpen(true)}
            data-testid="proponi-comitato-apri"
          >
            {t("comitato.propose.open")}
          </button>
        </div>
      )}
      {v.can_propose && open && chosen && (
        <form
          className="flex flex-col gap-3"
          aria-label={t("comitato.propose.title")}
          onSubmit={(e) => {
            e.preventDefault();
            if (ask.trim()) send.mutate();
          }}
        >
          <p className="m-0 text-muted">{t("comitato.propose.hint")}</p>
          <div className="flex flex-col gap-1">
            <span className="label">{t("comitato.propose.body")}</span>
            <Select
              aria-label={t("comitato.propose.body")}
              className="field"
              value={chosen.id}
              onChange={(e) => setBodyId(e.target.value)}
            >
              {v.bodies.map((b) => (
                <option key={b.id} value={b.id}>
                  {t("comitato.propose.bodyOption", {
                    name: b.name,
                    date: b.next_meeting_at ? fmtDate(b.next_meeting_at) : "",
                  })}
                </option>
              ))}
            </Select>
          </div>
          <label className="flex flex-col gap-1">
            <span className="label">{t("comitato.propose.ask")}</span>
            <textarea
              className="field min-h-[64px]"
              required
              maxLength={2000}
              value={ask}
              onChange={(e) => setAsk(e.target.value)}
            />
            <span className="text-[12px] text-muted">{t("comitato.propose.askHint")}</span>
          </label>
          <p className="m-0 text-muted">
            {t("comitato.propose.next", {
              who: t(chosen.decider_role === "chair" ? "comitato.role.chair" : "comitato.role.secretary", {
                name: chosen.decider,
              }),
            })}
          </p>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={!ask.trim() || send.isPending}>
              {t("comitato.propose.send")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
              {t("comitato.propose.cancel")}
            </button>
          </div>
          <ErrorNote error={send.error} />
        </form>
      )}
    </section>
  );
}
