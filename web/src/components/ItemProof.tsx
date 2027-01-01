import { useState } from "react";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { type ReleaseDetail, type ReleaseItem } from "../api/releasesApi";
import { useScopeEdit } from "./useScope";
import { PlanAssignment } from "./PlanAssignment";

export function ItemProof({ i, d }: { i: ReleaseItem; d: ReleaseDetail }) {
  const [edit, set] = useState(false);
  const [reason, note] = useState("");
  const m = useScopeEdit(() => set(false));
  const ok = i.proof === "manifest" || i.proof === "attested";
  const planned = d.plan?.status === "planned";
  const places = ok
    ? d.arrived
        ?.filter((e) => e.current)
        .map((e) => e.environment)
        .join(", ")
    : "";
  return (
    <div className="col-span-full flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] sm:col-start-2">
      {d.plan && (
        <span className={i.manual?.planned ? "text-muted" : "font-semibold text-flag"}>
          {t(
            !i.manual?.planned
              ? "releases.scope.new"
              : d.plan.frozen_at && !i.manual.baseline
                ? "releases.scope.diff"
                : "releases.scope.inScope",
          )}
        </span>
      )}
      {i.proof === "absent" && <span className="text-xs text-flag">{t("projects.governance.manifest")}</span>}
      {i.proof && (
        <strong className={ok ? "text-ok" : "text-flag"}>
          {t(`releases.scope.${i.proof}`)}
          {i.evidence && " · " + i.evidence}
        </strong>
      )}
      <span className={i.failed ? "text-danger" : "text-muted"}>
        {i.tests ? `${t("releases.scope.tests")} ${i.passed || 0}/${i.tests}` : t("releases.scope.noTest")}
      </span>
      {ok && <b>{places || t("releases.scope.noenv")}</b>}
      {d.can_manage &&
        !d.release.voided &&
        ((planned && i.manual) || (!planned && i.proof && !ok && (i.proof !== "absent" || d.office))) && (
          <button className="touch-44 text-accent underline" onClick={() => set(!edit)}>
            {t(edit ? "releases.scope.close" : planned ? "releases.scope.move" : "releases.scope.confirm")}
          </button>
        )}
      {edit && planned && <PlanAssignment keys={[i.key]} from={d.plan?.id} done={() => set(false)} />}
      {edit && !planned && (
        <div className="flex min-w-0 flex-wrap gap-2">
          <input
            maxLength={1000}
            aria-label={t("releases.scope.reason")}
            placeholder={t("releases.scope.reason")}
            className="field"
            value={reason}
            onChange={(e) => note(e.target.value)}
          />
          <button
            className="btn"
            disabled={m.isPending || !reason.trim()}
            onClick={() =>
              m.mutate({
                action: "confirm",
                plan: d.release.id,
                keys: [i.key],
                reason,
              })
            }
          >
            {t("releases.scope.save")}
          </button>
          <ErrorNote error={m.error} />
        </div>
      )}
    </div>
  );
}
