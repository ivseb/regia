// L'override del gate: il modulo che lo chiede e l'elenco di quelli chiesti.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { gateApi, type GateOutcome, type OverrideView, type TestInput } from "../../api/gateApi";
import { ErrorNote, SectionTitle, ago } from "../../components/ui";
import { tr } from "../../i18n/core";
import { fmtDateTime } from "../../i18n/format";
import { Markdown } from "../../components/markdown";
import { environmentName } from "../../components/environments";
import { ConfirmReason } from "../../components/ConfirmReason";

export const OVERRIDE_TEXT: Record<OverrideView["status"], string> = {
  get pending() {
    return tr("governance.gatepanel.pending_approval");
  },
  get approved() {
    return tr("governance.gatepanel.approvato");
  },
  get rejected() {
    return tr("governance.gatepanel.respinto");
  },
  get revoked() {
    return tr("governance.gatepanel.retired");
  },
  get expired() {
    return tr("governance.risks.scaduto");
  },
};

/** Il modulo dell'override: parte da una decisione registrata (decision) o da una simulazione (prova). */
export function OverrideForm({
  decision,
  prova,
  refKey,
  cited = "",
  maxHours,
  approvers,
  onDone,
}: {
  decision?: string;
  prova?: TestInput;
  refKey?: string;
  cited?: string;
  maxHours?: number;
  approvers?: string[];
  onDone: () => void;
}) {
  const qc = useQueryClient();
  const [reason, setReason] = useState("");
  const [hours, setHours] = useState("");
  const m = useMutation({
    mutationFn: () =>
      prova
        ? gateApi.requestOverrideSandbox(prova, reason, hours ? Number(hours) : undefined)
        : gateApi.requestOverride(decision ?? "", reason, hours ? Number(hours) : undefined),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["gate-panel"] });
      void qc.invalidateQueries({ queryKey: ["gate-decisions"] });
      if (refKey) void qc.invalidateQueries({ queryKey: ["element", refKey] });
      onDone();
    },
  });
  return (
    <form
      ref={(el) => el?.scrollIntoView({ block: "nearest" })}
      className="flex max-w-xl flex-col gap-2 border-l-2 border-rule pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {tr("governance.gatepanel.an_override_exceeds_reasons")}{" "}
        {approvers?.length
          ? tr("governance.gatepanel.override_approved_by", { names: approvers.join(", ") })
          : tr("governance.gatepanel.override_approved_by_config")}
      </p>
      {cited && <p className="m-0 text-[12.5px]">{cited}</p>}
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.gatepanel.why_release_anyway")}</span>
        <textarea
          className="field min-h-[72px]"
          required
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder={tr("governance.gatepanel.ex_urgent_payment_fix")}
        />
      </label>
      <label className="flex w-40 flex-col gap-1">
        <span className="label">{tr("governance.gatepanel.durata_ore")}</span>
        <input
          className="field font-mono"
          inputMode="numeric"
          value={hours}
          onChange={(e) => setHours(e.target.value.replace(/\D/g, ""))}
          placeholder={
            maxHours ? tr("governance.gatepanel.max_hours", { n: maxHours }) : tr("governance.gatepanel.maximum")
          }
        />
      </label>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={m.isPending || reason.trim() === ""}>
          {tr("governance.requirements.request_approval")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </span>
      <ErrorNote error={m.error} />
    </form>
  );
}

export function Overrides({ items, refKey, canRevoke }: { items: OverrideView[]; refKey: string; canRevoke: boolean }) {
  const qc = useQueryClient();
  const revoke = useMutation({
    mutationFn: (v: { id: string; reason: string }) => gateApi.revokeOverride(v.id, v.reason),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["gate-panel", refKey] }),
  });
  if (items.length === 0) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.gatepanel.override_2")}>
      <SectionTitle>{tr("governance.gatepanel.override_2")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((o) => (
          <li key={o.id} className="flex flex-col gap-1 border-b border-hair py-2.5">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="font-semibold">{environmentName(o.environment)}</span>
              <span
                className={
                  o.status === "approved"
                    ? "text-ok"
                    : o.status === "rejected" || o.status === "revoked"
                      ? "text-danger"
                      : "text-flag"
                }
              >
                {OVERRIDE_TEXT[o.status]}
              </span>
              {o.version && <span className="font-mono text-[12px]">{o.version}</span>}
              <span className="text-[12px] text-muted">
                {o.requested_by} · {ago(o.requested_at)}
                {o.expires_at && o.status === "approved"
                  ? tr("governance.gatepanel.until_date", { when: fmtDateTime(o.expires_at) })
                  : ""}
              </span>
              {canRevoke && (o.status === "pending" || o.status === "approved") && (
                <ConfirmReason
                  label={tr("governance.gatepanel.ritira")}
                  question={tr("governance.gatepanel.withdraw_question", { env: environmentName(o.environment) })}
                  confirmLabel={tr("governance.gatepanel.ritira")}
                  reasonLabel={tr("governance.gatepanel.withdraw_reason")}
                  effects={[
                    o.status === "approved"
                      ? tr("governance.gatepanel.withdraw_approved")
                      : tr("governance.gatepanel.withdraw_pending"),
                  ]}
                  disabled={revoke.isPending}
                  onConfirm={(reason) => revoke.mutate({ id: o.id, reason })}
                />
              )}
            </div>
            <div className="text-[13px]">
              <Markdown text={o.reason} />
            </div>
            {o.status === "pending" && (
              <Link
                to="/e/$key"
                params={{ key: o.application.key }}
                search={{ tab: "approvals" }}
                className="self-start text-[12px]"
              >
                {tr("governance.gatepanel.see_the_approval")}
              </Link>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={revoke.error} />
    </section>
  );
}

export type { GateOutcome };
