import { Link } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import type { CampagnaPagina, CampaignApproval as Approval } from "../../api/campagnaApi";
import { date } from "../../components/ui";
import { errorText } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { RemindApproval, WithdrawApproval } from "../approvals/WithdrawApproval";

/** A che punto è la decisione sola per tutte: chi deve firmare, com'è finita e chi aspetta ancora qualcosa. */
export function CampaignApproval({ c }: { c: CampagnaPagina }) {
  const a = c.approval;
  if (!a) return null;
  if (a.approved_at) return <Approved a={a} />;
  if (a.request?.status === "pending") return <Pending a={a} />;
  if (a.request && a.request.status !== "cancelled") return <Refused a={a} />;
  return null;
}

const approvers = (a: Approval) => (a.request?.steps ?? []).map((s) => s.approver).join(", ");

function Pending({ a }: { a: Approval }) {
  const t = useT();
  const qc = useQueryClient();
  const refresh = () => void qc.invalidateQueries({ queryKey: ["campagne"] });
  const r = a.request!;
  return (
    <section className="flex flex-col gap-2 border-l-2 border-accent pl-3" data-testid="campagna-in-approvazione">
      <p className="m-0 text-[14px]">
        <strong>{t("campaign.approval.waits", { who: approvers(a) })}</strong>{" "}
        {r.requested_by && t("campaign.approval.askedBy", { name: r.requested_by })}
      </p>
      <p className="m-0 text-[13px] text-muted">{t("campaign.approval.waitsHelp")}</p>
      <div className="flex flex-wrap items-center gap-2">
        {r.steps.some((s) => s.can_decide) && (
          <Link to="/todo" className="btn btn-primary no-underline">
            {t("campaign.approval.decide")}
          </Link>
        )}
        <RemindApproval request={r} onDone={refresh} />
        {r.can_withdraw && <WithdrawApproval requestId={r.id} kind="campaign" onDone={refresh} />}
      </div>
    </section>
  );
}

function Refused({ a }: { a: Approval }) {
  const t = useT();
  const step = a.request!.steps.find((s) => s.decision !== "pending" && s.decision !== "skipped");
  return (
    <p className="m-0 border-l-2 border-danger pl-3 text-[14px]" data-testid="campagna-non-approvata">
      <strong>
        {t(a.request!.status === "deferred" ? "campaign.approval.deferred" : "campaign.approval.rejected", {
          who: step?.decided_by || approvers(a),
        })}
      </strong>{" "}
      {step?.comment}
    </p>
  );
}

function Approved({ a }: { a: Approval }) {
  const t = useT();
  const stateName = useStateName();
  const on = { when: date(a.approved_at), phase: stateName(a.move_to) };
  return (
    <section className="flex flex-col gap-2 border-l-2 border-ok pl-3" data-testid="campagna-approvata">
      <p className="m-0 text-[14px]">
        <strong>
          {a.approved_by
            ? t("campaign.approval.approvedBy", { ...on, who: a.approved_by })
            : t("campaign.approval.approved", on)}
        </strong>{" "}
        {t(a.move_to ? "campaign.approval.effectMove" : "campaign.approval.effect", on)}
      </p>
      {a.left.length > 0 && (
        <>
          <p className="m-0 text-[14px] font-semibold text-flag">
            {t("campaign.approval.left", { count: a.left.length })}
          </p>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13.5px]">
            {a.left.map((l) => (
              <li key={l.element_id}>
                <Link to="/e/$key" params={{ key: l.key }} className="text-accent underline">
                  {l.key} · {l.title}
                </Link>
                <span className="text-muted">: {errorText(l.code, l.reason, l.params)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
