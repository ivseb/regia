import { useMutation } from "@tanstack/react-query";
import { orgApi, type OrgUnitNode } from "../../api";
import type { AdviceArea } from "../../api/reviewsApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ancestorIds } from "./orgTree";
import { SideSheet } from "./SideSheet";
import { UnitAssignments } from "./UnitAssignments";
import { MoveForm, UnitForm } from "./UnitForms";
import { UnitPeople } from "./UnitPeople";
import { UnitPrograms } from "./UnitPrograms";

export type UnitAction = { kind: "add" | "edit" } | { kind: "move"; parent?: string };

type Props = {
  unit: OrgUnitNode;
  items: OrgUnitNode[];
  areas: AdviceArea[];
  admin: boolean;
  canEdit: boolean;
  action?: UnitAction;
  onAction: (a?: UnitAction) => void;
  onOpen: (id: string) => void;
  onChanged: () => void;
  onClose: () => void;
};

/** La scheda di un'unità: chi la guida, chi ne fa parte, che pareri dà, e tutto ciò che si può cambiare. */
export function UnitPanel(props: Props) {
  const { unit: u, items, action, onAction } = props;
  const t = useT();
  const archive = useMutation({
    mutationFn: () => orgApi.updateUnit(u.id, { archived: !u.archived }),
    onSuccess: props.onChanged,
  });
  const done = () => {
    onAction(undefined);
    props.onChanged();
  };
  const cancel = () => onAction(undefined);
  const advice = props.areas.filter((a) => a.needed && a.unit_id === u.id).map((a) => a.name);
  return (
    <SideSheet
      title={u.name}
      detail={
        <span className="text-[13px] text-muted">
          {[t(`budget.org.kind.${u.kind}`), u.code, u.archived && t("budget.org.archived")].filter(Boolean).join(" · ")}
        </span>
      }
      onClose={props.onClose}
    >
      <Parents {...props} />
      {props.canEdit && !action && (
        <div className="flex flex-wrap gap-2">
          {!u.archived && (
            <>
              <button className="btn btn-primary min-h-11" onClick={() => onAction({ kind: "edit" })}>
                {t("budget.org.edit")}
              </button>
              <button className="btn min-h-11" onClick={() => onAction({ kind: "add" })}>
                {t("budget.org.addChild")}
              </button>
              <button className="btn min-h-11" onClick={() => onAction({ kind: "move" })}>
                {t("budget.org.move")}
              </button>
            </>
          )}
          <button className="btn min-h-11" disabled={archive.isPending} onClick={() => archive.mutate()}>
            {t(u.archived ? "budget.org.restore" : "budget.org.archive")}
          </button>
        </div>
      )}
      <ErrorNote error={archive.error} />
      {action?.kind === "edit" && (
        <UnitForm unit={u} items={items} admin={props.admin} parent={null} onDone={done} onCancel={cancel} />
      )}
      {action?.kind === "add" && (
        <UnitForm
          admin={props.admin}
          parent={u}
          items={items}
          onDone={(saved) => {
            done();
            props.onOpen(saved.id);
          }}
          onCancel={cancel}
        />
      )}
      {action?.kind === "move" && (
        <MoveForm unit={u} items={items} parent={action.parent} onDone={done} onCancel={cancel} />
      )}
      {!action && (
        <>
          <dl className="m-0 grid gap-2 text-[14px]">
            <div>
              <dt className="text-[12.5px] text-muted">{t("budget.org.field.manager")}</dt>
              <dd className={`m-0 font-semibold ${u.manager_name ? "" : "text-flag"}`}>
                {u.manager_name || t("organization.chart.noLead")}
              </dd>
            </div>
            {advice.length > 0 && (
              <div>
                <dt className="text-[12.5px] text-muted">{t("organization.chart.givesTitle")}</dt>
                <dd className="m-0 font-semibold">{advice.join(", ")}</dd>
              </div>
            )}
          </dl>
          <UnitPeople unit={u} admin={props.admin} canEdit={props.canEdit && !u.archived} onChanged={props.onChanged} />
          {!u.archived && <UnitAssignments unit={u} admin={props.admin} />}
          {props.admin && !u.archived && <UnitPrograms unit={u} parents={[...ancestorIds(items, [u.id])]} />}
        </>
      )}
    </SideSheet>
  );
}

/** Dove sta l'unità: ogni livello sopra è un collegamento. */
function Parents({ unit, items, onOpen }: Props) {
  const t = useT();
  const above = ancestorIds(items, [unit.id]);
  if (above.size === 0) return null;
  return (
    <nav aria-label={t("organization.chart.under")} className="flex flex-wrap items-center gap-x-2 text-[13px]">
      {items
        .filter((u) => above.has(u.id))
        .map((u, i) => (
          <span key={u.id} className="flex items-center gap-2">
            {i > 0 && <span aria-hidden>›</span>}
            <button type="button" className="touch-44 text-accent underline" onClick={() => onOpen(u.id)}>
              {u.name}
            </button>
          </span>
        ))}
    </nav>
  );
}
