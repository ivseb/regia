// I segni di un ruolo: «accesso d'emergenza» (lo si accende qui), «assegnabile a un esterno» e scadenza obbligatoria
// (li dice il ruolo di sistema del revisore esterno). Le regole le verifica il server.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ErrorNote";
import { useT } from "../../i18n/react";
import { emergencyApi } from "../../api/emergencyApi";
import type { AdminRole } from "../../api/adminApi";
import { Tag } from "../../components/adminUi";

export function RoleMarks({ role }: { role: AdminRole }) {
  const t = useT();
  const qc = useQueryClient();
  const mark = useMutation({
    mutationFn: (on: boolean) => emergencyApi.markRole(role.id, on),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["admin-roles"] }),
  });
  return (
    <div className="flex flex-col gap-1.5">
      {(role.external_org || role.expiry_max_days != null) && (
        <span className="flex flex-wrap gap-1">
          {role.external_org && <Tag tone="accent">{t("access.role.external")}</Tag>}
          {role.expiry_max_days != null && (
            <Tag tone="flag">{t("access.role.expiryRequired", { days: role.expiry_max_days })}</Tag>
          )}
        </span>
      )}
      {!role.admin && (
        <label className="flex items-start gap-2">
          <input
            type="checkbox"
            className="mt-0.5"
            checked={role.emergency}
            disabled={mark.isPending}
            onChange={(e) => mark.mutate(e.target.checked)}
          />
          <span>
            {t("access.role.emergency")}
            <span className="block text-[12.5px] text-muted">{t("access.role.emergencyHelp")}</span>
          </span>
        </label>
      )}
      <ErrorNote error={mark.error} />
    </div>
  );
}
