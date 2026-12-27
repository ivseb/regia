// Che cosa trova nel menu chi ha il ruolo: Regia propone, l'organizzazione tiene o cambia. Non tocca i permessi.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type AdminRole } from "../../api/adminApi";
import { ErrorNote } from "../../components/ErrorNote";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";

/** Le aree nell'ordine del menu, con il nome che hanno lì (le chiavi sono quelle di rbac.MenuAreas). */
const AREAS: [string, Key][] = [
  ["demand", "shell.nav.section.demand"],
  ["projects", "shell.nav.section.projects"],
  ["delivery", "roles.menu.boards"],
  ["testing", "testing.nav.menu"],
  ["releases", "shell.nav.rilasci"],
  ["grc", "shell.colors.section.grc"],
  ["devsecops", "shell.nav.devsecops"],
  ["documents", "shell.nav.documents"],
  ["architecture", "shell.nav.architecture"],
];

export function RoleMenuAreas({ role }: { role: AdminRole }) {
  const t = useT();
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: (areas: string[] | null) => adminApi.roleMenuAreas(role.id, areas),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["admin-roles"] });
      void qc.invalidateQueries({ queryKey: ["me", "profilo"] });
    },
  });
  // Chi amministra e il ruolo d'emergenza vedono tutto: non c'è niente da scegliere.
  if (role.admin) return null;
  const toggle = (area: string, on: boolean) =>
    save.mutate(AREAS.map(([a]) => a).filter((a) => (a === area ? on : role.menu_areas.includes(a))));
  return (
    <fieldset className="m-0 flex flex-col gap-2 border-0 p-0" data-testid="ruolo-menu" disabled={save.isPending}>
      <legend className="p-0 font-semibold">{t("roles.menu.title")}</legend>
      <p className="m-0 max-w-[620px] text-[12.5px] text-muted">{t("roles.menu.help")}</p>
      <div className="flex flex-wrap gap-x-5 gap-y-1">
        {AREAS.map(([area, label]) => (
          <label key={area} className="inline-flex min-h-11 items-center gap-2 md:min-h-8">
            <input
              type="checkbox"
              checked={role.menu_areas.includes(area)}
              onChange={(e) => toggle(area, e.target.checked)}
            />
            {t(label)}
          </label>
        ))}
      </div>
      <p className="m-0 text-[12.5px] text-muted">
        {t(role.menu_areas_chosen ? "roles.menu.chosen" : "roles.menu.proposed")}{" "}
        {role.menu_areas_chosen && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => save.mutate(null)}>
            {t("roles.menu.reset")}
          </button>
        )}
      </p>
      <ErrorNote error={save.error} />
    </fieldset>
  );
}
