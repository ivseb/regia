// «Assegna sull'organizzazione» dalla scheda della persona: solo i ruoli che valgono su tutta l'organizzazione.
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { adminApi, type AccessGrant, type AdminMember } from "../../api/adminApi";
import { useT } from "../../i18n/react";
import { OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { SeparationOverride } from "./SeparationOverride";
import { SeparationWarnings } from "./SeparationWarnings";
import { isMachineRole, roleDescription } from "./systemRoles";
import { Dialog } from "../../components/work-ui";

export function AdminOrganizationAssignment({
  member,
  grants,
  onUnit,
  refresh,
  close,
}: {
  member: AdminMember;
  grants: AccessGrant[];
  onUnit?: () => void;
  refresh: () => void;
  close: () => void;
}) {
  const t = useT();
  const roles = useQuery({ queryKey: ["admin-roles"], queryFn: adminApi.roles });
  const [roleID, setRoleID] = useState("");
  const [until, setUntil] = useState("");
  const choices = (roles.data?.items ?? []).filter(
    (r) =>
      r.scopes.includes("org") &&
      (member.member_type !== "supplier" || r.external_org) &&
      !grants.some((g) => g.scope === "tenant" && g.source === "direct" && g.role_id === r.id),
  );
  const chosen = choices.find((r) => r.id === roleID);
  const requiresExpiry = chosen?.expiry_max_days != null || member.member_type === "supplier";
  const save = useMutation({
    mutationFn: (override?: string) =>
      adminApi.assign(roleID, { member_id: member.id, expires_at: until || undefined }, override),
    onSuccess: (result) => {
      refresh();
      if (!result.warnings?.length) close();
    },
  });
  return (
    <Dialog title={t("settings.adminAccess.assignOrganization")} onClose={close}>
      {save.isSuccess ? (
        <div className="grid gap-3">
          <SeparationWarnings warnings={save.data.warnings ?? []} />
          <button type="button" className="btn justify-self-end" onClick={close}>
            {t("settings.common.close")}
          </button>
        </div>
      ) : (
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(undefined);
          }}
        >
          {onUnit && (
            <button type="button" className="btn justify-self-start" onClick={onUnit}>
              {t("settings.adminAccess.assignUnit")}
            </button>
          )}
          <p className="m-0 text-muted">
            {t("settings.adminAccess.assignOrganizationHelp", { name: member.display_name })}
          </p>
          <OptionSelect
            className="field"
            aria-label={t("settings.admin.roleToAssign")}
            placeholder={t("settings.admin.assignARole")}
            value={roleID}
            onChange={(id) => {
              setRoleID(id);
              save.reset();
            }}
            options={choices.map((r) => ({
              value: r.id,
              label: r.name,
              detail: roleDescription(r) || undefined,
              group: isMachineRole(r) ? t("roles.guide.machines") : t("roles.guide.persone"),
            }))}
          />
          <label className="grid gap-1">
            <span className="label">
              {chosen?.expiry_max_days != null
                ? t("access.role.until", { days: chosen.expiry_max_days })
                : t("access.expiry.date")}
            </span>
            <input
              type="date"
              className="field"
              value={until}
              required={requiresExpiry}
              onChange={(e) => {
                setUntil(e.target.value);
                save.reset();
              }}
            />
          </label>
          <ErrorNote error={roles.error ?? save.error} />
          <SeparationOverride
            error={save.error}
            pending={save.isPending}
            onOverride={(reason) => save.mutate(reason)}
          />
          <button
            className="btn btn-primary justify-self-end"
            disabled={!chosen || save.isPending || (requiresExpiry && !until)}
          >
            {t("settings.admin.assegna")}
          </button>
        </form>
      )}
    </Dialog>
  );
}
