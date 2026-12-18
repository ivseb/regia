import { ScopePanel } from "./ScopePanel";
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import type { ApprovalRequestMore } from "../../approvazioniApi";
import { changeApi } from "../../changeApi";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { moduleOn, pathOn } from "../../modules";
import { useMe } from "../../shell";

export function DeliveryGuide({ plan, change }: { plan?: ReactNode; change?: ReactNode }) {
  const t = useT(),
    me = useMe().data;
  const hasChange = pathOn(me, "/change/calendario");
  return (
    <section
      data-testid="delivery-guide"
      className="grid min-w-0 gap-3 [grid-template-columns:repeat(auto-fit,minmax(min(100%,255px),1fr))]"
    >
      {plan && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-hair px-4 py-3">
          <strong>{t("scala.scope")}</strong>
          <p className="m-0 grow text-sm text-muted">{hasChange ? t("scala.plan") : t("scala.scopeHint")}</p>
          {plan}
        </div>
      )}
      {hasChange && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg border border-hair px-4 py-3">
          <strong>{t("scala.window")}</strong>
          <p className="m-0 grow text-sm text-muted">{t("scala.request")}</p>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            {change}
            <Link
              to="/change/calendario"
              search={{ vista: "registro" }}
              className="touch-44 max-md:inline-flex max-md:items-center text-sm"
            >
              {t("scala.register")}
            </Link>
          </div>
        </div>
      )}
      {hasChange && (
        <div className="flex min-w-0 flex-col items-start gap-2 rounded-lg bg-sel px-4 py-3">
          <strong>{t("scala.decide")}</strong>
          <p className="m-0 grow text-sm text-muted">{t("scala.reviewTip")}</p>
          <Link
            className="btn touch-44 no-underline"
            to="/change/calendario"
            search={{ vista: "registro", filtro: "decisioni" }}
          >
            {t("scala.inbox")}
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
  onTab: (key: "dettagli" | "approvazioni" | "gate") => void;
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
        if (!s.eligible.length) return s.approver + " · " + t("progetti.governance.uncovered");
        const extra = s.eligible.filter((name) => !s.approver.includes(name));
        return extra.length ? s.approver + " · " + extra.join(", ") : s.approver;
      }),
    ),
  ].join(" · ");
  const owner = c.change_manager || c.plan_who?.join(", ");
  const closed = ["done", "cancelled"].includes(e.state_category);
  const plan = c.can_edit_plan;
  const [headline, hint] = c.scope?.review
    ? [t("scala.scope.review"), t(c.scope.may_reset ? "scala.scope.nextStep" : "scala.scope.askOwner")]
    : request
      ? session
        ? [t("scala.session"), t("scala.sessionTip")]
        : mine
          ? [t("scala.review"), t("scala.reviewTip")]
          : [t("scala.waiting"), t("scala.waitingTip")]
      : closed
        ? [t("scala.closed"), t("scala.closedHint")]
        : c.handover
          ? [t("scala.handover"), t("scala.handoverTip")]
          : c.in_production
            ? [t("scala.installed"), t("scala.installedTip")]
            : c.authorization
              ? [t("scala.record"), t("scala.recordHint")]
              : plan
                ? [t("scala.prepare"), t("scala.prepareTip")]
                : [t("scala.watch"), t("scala.watchTip")];
  const line = (label: string, value?: string) => (
    <div className="min-w-0">
      <dt className="text-xs font-semibold text-muted">{label}</dt>
      <dd className="m-0">{value || t("scala.unspecified")}</dd>
    </div>
  );
  return (
    <section
      data-testid="change-guide"
      className="flex min-w-0 flex-col gap-2 rounded-lg border-l-4 border-accent bg-sel/60 p-4 text-sm [overflow-wrap:anywhere]"
    >
      <strong className={c.scope?.review ? "text-base text-flag" : "text-base"}>{headline}</strong>
      <p className="m-0">{hint}</p>
      <dl className="m-0 grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,170px),1fr))]">
        {line(t("scala.who"), owner)}
        {request ? (
          <>
            {line(t("scala.asked"), request.requested_by ?? undefined)}
            {line(t("scala.sign"), signers || t("scala.recheck"))}
          </>
        ) : c.authorization ? (
          line(t("change.authorization"), [c.authorization.via_text, c.authorization.by].filter(Boolean).join(" · "))
        ) : !closed ? (
          line(t("scala.expected"), t("scala.policy"))
        ) : null}
        {line(
          t("scala.time"),
          [c.window_start, c.window_end]
            .filter(Boolean)
            .map((d) => fmtDateTime(d!))
            .join(" – "),
        )}
        {line(t("scala.risk"), [c.class, c.risk].filter(Boolean).join(" · "))}
      </dl>
      {c.scope && <ScopePanel c={c} />}
      {request && (
        <div className="grid gap-2 sm:grid-cols-2">
          {!c.scope && line(t("scala.apps"), c.applications?.map((a) => a.title).join(", "))}
          {line(t("scala.rollback"), c.rollback)}
        </div>
      )}
      {(c.conditions ?? [])
        .filter((k) => k.status === "open")
        .map((k, i) => (
          <div className="text-flag" key={i}>
            {t("scala.condition")} · {[k.text, k.owner, k.due].filter(Boolean).join(" · ")}
          </div>
        ))}
      {admin && <span className="text-flag">{t("scala.another")}</span>}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {request && !c.scope?.review && active !== "approvazioni" && (
          <button type="button" className="btn touch-44" onClick={() => onTab("approvazioni")}>
            {t(mine && !session ? "scala.decision" : "scala.progress")}
          </button>
        )}
        {active !== "dettagli" && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => onTab("dettagli")}>
            {t("scala.detail")}
          </button>
        )}
        {session && pathOn(me, "/change/cab") && (
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/fascicolo/$ref"
            params={{ ref }}
          >
            {t("rilasci.desk.file")}
          </Link>
        )}
        {active !== "gate" && moduleOn(me, "devsecops") && pathOn(me, "/devsecops/gate") && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => onTab("gate")}>
            {t("scala.readiness")}
          </button>
        )}
      </div>
    </section>
  );
}
