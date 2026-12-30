import { ScopePanel } from "./ScopePanel";
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { changeApi } from "../../api/changeApi";
import { useT } from "../../i18n/react";
import { date } from "../../components/ui";
import { fmtDateTime } from "../../i18n/format";
import { moduleOn, pathOn } from "../../modules";
import { useMe } from "../../shell";

export function DeliveryGuide({ plan, change }: { plan?: ReactNode; change?: ReactNode }) {
  const t = useT(),
    me = useMe().data;
  const hasChange = pathOn(me, "/change/calendar");
  return (
    <section
      data-testid="delivery-guide"
      className="grid min-w-0 gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,255px),1fr))]"
    >
      {plan && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-hair px-4 py-3">
          <strong>{t("scale.scope")}</strong>
          <p className="m-0 grow text-sm text-muted">{hasChange ? t("scale.plan") : t("scale.scopeHint")}</p>
          {plan}
        </div>
      )}
      {hasChange && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-hair px-4 py-3">
          <strong>{t("scale.window")}</strong>
          <p className="m-0 grow text-sm text-muted">{t("scale.request")}</p>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            {change}
            <Link
              to="/change/calendar"
              search={{ view: "log" }}
              className="touch-44 max-md:inline-flex max-md:items-center text-sm"
            >
              {t("scale.register")}
            </Link>
          </div>
        </div>
      )}
      {hasChange && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg bg-sel px-4 py-3">
          <strong>{t("scale.decide")}</strong>
          <p className="m-0 grow text-sm text-muted">{t("scale.reviewTip")}</p>
          <Link
            className="btn touch-44 no-underline"
            to="/change/calendar"
            search={{ view: "log", filter: "decisions" }}
          >
            {t("scale.inbox")}
          </Link>
        </div>
      )}
    </section>
  );
}

export function ChangeGuide({
  detail,
  active,
  onTab,
}: {
  detail: ElementDetail;
  active: string;
  onTab: (key: "details" | "approvals" | "gate") => void;
}) {
  const me = useMe().data;
  const t = useT();
  const e = detail.element;
  const ref = e.key || e.id;
  const view = useQuery({ queryKey: ["change", ref], queryFn: () => changeApi.view(ref), retry: false });
  const c = view.data;
  if (!c) return null;
  const request = (detail.approvals as ApprovalRequestMore[]).find((r) => r.status === "pending");
  const steps = request?.steps.filter((s) => s.decision === "pending") ?? [];
  const mine = steps.find((s) => s.can_decide && !s.by_admin && !s.you_signed);
  const admin = steps.some((s) => s.can_decide && s.by_admin);
  const session = mine ? !mine.inline_decision : steps.length > 0 && steps.every((s) => !s.inline_decision);
  const signers = [
    ...new Set(
      steps.map((s) => {
        if (!s.eligible) return s.approver;
        if (!s.eligible.length) return s.approver + " · " + t("projects.governance.uncovered");
        const extra = s.eligible.filter((name) => !s.approver.includes(name));
        return extra.length ? s.approver + " · " + extra.join(", ") : s.approver;
      }),
    ),
  ].join(" · ");
  const owner = c.change_manager || c.plan_who?.join(", ");
  const closed = ["done", "cancelled"].includes(e.state_category);
  const plan = c.can_edit_plan;
  const [headline, hint] = c.scope?.review
    ? [t("scale.scope.review"), t(c.scope.may_reset ? "scale.scope.nextStep" : "scale.scope.askOwner")]
    : request
      ? session
        ? [t("scale.session"), t("scale.sessionTip")]
        : mine
          ? [t("scale.review"), t("scale.reviewTip")]
          : [t("scale.waiting"), t("scale.waitingTip")]
      : closed
        ? [t("scale.closed"), t("scale.closedHint")]
        : c.handover
          ? [t("scale.handover"), t("scale.handoverTip")]
          : c.in_production
            ? [t("scale.installed"), t("scale.installedTip")]
            : c.authorization
              ? [t("scale.record"), t("scale.recordHint")]
              : plan
                ? [t("scale.prepare"), t("scale.prepareTip")]
                : [t("scale.watch"), t("scale.watchTip")];
  // «Da definire» serve a chi prepara e a chi deve autorizzare; dopo, una riga senza valore non dice più niente.
  const open = c.state === "Registrato" || !!request;
  const line = (label: string, value?: string) =>
    value || open ? (
      <div className="min-w-0">
        <dt className="text-xs font-semibold text-muted">{label}</dt>
        <dd className="m-0">{value || t("scale.unspecified")}</dd>
      </div>
    ) : null;
  return (
    <section
      data-testid="change-guide"
      className="flex min-w-0 flex-col gap-2 rounded-lg border-l-4 border-accent bg-sel/60 p-4 text-sm [overflow-wrap:anywhere]"
    >
      <strong className={c.scope?.review ? "text-base text-flag" : "text-base"}>{headline}</strong>
      <p className="m-0">{hint}</p>
      <dl className="m-0 grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,170px),1fr))]">
        {line(t("scale.who"), owner)}
        {request ? (
          <>
            {line(t("scale.asked"), request.requested_by ?? undefined)}
            {line(t("scale.sign"), signers || t("scale.recheck"))}
          </>
        ) : c.authorization ? (
          line(
            t("change.authorization"),
            [c.authorization.via_text, c.authorization.by, c.authorization.at && date(c.authorization.at)]
              .filter(Boolean)
              .join(" · "),
          )
        ) : !closed ? (
          line(t("scale.expected"), t("scale.policy"))
        ) : null}
        {line(
          t("scale.time"),
          [c.window_start, c.window_end]
            .filter(Boolean)
            .map((d) => fmtDateTime(d!))
            .join(" – "),
        )}
        {line(t("scale.risk"), [c.class, c.risk].filter(Boolean).join(" · "))}
      </dl>
      {c.scope && <ScopePanel c={c} />}
      {request && (
        <div className="grid gap-2 sm:grid-cols-2">
          {!c.scope && line(t("scale.apps"), c.applications?.map((a) => a.title).join(", "))}
          {line(t("scale.rollback"), c.rollback)}
        </div>
      )}
      {(c.conditions ?? [])
        .filter((k) => k.status === "open")
        .map((k, i) => (
          <div className="text-flag" key={i}>
            {t("scale.condition")} · {[k.text, k.owner, k.due].filter(Boolean).join(" · ")}
          </div>
        ))}
      {admin && <span className="text-flag">{t("scale.another")}</span>}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {request && !c.scope?.review && active !== "approvals" && (
          <button type="button" className="btn touch-44" onClick={() => onTab("approvals")}>
            {t(mine && !session ? "scale.decision" : "scale.progress")}
          </button>
        )}
        {active !== "details" && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => onTab("details")}>
            {t("scale.detail")}
          </button>
        )}
        {session && pathOn(me, "/change/cab") && (
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/dossier/$ref"
            params={{ ref }}
          >
            {t("releases.desk.file")}
          </Link>
        )}
        {active !== "gate" && moduleOn(me, "devsecops") && pathOn(me, "/devsecops/gate") && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => onTab("gate")}>
            {t("scale.readiness")}
          </button>
        )}
      </div>
    </section>
  );
}
