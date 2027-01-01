import { useMutation } from "@tanstack/react-query";
import { orgApi, type OrgUnitNode } from "../../api";
import type { AdviceArea } from "../../api/reviewsApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ArchiveUnit } from "./ArchiveUnit";
import { SideSheet } from "./SideSheet";
import { UnitDetails, UnitKind, UnitParents } from "./UnitDetails";
import { MoveForm, UnitForm } from "./UnitForms";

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
  return (
    <SideSheet title={u.name} detail={<UnitKind unit={u} />} onClose={props.onClose}>
      <UnitParents unit={u} items={items} onOpen={props.onOpen} />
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
          {u.archived ? (
            <button className="btn min-h-11" disabled={archive.isPending} onClick={() => archive.mutate()}>
              {t("budget.org.restore")}
            </button>
          ) : (
            <ArchiveUnit unit={u} pending={archive.isPending} onArchive={() => archive.mutate()} />
          )}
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
        <UnitDetails
          unit={u}
          items={items}
          areas={props.areas}
          admin={props.admin}
          canEdit={props.canEdit}
          onChanged={props.onChanged}
        />
      )}
    </SideSheet>
  );
}
