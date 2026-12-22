import { useState } from "react";
import type { Lead, LeadState } from "../../api/discoveryNotebookApi";
import { fmtDate } from "../../i18n/format";
import type { Desk } from "./model";
import { LeadEditor } from "./LeadEditor";
import { LeadForm } from "./LeadForm";
import { leadChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { childLeads } from "./today";

type Mode = "" | "ask" | "answer" | "next" | "wait" | "edit";

/** Il testo di un esito: si aggiunge agli appunti della pista, senza coprire quelli già scritti. */
function Outcome({
  d,
  lead,
  state,
  label,
  close,
}: {
  d: Desk;
  lead: Lead;
  state: LeadState;
  label: string;
  close: () => void;
}) {
  const t = useN();
  const save = useSaveEntry(d);
  const [text, write] = useState("");
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const note = [lead.note, text.trim()].filter(Boolean).join("\n");
        save.mutate(leadChange({ ...lead, note, state }), { onSuccess: close });
      }}
    >
      <div className="dn-line">
        <input
          className="field"
          autoFocus
          aria-label={label}
          placeholder={label}
          value={text}
          maxLength={2000}
          onChange={(ev) => write(ev.target.value)}
        />
        <button className="btn btn-primary" disabled={save.busy || !text.trim()}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
      <SaveError error={save.error} />
    </form>
  );
}

export function LeadItem({ d, lead }: { d: Desk; lead: Lead }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [mode, setMode] = useState<Mode>("");
  const move = (state: LeadState) => save.mutate(leadChange({ ...lead, state }), { onSuccess: () => setMode("") });
  const idea = lead.kind === "idea";
  const open = lead.state === "todo" || lead.state === "waiting";
  const close = () => setMode("");
  const button = (label: string, act: () => void) => (
    <button type="button" className="btn" disabled={save.busy} onClick={act}>
      {label}
    </button>
  );
  const kids = childLeads(d.view.leads, lead.id);
  return (
    <li className="dn-lead" data-testid="discovery-lead">
      <div className="ds-stack dn-tight">
        <div className="ds-line">
          <h3 className={lead.state === "dead" ? "dn-dead" : undefined}>{lead.title}</h3>
          <span
            className={"ds-pill " + (lead.state === "done" ? "ds-ok" : lead.state === "dead" ? "dn-dead" : "ds-warn")}
          >
            {t(
              idea && lead.state === "done"
                ? "lead.state.confirmed"
                : idea && lead.state === "dead"
                  ? "lead.state.rejected"
                  : `lead.state.${lead.state}`,
            )}
          </span>
        </div>
        <small>
          {[
            t(`lead.kind.${lead.kind}`),
            lead.suggested_by && t("lead.by", { name: lead.suggested_by }),
            lead.waiting_since && t("lead.waitingSince", { date: fmtDate(lead.waiting_since) }),
          ]
            .filter(Boolean)
            .join(" · ")}
        </small>
        {lead.note && mode !== "edit" && <div className="ds-read">{lead.note}</div>}
        {mode === "edit" ? (
          <LeadEditor d={d} lead={lead} close={close} />
        ) : mode === "answer" ? (
          <Outcome d={d} lead={lead} state="done" label={t("lead.answerText")} close={close} />
        ) : mode === "wait" ? (
          <Outcome d={d} lead={lead} state="waiting" label={t("lead.waitText")} close={close} />
        ) : mode === "next" ? (
          <LeadForm
            d={d}
            topic={lead.topic_id}
            parent={lead.id}
            by={idea ? "" : lead.title}
            label={t("lead.nextText")}
            done={() => (idea ? close() : move("done"))}
          />
        ) : (
          d.edit && (
            <div className="ds-flex">
              {mode === "ask" && (
                <>
                  {button(t("lead.answer"), () => setMode("answer"))}
                  {button(t("lead.next"), () => setMode("next"))}
                  {button(t("lead.wait"), () => setMode("wait"))}
                  {button(t("lead.dead"), () => move("dead"))}
                </>
              )}
              {mode === "" && open && button(t("lead.how"), () => setMode("ask"))}
              {mode === "" && open && lead.kind !== "document" && !idea && (
                <button
                  type="button"
                  className="ds-link"
                  onClick={() => d.add({ kind: "meeting", people: lead.title, topic: lead.topic_id })}
                >
                  {t("lead.meeting")}
                </button>
              )}
              {idea && lead.state === "unconfirmed" && (
                <>
                  {button(t("lead.confirm"), () => move("done"))}
                  {button(t("lead.reject"), () => move("dead"))}
                  {button(t("lead.who"), () => setMode("next"))}
                </>
              )}
              {(lead.state === "dead" || lead.state === "done") && (
                <button
                  type="button"
                  className="ds-link"
                  disabled={save.busy}
                  onClick={() => move(idea ? "unconfirmed" : "todo")}
                >
                  {t("lead.reopen")}
                </button>
              )}
              <button type="button" className="ds-link" onClick={() => setMode(mode ? "" : "edit")}>
                {t(mode ? "cancel" : "edit")}
              </button>
            </div>
          )
        )}
        <SaveError error={save.error} />
      </div>
      {!!kids.length && (
        <ul className="dn-leads">
          {kids.map((k) => (
            <LeadItem key={k.id} d={d} lead={k} />
          ))}
        </ul>
      )}
    </li>
  );
}
