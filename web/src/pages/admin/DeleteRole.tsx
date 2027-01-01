// «Elimina il ruolo»: il numero di persone che lo perdono si legge prima, e si conta quando la domanda si può aprire.
import { useQuery } from "@tanstack/react-query";
import { adminApi, type AdminRole } from "../../api/adminApi";
import { ConfirmStep } from "../../components/ConfirmStep";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { deleteRoleEffects } from "./roleEffects";

export function DeleteRole({ role, pending, onDelete }: { role: AdminRole; pending: boolean; onDelete: () => void }) {
  const t = useT();
  const reach = useQuery({
    // Incarichi e gruppi cambiano il conto: la chiave li segue, così dopo averne tolto uno il numero è quello nuovo.
    queryKey: ["admin-roles", "reach", role.id, role.members.length, role.groups.length],
    queryFn: () => adminApi.roleReach(role.id),
    staleTime: 0,
  });
  return (
    <>
      <ConfirmStep
        label={t("settings.admin.deleteRole")}
        question={t("settings.roleEffects.question", { name: role.name })}
        confirmLabel={t("settings.admin.deleteRole")}
        effects={reach.data ? deleteRoleEffects(reach.data) : []}
        disabled={pending || !reach.data}
        danger
        onConfirm={onDelete}
        testId="ruolo-elimina"
      />
      <ErrorNote error={reach.error} />
    </>
  );
}
