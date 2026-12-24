import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { OrgUnitNode } from "../../api";
import { programsApi } from "../../api/programsApi";
import { useT } from "../../i18n/react";
import { useLabels } from "../programs/Fields";

/** Programmi legati all'unità, direttamente o perché comprendono ciò che sta sotto a un'unità più in alto. */
export function UnitPrograms({ unit, parents }: { unit: OrgUnitNode; parents: string[] }) {
  const l = useLabels();
  const t = useT();
  const settings = useQuery({ queryKey: ["areas", "settings"], queryFn: programsApi.settings });
  const linked = (settings.data?.programs ?? []).filter(
    (a) => !a.archived && (a.unit === unit.id || (a.descendants && parents.includes(a.unit))),
  );
  if (linked.length === 0) return null;
  return (
    <section aria-label={t("programs.unitPrograms")} className="grid gap-2 border-t border-hair pt-4">
      <h3 className="m-0 text-base font-semibold">{l("unitPrograms")}</h3>
      {linked.map((a) => (
        <Link key={a.id} className="text-sm" to="/settings/programs" search={{ id: a.id }}>
          {a.name}
          {a.unit !== unit.id && (
            <span className="text-muted"> · {settings.data?.units.find((u) => u.id === a.unit)?.name}</span>
          )}
        </Link>
      ))}
    </section>
  );
}
