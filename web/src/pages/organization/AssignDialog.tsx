import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { assignmentsApi, type AssignableRole, type HolderKind } from "../../api/assignmentsApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { separationApi } from "../../api/separationApi";
import { SeparationWarnings } from "../admin/SeparationWarnings";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";
import { AssignImpact } from "./AssignImpact";

type Props = {
  /** L'unità dell'ambito; senza, la si sceglie nella finestra (dalla scheda della persona). */
  unit?: { id: string; name: string; children?: number };
  /** I ruoli che chi assegna può dare sull'unità; senza, li chiede al server per l'unità scelta. */
  roles?: AssignableRole[];
  /** La persona già scelta come titolare. */
  member?: string;
  admin: boolean;
  onOrganization?: () => void;
  queryKey: string[];
  onClose: () => void;
};

// «Assegna incarico», uguale dalla scheda dell'unità e da quella della persona: ruolo, titolare, ambito, periodo e
// motivo, con l'anteprima di cosa cambia. Il server ricontrolla tutto.
export function AssignDialog({ unit, roles, member, admin, queryKey, onOrganization, onClose }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const [scope, setScope] = useState(unit?.id ?? "");
  const offered = useQuery({
    queryKey: ["assignable-roles", scope],
    queryFn: () => assignmentsApi.ofUnit(scope),
    enabled: !roles && !!scope,
  });
  const choices = roles ?? offered.data?.roles ?? [];
  const [role, setRole] = useState(roles?.length === 1 ? roles[0].id : "");
  const [kind, setKind] = useState<HolderKind>("member");
  const [holder, setHolder] = useState(member ?? "");
  const [holderSub, setHolderSub] = useState(false);
  const [onlyHere, setOnlyHere] = useState(false);
  const [from, setFrom] = useState("");
  const [until, setUntil] = useState("");
  const [reason, setReason] = useState("");
  const [override, setOverride] = useState("");
  const input = {
    role_id: role,
    member_id: kind === "member" ? holder : undefined,
    group_id: kind === "group" ? holder : undefined,
    holder_unit_id: kind === "unit" ? holder : undefined,
    holder_include_sub: kind === "unit" && holderSub,
    only_this_unit: onlyHere,
    from: from || undefined,
    until: until || undefined,
    reason: reason.trim(),
  };
  // Ruoli incompatibili: il server dice prima di salvare se l'incarico ne mette insieme due.
  const check = useQuery({
    queryKey: ["assignment-check", scope, role, kind, holder, holderSub, onlyHere, from, until],
    queryFn: () => separationApi.preview(scope, input),
    enabled: !!scope && !!role && !!holder,
  });
  const blocked = check.data?.blocked ?? false;
  const save = useMutation({
    mutationFn: () => assignmentsApi.assign(scope, input, blocked ? override.trim() : undefined),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey });
      qc.invalidateQueries({ queryKey: ["assignments", "unit", scope] });
      qc.invalidateQueries({ queryKey: ["admin-member-access"] });
      qc.invalidateQueries({ queryKey: ["assignment-check", scope] });
      onClose();
    },
  });
  const kinds: HolderKind[] = admin ? ["member", "group", "unit"] : ["member", "unit"];
  const described = choices.find((r) => r.id === role)?.description;
  return (
    <Dialog wide title={unit ? `${t("assignments.assign")} · ${unit.name}` : t("assignments.assign")} onClose={onClose}>
      <form
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (check.data && !check.isFetching) save.mutate();
        }}
      >
        {onOrganization && (
          <button type="button" className="btn justify-self-start sm:col-span-2" onClick={onOrganization}>
            {t("settings.adminAccess.assignOrganization")}
          </button>
        )}
        {!unit && (
          <label className="grid gap-1 text-sm sm:col-span-2">
            {t("assignments.scopeUnit")}
            <EntitySelect
              kind="unit"
              value={scope}
              onChange={(v) => {
                setScope(v);
                setRole("");
              }}
              aria-label={t("assignments.scopeUnit")}
            />
          </label>
        )}
        <label className="grid gap-1 text-sm sm:col-span-2">
          {t("assignments.role")}
          <OptionSelect
            options={choices.map((r) => ({ value: r.id, label: r.name }))}
            value={role}
            onChange={setRole}
          />
          {described && <span className="text-xs text-muted">{described}</span>}
        </label>
        {!member && (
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
        )}
        {kind === "unit" && (
          <label className="flex min-h-11 items-center gap-2 text-sm sm:col-span-2">
            <input type="checkbox" checked={holderSub} onChange={(e) => setHolderSub(e.target.checked)} />
            {t("assignments.holderIncludeSub")}
          </label>
        )}
        {(unit?.children ?? 1) > 0 && (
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
        <ErrorNote error={check.error} />
        {check.data && (
          <AssignImpact
            onlyHere={onlyHere}
            impact={check.data.impact}
            unit={unit?.name ?? t("assignments.impact.chosenUnit")}
          />
        )}
        {check.data && check.data.warnings.length > 0 && (
          <div className="grid gap-2 sm:col-span-2">
            <SeparationWarnings warnings={check.data.warnings} role={choices.find((r) => r.id === role)?.name} />
            {!blocked && <p className="m-0 text-xs text-muted">{t("separation.warn.proceed")}</p>}
            {blocked && !check.data.can_override && <p className="m-0 text-sm">{t("separation.blocked.cannot")}</p>}
            {blocked && check.data.can_override && (
              <label className="grid gap-1 text-sm">
                {t("separation.blocked.override")}
                <textarea className="field min-h-16" value={override} onChange={(e) => setOverride(e.target.value)} />
                <span className="text-xs text-muted">{t("separation.blocked.overrideHelp")}</span>
              </label>
            )}
          </div>
        )}
        <div className="sm:col-span-2">
          <ErrorNote error={save.error} />
        </div>
        <div className="flex gap-2 sm:col-span-2">
          <button
            className="btn btn-primary min-h-11"
            disabled={
              save.isPending ||
              !role ||
              !holder ||
              !reason.trim() ||
              !check.data ||
              check.isFetching ||
              (blocked && (!check.data?.can_override || !override.trim()))
            }
          >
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
