import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { orgApi, type OrgKind, type OrgUnitNode } from "../../api";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Field } from "../budget/budget-ui";
import { subtreeIds } from "./orgTree";
import { UnitAccessFields, type UnitAccessValue } from "./UnitAccessFields";

// I team si creano da Tempo → Team, perché nascono con il loro spazio di lavoro.
const KINDS: OrgKind[] = ["company", "division", "department", "program"];

/** Il tipo più probabile sotto un padre: la prima unità è la società, poi le divisioni, poi i reparti. */
const likelyKind = (parent?: OrgUnitNode | null): OrgKind =>
  !parent ? "company" : parent.kind === "company" ? "division" : "department";

/** Voci «sotto a»: le unità attive, senza quelle da escludere. */
const placesOf = (items: OrgUnitNode[], exclude?: Set<string>) =>
  items
    .filter((u) => !u.archived && u.kind !== "supplier" && !exclude?.has(u.id))
    .map((u) => ({ value: u.id, label: u.name, detail: u.path === u.name ? undefined : u.path }));

/** Crea un'unità (sotto parent, che si può cambiare) o modifica quella data. */
export function UnitForm({
  unit,
  parent,
  items,
  admin,
  onDone,
  onCancel,
}: {
  unit?: OrgUnitNode;
  parent: OrgUnitNode | null;
  items: OrgUnitNode[];
  /** Visibilità e ruolo d'appartenenza sono regole d'accesso: solo di chi amministra. */
  admin: boolean;
  onDone: (saved: OrgUnitNode) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [name, setName] = useState(unit?.name ?? "");
  const [under, setUnder] = useState(parent?.id ?? "");
  const [chosenKind, setKind] = useState<OrgKind | undefined>(unit?.kind);
  const kind = chosenKind ?? likelyKind(items.find((u) => u.id === under));
  const [expires, setExpires] = useState(unit?.expires_on ?? "");
  const [code, setCode] = useState(unit?.code ?? "");
  const [manager, setManager] = useState(unit?.manager_id ?? "");
  const [access, setAccess] = useState<UnitAccessValue>({
    visibility: unit?.visibility ?? "summary",
    member_role_id: unit?.member_role_id ?? "",
  });
  const save = useSingleSubmission({
    mutationFn: () => {
      const program = kind === "program";
      return unit
        ? orgApi.updateUnit(unit.id, {
            name,
            kind,
            code,
            manager_id: manager,
            expires_on: program ? expires : undefined,
            ...(admin ? access : {}),
          })
        : orgApi.createUnit({
            name,
            kind,
            expires_on: program && expires ? expires : undefined,
            code: code || undefined,
            manager_id: manager || undefined,
            parent_id: under || undefined,
          });
    },
    onSuccess: onDone,
  });
  const heading = unit
    ? t("budget.org.editHeading", { name: unit.name })
    : parent
      ? t("budget.org.newUnderHeading", { name: parent.name })
      : t("organization.chart.add");
  return (
    <form
      className="grid gap-4"
      aria-label={heading}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.org.field.name")}>
        <input className="field" required autoFocus value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      {!unit && items.length > 0 && (
        <Field label={t("organization.chart.under")}>
          <OptionSelect value={under} onChange={setUnder} options={placesOf(items)} noneLabel={t("budget.org.onTop")} />
        </Field>
      )}
      {kind !== "team" && (
        <Field label={t("budget.org.field.kind")}>
          <OptionSelect
            value={kind}
            onChange={(v) => setKind(v as OrgKind)}
            options={KINDS.map((k) => ({ value: k, label: t(`budget.org.kind.${k}`) }))}
          />
        </Field>
      )}
      {kind === "program" && (
        <Field label={t("budget.org.field.expiresOn")}>
          <input type="date" className="field" value={expires} onChange={(e) => setExpires(e.target.value)} />
        </Field>
      )}
      <Field label={t("budget.org.field.manager")}>
        <EntitySelect
          kind="member"
          value={manager}
          onChange={setManager}
          noneLabel={t("organization.chart.assignLater")}
        />
      </Field>
      <Field label={t("budget.org.field.code")}>
        <input
          className="field font-mono"
          value={code}
          onChange={(e) => setCode(e.target.value)}
          placeholder={t("budget.org.field.codeHint")}
        />
      </Field>
      {unit && admin && <UnitAccessFields unit={unit} value={access} onChange={setAccess} />}
      <ErrorNote error={save.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary min-h-11" disabled={save.isPending || !name.trim()}>
          {unit ? t("budget.org.save") : t("organization.chart.create")}
        </button>
        <button type="button" className="btn min-h-11" onClick={onCancel}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

/** Sposta un'unità, con tutto ciò che ha sotto. */
export function MoveForm({
  unit,
  items,
  parent: proposed,
  onDone,
  onCancel,
}: {
  unit: OrgUnitNode;
  items: OrgUnitNode[];
  /** Destinazione già scelta trascinando il riquadro. */
  parent?: string;
  onDone: () => void;
  onCancel: () => void;
}) {
  const t = useT();
  const exclude = subtreeIds(items, unit.id);
  const [parent, setParent] = useState(proposed && !exclude.has(proposed) ? proposed : (unit.parent_id ?? ""));
  const move = useMutation({ mutationFn: () => orgApi.moveUnit(unit.id, parent), onSuccess: onDone });
  return (
    <form
      className="grid gap-4"
      aria-label={t("budget.org.moveHeading", { name: unit.name })}
      onSubmit={(e) => {
        e.preventDefault();
        move.mutate();
      }}
    >
      <Field label={t("organization.chart.moveUnder", { name: unit.name })}>
        <OptionSelect
          value={parent}
          onChange={setParent}
          options={placesOf(items, exclude)}
          noneLabel={t("budget.org.onTop")}
        />
      </Field>
      {exclude.size > 1 && (
        <p className="m-0 text-[13px] text-muted">{t("organization.chart.moveWith", { count: exclude.size - 1 })}</p>
      )}
      <ErrorNote error={move.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary min-h-11" disabled={move.isPending || parent === (unit.parent_id ?? "")}>
          {t("budget.org.moveConfirm")}
        </button>
        <button type="button" className="btn min-h-11" onClick={onCancel}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}
