// Scheda «Dati»: quelli aggiunti dall'organizzazione e quelli che ci sono sempre, ognuno con la fase da
// cui è obbligatorio e quella da cui non si cambia più.
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { DATA_TYPE_LABELS, type DataType } from "../../api/fieldsApi";
import { useT } from "../../i18n/react";
import { baseFields, quoted, type BaseField, type Panel } from "./context";
import { lockedFrom, mainPath, requiredFrom, same, setRequiredFrom, untilFor, type CustomField } from "./model";
import { Options, TextButton, Value } from "./parts";

/** I tipi che si creano da qui; per gli altri (importi, formule, gruppi) c'è la pagina dei campi. */
const TYPES: DataType[] = ["string", "text", "integer", "decimal", "date", "boolean", "enum", "member"];

type Rule = { value: string; can: boolean; set: (phase: string) => void };

export function DataTab({
  p,
  open,
  setOpen,
  onNew,
}: {
  p: Panel;
  open: string;
  setOpen: (k: string) => void;
  onNew: () => void;
}) {
  const t = useT();
  const base = useMemo(() => baseFields(p.meta, p.locks, p.s.def), [p.meta, p.locks, p.s.def]);
  const data = base.filter((b) => !b.person);
  const people = base.filter((b) => b.person);
  const d = p.s.def;
  const change = (key: string, fn: (f: CustomField) => void) =>
    p.edit((s) => {
      const f = s.fields.find((x) => x.key === key);
      if (f) fn(f);
    });
  const baseRow = (b: BaseField) => (
    <FieldRow
      key={b.key}
      p={p}
      name={b.name}
      id={b.key}
      open={open}
      setOpen={setOpen}
      skipFirst
      from={
        b.requirable
          ? {
              value: requiredFrom(d, b.key),
              can: p.canPath,
              set: (v) =>
                p.edit((s) =>
                  setRequiredFrom(
                    s.def,
                    b.key,
                    { name: b.name, message: t("elementPanel.needsMessage", { name: b.name }) },
                    v,
                  ),
                ),
            }
          : undefined
      }
      lock={
        b.lockable
          ? {
              value: lockedFrom(d, p.s.locks[b.key] ?? ""),
              can: p.canLocks,
              set: (v) => p.edit((s) => (s.locks[b.key] = v && untilFor(s.def, v))),
            }
          : undefined
      }
    />
  );
  return (
    <div className="flex flex-col gap-6">
      <Group
        title={t("elementPanel.group.custom")}
        note={t("elementPanel.group.customNote")}
        action={
          p.canFields && (
            <button type="button" className="btn" onClick={onNew}>
              + {t("elementPanel.addField")}
            </button>
          )
        }
      >
        {p.s.fields.map((f) => (
          <FieldRow
            key={f.key}
            p={p}
            id={f.key}
            name={f.name || t("elementPanel.newField")}
            type={DATA_TYPE_LABELS[f.type] ?? f.type}
            open={open}
            setOpen={setOpen}
            from={
              f.type === "computed"
                ? undefined
                : { value: f.from, can: p.canFields, set: (v) => change(f.key, (x) => (x.from = v)) }
            }
            lock={{
              value: lockedFrom(d, f.until),
              can: p.canFields,
              set: (v) => p.edit((s) => (s.fields.find((x) => x.key === f.key)!.until = v && untilFor(s.def, v))),
            }}
            editor={p.canFields ? <FieldForm p={p} f={f} change={(fn) => change(f.key, fn)} /> : undefined}
          />
        ))}
      </Group>
      {data.length > 0 && (
        <Group title={t("elementPanel.group.base")} note={t("elementPanel.group.baseNote")}>
          {data.map(baseRow)}
        </Group>
      )}
      {people.length > 0 && (
        <Group title={t("elementPanel.group.people")} note={t("elementPanel.group.peopleNote")}>
          {people.map(baseRow)}
        </Group>
      )}
    </div>
  );
}

function Group({
  title,
  note,
  action,
  children,
}: {
  title: string;
  note: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section>
      <div className="flex min-h-11 flex-wrap items-center gap-x-5 gap-y-1 pb-1">
        <h2 className="m-0 text-[17px] font-bold">{title}</h2>
        <span className="flex-[1_1_220px] text-muted">{note}</span>
        {action}
      </div>
      {children}
    </section>
  );
}

function FieldRow({
  p,
  id,
  name,
  type,
  from,
  lock,
  editor,
  open,
  setOpen,
  skipFirst,
}: {
  p: Panel;
  id: string;
  name: string;
  type?: string;
  from?: Rule;
  lock?: Rule;
  editor?: ReactNode;
  open: string;
  setOpen: (k: string) => void;
  /** Un dato di base si chiede con un controllo del passaggio, e nella prima fase non si «entra». */
  skipFirst?: boolean;
}) {
  const t = useT();
  const which = open === `${id}:from` ? "from" : open === `${id}:lock` ? "lock" : "";
  const rule = which === "from" ? from : lock;
  const toggle = (k: string) => setOpen(open === `${id}:${k}` ? "" : `${id}:${k}`);
  const phases = mainPath(p.s.def).slice(which === "lock" || skipFirst ? 1 : 0);
  const cell = "flex-[1_1_220px] min-w-0";
  return (
    <div className="border-t border-hair py-1" data-testid="dato">
      <div className="flex flex-wrap items-center gap-x-5">
        <span className="min-w-0 flex-[1_1_240px] py-1 font-semibold [overflow-wrap:anywhere]">
          {name} {type && <span className="text-[13px] font-normal text-muted">{type.toLowerCase()}</span>}
        </span>
        <span className={cell}>
          {from && (
            <Value open={which === "from"} readOnly={!from.can} onClick={() => toggle("from")}>
              {from.value ? t("elementPanel.requiredFrom", { phase: from.value }) : t("elementPanel.optional")}
            </Value>
          )}
        </span>
        <span className={cell}>
          {lock ? (
            <Value open={which === "lock"} readOnly={!lock.can} onClick={() => toggle("lock")}>
              {lock.value ? t("elementPanel.lockedFrom", { phase: lock.value }) : t("elementPanel.neverLocked")}
            </Value>
          ) : (
            <span className="text-muted">{t("elementPanel.neverLocked")}</span>
          )}
        </span>
        <span className="flex-[0_0_72px]">
          {editor && (
            <TextButton open={open === `${id}:edit`} onClick={() => toggle("edit")}>
              {t("elementPanel.change")}
            </TextButton>
          )}
        </span>
      </div>
      {which && rule && (
        <Options
          ask={t(which === "lock" ? "elementPanel.ask.lockPhase" : "elementPanel.ask.fromPhase")}
          options={[
            {
              id: "",
              name: t(which === "lock" ? "elementPanel.never" : "elementPanel.isOptional"),
              on: !rule.value,
              pick: () => rule.set(""),
            },
            ...phases.map((x) => ({
              id: x.name,
              name: quoted(x.name),
              on: same(rule.value, x.name),
              pick: () => rule.set(x.name),
            })),
          ]}
        />
      )}
      {open === `${id}:edit` && editor}
    </div>
  );
}

function FieldForm({ p, f, change }: { p: Panel; f: CustomField; change: (fn: (f: CustomField) => void) => void }) {
  const t = useT();
  const name = useRef<HTMLInputElement>(null);
  const [values, setValues] = useState(f.values.join(", "));
  useEffect(() => {
    if (!f.isNew) return;
    name.current?.focus();
    name.current?.select();
  }, [f.isNew]);
  return (
    <div className="my-1 flex flex-col gap-3 bg-side p-3">
      <label className="flex max-w-[440px] flex-col gap-1">
        <span className="label">{t("elementPanel.fieldName")}</span>
        <input
          ref={name}
          className="field"
          value={f.name}
          maxLength={80}
          onChange={(e) => change((x) => (x.name = e.target.value))}
        />
      </label>
      {f.isNew && (
        <Options
          ask={t("elementPanel.fieldType")}
          options={TYPES.map((k) => ({
            id: k,
            name: DATA_TYPE_LABELS[k] ?? k,
            on: f.type === k,
            pick: () => change((x) => (x.type = k)),
          }))}
        />
      )}
      {f.isNew && f.type === "enum" && (
        <label className="flex max-w-[440px] flex-col gap-1">
          <span className="label">{t("elementPanel.fieldValues")}</span>
          <input
            className="field"
            value={values}
            onChange={(e) => {
              setValues(e.target.value);
              const list = e.target.value.split(",").map((v) => v.trim());
              change((x) => (x.values = [...new Set(list.filter(Boolean))]));
            }}
          />
        </label>
      )}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
        <button
          type="button"
          className="btn"
          onClick={() => p.edit((s) => (s.fields = s.fields.filter((x) => x.key !== f.key)))}
        >
          {t("elementPanel.removeField")}
        </button>
        {!f.isNew && <span className="text-[13px] text-muted">{t("elementPanel.removeFieldNote")}</span>}
        {!f.isNew && (
          <Link
            to="/settings/fields"
            search={{ field: f.key }}
            className="inline-flex min-h-11 items-center font-semibold text-accent hover:underline"
          >
            {t("elementPanel.moreFieldSettings")}
          </Link>
        )}
      </div>
    </div>
  );
}
