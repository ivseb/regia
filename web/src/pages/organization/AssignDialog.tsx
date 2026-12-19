import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { OrgUnitNode } from "../../api";
import { assignmentsApi, type AssignableRole, type HolderKind } from "../../assignmentsApi";
import { EntitySelect, OptionSelect } from "../../select";
import { ErrorNote } from "../../ui";
import { useT } from "../../i18n/react";
import { Dialog } from "../work-ui";

type Props = { unit: OrgUnitNode; roles: AssignableRole[]; admin: boolean; queryKey: string[]; onClose: () => void };

// Nuovo incarico sull'unità: ruolo, titolare, ambito, periodo e motivo. Il server ricontrolla tutto.
export function AssignDialog({ unit, roles, admin, queryKey, onClose }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const [role, setRole] = useState(roles.length === 1 ? roles[0].id : "");
  const [kind, setKind] = useState<HolderKind>("member");
  const [holder, setHolder] = useState("");
  const [holderSub, setHolderSub] = useState(false);
  const [onlyHere, setOnlyHere] = useState(false);
  const [from, setFrom] = useState("");
  const [until, setUntil] = useState("");
  const [reason, setReason] = useState("");
  const save = useMutation({
    mutationFn: () =>
      assignmentsApi.assign(unit.id, {
        role_id: role,
        member_id: kind === "member" ? holder : undefined,
        group_id: kind === "group" ? holder : undefined,
        holder_unit_id: kind === "unit" ? holder : undefined,
        holder_include_sub: kind === "unit" && holderSub,
        only_this_unit: onlyHere,
        from: from || undefined,
        until: until || undefined,
        reason: reason.trim(),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey });
      onClose();
    },
  });
  const kinds: HolderKind[] = admin ? ["member", "group", "unit"] : ["member", "unit"];
  const described = roles.find((r) => r.id === role)?.description;
  return (
    <Dialog wide title={`${t("assignments.assign")} · ${unit.name}`} onClose={onClose}>
      <form
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="grid gap-1 text-sm sm:col-span-2">
          {t("assignments.role")}
          <OptionSelect options={roles.map((r) => ({ value: r.id, label: r.name }))} value={role} onChange={setRole} />
          {described && <span className="text-xs text-muted">{described}</span>}
        </label>
        <fieldset className="grid gap-1 text-sm sm:col-span-2">
          <legend>{t("assignments.holderKind")}</legend>
          <div className="flex flex-wrap gap-4">
            {kinds.map((k) => (
              <label key={k} className="flex min-h-11 items-center gap-2">
                <input
                  type="radio"
                  name="holder-kind"
                  checked={kind === k}
                  onChange={() => {
                    setKind(k);
                    setHolder("");
                  }}
                />
                {t(`assignments.holder.${k}`)}
              </label>
            ))}
          </div>
          <EntitySelect
            key={kind}
            kind={kind}
            value={holder}
            onChange={setHolder}
            aria-label={t(`assignments.holder.${kind}`)}
          />
        </fieldset>
        {kind === "unit" && (
          <label className="flex min-h-11 items-center gap-2 text-sm sm:col-span-2">
            <input type="checkbox" checked={holderSub} onChange={(e) => setHolderSub(e.target.checked)} />
            {t("assignments.holderIncludeSub")}
          </label>
        )}
        {unit.children > 0 && (
          <label className="flex min-h-11 items-center gap-2 text-sm sm:col-span-2">
            <input type="checkbox" checked={onlyHere} onChange={(e) => setOnlyHere(e.target.checked)} />
            {t("assignments.onlyThisUnit")}
          </label>
        )}
        <label className="grid gap-1 text-sm">
          {t("assignments.from")}
          <input className="field" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="grid gap-1 text-sm">
          {t("assignments.until")}
          <input
            className="field"
            type="date"
            value={until}
            min={from || undefined}
            onChange={(e) => setUntil(e.target.value)}
          />
        </label>
        <label className="grid gap-1 text-sm sm:col-span-2">
          {t("assignments.reason")}
          <textarea className="field min-h-20" value={reason} onChange={(e) => setReason(e.target.value)} />
          <span className="text-xs text-muted">{t("assignments.reasonHint")}</span>
        </label>
        <div className="sm:col-span-2">
          <ErrorNote error={save.error} />
        </div>
        <div className="flex gap-2 sm:col-span-2">
          <button className="btn btn-primary min-h-11" disabled={save.isPending || !role || !holder || !reason.trim()}>
            {t("assignments.save")}
          </button>
          <button type="button" className="btn min-h-11" onClick={onClose}>
            {t("common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
