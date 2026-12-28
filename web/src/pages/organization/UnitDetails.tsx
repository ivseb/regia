import type { OrgUnitNode } from "../../api";
import type { AdviceArea } from "../../api/reviewsApi";
import { useT } from "../../i18n/react";
import { ancestorIds } from "./orgTree";
import { UnitAssignments } from "./UnitAssignments";
import { UnitPeople } from "./UnitPeople";
import { UnitPrograms } from "./UnitPrograms";

/** Il tipo di unità e il suo codice, sotto al nome. */
export function UnitKind({ unit: u }: { unit: OrgUnitNode }) {
  const t = useT();
  return (
    <span className="text-[13px] text-muted">
      {[t(`budget.org.kind.${u.kind}`), u.code, u.archived && t("budget.org.archived")].filter(Boolean).join(" · ")}
    </span>
  );
}

/** Ciò che si legge di un'unità, uguale nell'organigramma e in «Il mio reparto». */
export function UnitDetails({
  unit: u,
  items,
  areas,
  admin,
  canEdit,
  own,
  onChanged = () => undefined,
}: {
  unit: OrgUnitNode;
  items: OrgUnitNode[];
  areas: AdviceArea[];
  admin: boolean;
  canEdit: boolean;
  /** La guida chi sta leggendo: il suo nome non gli serve. */
  own?: boolean;
  /** Serve solo dove si può modificare. */
  onChanged?: () => void;
}) {
  const t = useT();
  const advice = areas.filter((a) => a.needed && a.unit_id === u.id).map((a) => a.name);
  return (
    <>
      {(!own || advice.length > 0) && (
        <dl className="m-0 grid gap-2 text-[14px]">
          {!own && (
            <div>
              <dt className="text-[12.5px] text-muted">{t("budget.org.field.manager")}</dt>
              <dd className={`m-0 font-semibold ${u.manager_name ? "" : "text-flag"}`}>
                {u.manager_name || t("organization.chart.noLead")}
              </dd>
            </div>
          )}
          {advice.length > 0 && (
            <div>
              <dt className="text-[12.5px] text-muted">{t("organization.chart.givesTitle")}</dt>
              <dd className="m-0 font-semibold">{advice.join(", ")}</dd>
            </div>
          )}
        </dl>
      )}
      <UnitPeople unit={u} admin={admin} canEdit={canEdit && !u.archived} onChanged={onChanged} />
      {!u.archived && <UnitAssignments unit={u} admin={admin} />}
      {admin && !u.archived && <UnitPrograms unit={u} parents={[...ancestorIds(items, [u.id])]} />}
    </>
  );
}

/** Dove sta l'unità: ogni livello sopra è un collegamento. `start` è il punto di partenza, se ce n'è uno. */
export function UnitParents({
  unit,
  items,
  start,
  onOpen,
}: {
  unit: OrgUnitNode;
  items: OrgUnitNode[];
  start?: { name: string; onOpen: () => void };
  onOpen: (id: string) => void;
}) {
  const t = useT();
  const above = ancestorIds(items, [unit.id]);
  const steps = items
    .filter((u) => above.has(u.id))
    .map((u) => ({ id: u.id, name: u.name, onOpen: () => onOpen(u.id) }));
  if (start) steps.unshift({ id: "", ...start });
  if (steps.length === 0) return null;
  return (
    <nav aria-label={t("organization.chart.under")} className="flex flex-wrap items-center gap-x-2 text-[13px]">
      {steps.map((s, i) => (
        <span key={s.id} className="flex items-center gap-2">
          {i > 0 && <span aria-hidden>›</span>}
          <button type="button" className="touch-44 text-accent underline" onClick={s.onOpen}>
            {s.name}
          </button>
        </span>
      ))}
    </nav>
  );
}
