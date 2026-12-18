import { useMeetingApi } from "../../cabSessionApi";
// Correggere una decisione di comitato registrata per errore (verifica di usabilità, G11). Prima
// dell'approvazione del verbale la correggono il presidente o il segretario; dopo, il verbale non cambia e
// il presidente registra una rettifica, un atto nuovo che rimanda alla decisione. In entrambi i casi la
// richiesta riceve l'esito giusto e la motivazione resta nella storia.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Select } from "../../select";
import { ErrorNote } from "../../ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import {
  cleanConditions,
  type AgendaItemMore,
  type ConditionInput,
  type Correction,
  type MeetingMore,
} from "../../comitatiApi";
import { CondizioniInput, emptyCondition } from "./CondizioniInput";

export const OUTCOME_KEYS: Record<string, Key> = {
  approved: "lavoro.governance.outcome.approved",
  approved_with_conditions: "lavoro.governance.outcome.approved_with_conditions",
  rejected: "lavoro.governance.outcome.rejected",
  deferred: "lavoro.governance.outcome.deferred",
  informational: "lavoro.governance.outcome.informational",
};

/** L'ultima rettifica dopo il verbale, se c'è: è la decisione in vigore. */
export function lastRectification(it: AgendaItemMore): Correction | undefined {
  const r = (it.corrections ?? []).filter((c) => c.kind === "rectification");
  return r[r.length - 1];
}

/** La storia delle correzioni e delle rettifiche del punto. */
export function CorrezioniStoria({ it }: { it: AgendaItemMore }) {
  const t = useT();
  const list = it.corrections ?? [];
  if (list.length === 0) return null;
  return (
    <ul
      className="m-0 flex list-none flex-col gap-1 border-l-2 border-flag py-0.5 pl-2.5 text-[12.5px]"
      aria-label={t("comitati.correggi.storiaTitolo")}
    >
      {list.map((c, i) => (
        <li key={i} className="break-words">
          {t(
            c.kind === "rectification"
              ? "comitati.correggi.storia.rectification"
              : "comitati.correggi.storia.correction",
            {
              by: c.by ?? "—",
              when: fmtDate(c.at),
              from: t(OUTCOME_KEYS[c.from_outcome] ?? "lavoro.governance.outcome.approved"),
              to: t(OUTCOME_KEYS[c.outcome] ?? "lavoro.governance.outcome.approved"),
              reason: c.reason,
            },
          )}
          {c.conditions && (
            <span className="text-muted"> {t("lavoro.governance.conditionsIs", { conditions: c.conditions })}</span>
          )}
        </li>
      ))}
    </ul>
  );
}

/** «Correggi la decisione…» (o «Rettifica la decisione…» dopo il verbale) con il modulo che si apre. */
export function CorreggiDecisione({
  m,
  it,
  onDone,
}: {
  m: MeetingMore;
  it: AgendaItemMore;
  onDone: (m: MeetingMore) => void;
}) {
  const comitatiApi = useMeetingApi();
  const t = useT();
  const rect = m.status === "minuted";
  const current = lastRectification(it)?.outcome ?? it.outcome ?? "";
  const [open, setOpen] = useState(false);
  const [decision, setDecision] = useState("");
  const [note, setNote] = useState("");
  const [conditions, setConditions] = useState<ConditionInput[]>([emptyCondition()]);
  const [reason, setReason] = useState("");
  const correct = useMutation({
    mutationFn: () =>
      comitatiApi.correct(m.id, it.key, {
        decision,
        note,
        reason,
        ...(decision === "approved_with_conditions" ? { condition_items: cleanConditions(conditions) } : {}),
      }),
    onSuccess: (data) => {
      setOpen(false);
      setDecision("");
      setNote("");
      setReason("");
      setConditions([emptyCondition()]);
      onDone(data);
    },
  });
  if (!m.can_correct || !it.outcome) return null;
  if (!open) {
    return (
      <button
        type="button"
        className="touch-44 inline-flex items-center self-start text-[12.5px] text-accent underline"
        onClick={() => setOpen(true)}
      >
        {rect ? t("comitati.correggi.apriRettifica") : t("comitati.correggi.apri")}
      </button>
    );
  }
  const needsNote = decision === "rejected" || decision === "deferred";
  const ready =
    decision !== "" &&
    reason.trim() !== "" &&
    (!needsNote || note.trim() !== "") &&
    (decision !== "approved_with_conditions" || cleanConditions(conditions).length > 0);
  return (
    <form
      className="flex flex-col gap-2.5 border-l-2 border-accent pl-3"
      aria-label={rect ? t("comitati.correggi.apriRettifica") : t("comitati.correggi.apri")}
      onSubmit={(e) => {
        e.preventDefault();
        correct.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {rect ? t("comitati.correggi.aiutoRettifica") : t("comitati.correggi.aiuto")}
      </p>
      <p className="m-0 text-[13px]">
        {t("comitati.correggi.ora", { outcome: t(OUTCOME_KEYS[current] ?? "lavoro.governance.outcome.approved") })}
      </p>
      <label className="flex flex-col gap-1">
        <span className="label">{t("comitati.correggi.esito")}</span>
        <Select
          className="field w-auto max-w-full"
          value={decision}
          onChange={(e) => setDecision(e.target.value)}
          required
        >
          <option value="">{t("comitati.correggi.scegli")}</option>
          {Object.keys(OUTCOME_KEYS).map((k) => (
            <option key={k} value={k}>
              {t(OUTCOME_KEYS[k])}
            </option>
          ))}
        </Select>
      </label>
      {decision === "approved_with_conditions" && <CondizioniInput value={conditions} onChange={setConditions} />}
      {decision !== "" && (
        <label className="flex flex-col gap-1">
          <span className="label">{needsNote ? t("lavoro.governance.reason") : t("lavoro.governance.notes")}</span>
          <textarea
            className="field min-h-14"
            required={needsNote}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("comitati.correggi.perche")}</span>
        <textarea
          className="field min-h-14"
          required
          maxLength={2000}
          placeholder={t("comitati.correggi.perchePh")}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={correct.isPending || !ready}>
          {rect ? t("comitati.correggi.confermaRettifica") : t("comitati.correggi.conferma")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("comitati.correggi.lascia")}
        </button>
      </div>
      <ErrorNote error={correct.error} />
    </form>
  );
}
