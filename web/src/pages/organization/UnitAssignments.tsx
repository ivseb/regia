import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { OrgUnitNode } from "../../api";
import { ApiError } from "../../http";
import { assignmentsApi, type Assignment } from "../../api/assignmentsApi";
import { dayText } from "../../api/substitutesApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";
import { AssignDialog } from "./AssignDialog";

// Incarichi dati sull'unità: chi ha quale ruolo, da quando e perché. Assegna e revoca chi
// amministra o, per i ruoli delegabili, il responsabile dell'unità o di una sopra.
export function UnitAssignments({ unit, admin }: { unit: OrgUnitNode; admin: boolean }) {
  const t = useT();
  const key = ["assignments", "unit", unit.id];
  const data = useQuery({ queryKey: key, queryFn: () => assignmentsApi.ofUnit(unit.id), retry: false });
  const [adding, setAdding] = useState(false);
  const [revoking, setRevoking] = useState<Assignment>();
  const qc = useQueryClient();
  const confirm = useMutation({
    mutationFn: (id: string) => assignmentsApi.confirm(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  });
  if (data.error instanceof ApiError && data.error.status === 403) return null;
  const items = data.data?.items ?? [];
  const roles = data.data?.roles ?? [];
  if (data.isSuccess && !items.length && !roles.length) return null;
  return (
    <section aria-label={t("assignments.title")} className="grid min-w-0 content-start gap-2 border-t border-hair pt-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="m-0 text-base font-semibold">{t("assignments.title")}</h3>
        {roles.length > 0 && (
          <button type="button" className="btn min-h-11" onClick={() => setAdding(true)}>
            {t("assignments.assign")}
          </button>
        )}
      </div>
      <p className="m-0 text-sm text-muted">{t("assignments.help")}</p>
      {!admin && roles.length > 0 && <p className="m-0 text-sm text-muted">{t("assignments.delegableOnly")}</p>}
      <ErrorNote error={data.error ?? confirm.error} />
      {data.isPending && <Loading />}
      {data.isSuccess && !items.length && <span className="text-sm text-muted">{t("assignments.none")}</span>}
      <ul className="m-0 grid list-none gap-1 p-0">
        {items.map((a) => (
          <li
            key={a.id}
            className={`flex flex-wrap items-center justify-between gap-2 rounded-md p-2 text-sm ${a.active ? "" : "text-muted"}`}
          >
            <span className="grid min-w-0 gap-0.5">
              <span>
                <strong>{a.holder_name}</strong> · {a.role_name}
                {a.only_this_unit && <span className="text-muted"> · {t("assignments.onlyHere")}</span>}
              </span>
              <span className="text-xs text-muted">
                {a.active ? t("assignments.since", { date: dayText(a.from.slice(0, 10)) }) : t("assignments.ended")}
                {a.active && a.until && " · " + t("assignments.untilDate", { date: dayText(a.until.slice(0, 10)) })}
                {" · " + (a.origin === "idp_rule" ? t("identity.origin.idpRule") : t(`assignments.origin.${a.origin}`))}
                {a.reason && " · " + a.reason}
              </span>
              {a.active && a.confirm_by && (
                <span className="text-xs font-medium">
                  {t("identity.assignment.confirmBy", { date: dayText(a.confirm_by) })}
                  {!a.can_confirm && (
                    <span className="font-normal text-muted"> · {t("identity.assignment.confirmHelp")}</span>
                  )}
                </span>
              )}
            </span>
            {a.can_confirm && (
              <button
                type="button"
                className="btn btn-primary min-h-11"
                disabled={confirm.isPending}
                onClick={() => confirm.mutate(a.id)}
              >
                {t("identity.assignment.confirm")}
              </button>
            )}
            {a.can_revoke && (
              <button type="button" className="btn min-h-11" onClick={() => setRevoking(a)}>
                {t("assignments.revoke")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {adding && (
        <AssignDialog unit={unit} roles={roles} admin={admin} queryKey={key} onClose={() => setAdding(false)} />
      )}
      {revoking && <RevokeDialog assignment={revoking} queryKey={key} onClose={() => setRevoking(undefined)} />}
    </section>
  );
}

function RevokeDialog({
  assignment,
  queryKey,
  onClose,
}: {
  assignment: Assignment;
  queryKey: string[];
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [reason, setReason] = useState("");
  const revoke = useMutation({
    mutationFn: () => assignmentsApi.revoke(assignment.id, reason.trim()),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey });
      onClose();
    },
  });
  return (
    <Dialog title={t("assignments.revokeTitle")} onClose={onClose}>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          revoke.mutate();
        }}
      >
        <p className="m-0 text-sm">
          <strong>{assignment.holder_name}</strong> · {assignment.role_name}
        </p>
        <p className="m-0 text-sm text-muted">{t("assignments.revokeHint")}</p>
        <label className="grid gap-1 text-sm">
          {t("assignments.reason")}
          <textarea className="field min-h-20" value={reason} onChange={(e) => setReason(e.target.value)} />
        </label>
        <ErrorNote error={revoke.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-11" disabled={revoke.isPending}>
            {t("assignments.revokeConfirm")}
          </button>
          <button type="button" className="btn min-h-11" onClick={onClose}>
            {t("common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
