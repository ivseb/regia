import { EntitySelect } from "./select";
import { useState } from "react";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { type ReleaseDetail } from "../api/releasesApi";
import { useScopeEdit } from "./useScope";

export function ReleaseHandoff({ d, plan, editable }: { d: ReleaseDetail; plan: string; editable: boolean }) {
  const duties = d.duties ?? [];
  const people = duties.flatMap((x) => [x.member, x.backup]).filter(Boolean);
  const overlap = new Set(people).size !== people.length;
  return (
    <details className="border-t border-hair pt-3">
      <summary className="cursor-pointer">
        <strong>{t("projects.governance.window")}</strong> ·{" "}
        {t("projects.governance.count", {
          n: duties.filter((x) => x.active || x.available).length,
        })}
        {overlap && <span className="ml-2 text-flag">{t("projects.governance.distinct")}</span>}
      </summary>
      <p className="my-2 text-muted">{t("projects.governance.advice")}</p>
      {d.change_managers?.length || d.operations?.length ? (
        <p>
          {t("projects.governance.source")} · {t("projects.governance.changeManager")}{" "}
          {d.change_managers?.join(", ") || "—"} · {t("projects.governance.oper")} {d.operations?.join(", ") || "—"}
        </p>
      ) : null}
      <div className="grid gap-2 sm:grid-cols-2">
        {(["authorizer", "owner", "executor", "acceptance"] as const).map((role) => {
          const item = duties.find((x) => x.duty === role);
          return (
            <ReleaseAssignment
              key={plan + role + item?.member + item?.backup}
              plan={plan}
              role={role}
              item={item}
              editable={editable}
            />
          );
        })}
      </div>
    </details>
  );
}

function ReleaseAssignment({
  plan,
  role,
  item,
  editable,
}: {
  plan: string;
  role: "owner" | "executor" | "acceptance" | "authorizer";
  item?: NonNullable<ReleaseDetail["duties"]>[number];
  editable: boolean;
}) {
  const [member, pick] = useState(item?.member ?? "");
  const [backup, replace] = useState(item?.backup ?? "");
  const save = useScopeEdit();
  const roleLabel = t(`projects.governance.${role}`);
  return (
    <div className="grid min-w-0 content-start gap-1 rounded-md border border-hair p-3">
      <strong>{roleLabel}</strong>
      <span>
        {item?.active ? item.name : t("projects.governance.unset")} ·{" "}
        {item?.available ? item.substitute : t("projects.governance.noBackup")}
      </span>
      {editable && (
        <details>
          <summary className="cursor-pointer text-accent">{t("projects.governance.record")}</summary>
          <div className="mt-2 grid gap-2">
            <EntitySelect kind="member" aria-label={roleLabel} value={member} onChange={(v) => pick(v as string)} />
            <span>{t("projects.governance.backup")}</span>
            <EntitySelect
              kind="member"
              aria-label={roleLabel + " · " + t("projects.governance.backup")}
              value={backup}
              onChange={(v) => replace(v as string)}
            />
            <button
              type="button"
              className="btn"
              disabled={
                save.isPending ||
                (!!backup && (!member || member === backup)) ||
                (member === (item?.member ?? "") && backup === (item?.backup ?? ""))
              }
              onClick={() =>
                save.mutate({
                  action: "duty",
                  plan,
                  duty: role,
                  member,
                  backup,
                })
              }
            >
              {t("projects.governance.record")}
            </button>
            <ErrorNote error={save.error} />
          </div>
        </details>
      )}
    </div>
  );
}
