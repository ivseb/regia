// I pezzi di una freccia che non sono ciò che serve: il pulsante, chi lo può usare e i comandi per aggiungere.
import { useState } from "react";
import { useT } from "../../i18n/react";
import { baseFields, capital, listed, ownRoles, type Panel } from "./context";
import { onlyNeeds } from "./model";
import { Line, Options, TextButton, Value, type Option } from "./parts";
import { requiredOptions } from "./phaseOptions";

/** Il pulsante con cui si passa, e se chiede di scrivere il motivo. */
export function StepButton({ p, at }: { p: Panel; at: number }) {
  const t = useT();
  const step = p.s.def.transitions[at];
  const edit = (fn: (x: typeof step) => void) => p.edit((s) => fn(s.def.transitions[at]));
  if (step.system)
    return (
      <Line label={t("elementPanel.step.how")}>
        <p className="m-0 py-2 text-[15px]">{t("elementPanel.step.alone")}</p>
      </Line>
    );
  return (
    <Line label={t("elementPanel.step.button")}>
      <span className="flex flex-wrap items-center gap-x-5 gap-y-1 py-1">
        {p.canPath ? (
          <input
            className="field max-w-[320px]"
            value={step.label ?? ""}
            maxLength={60}
            aria-label={t("elementPanel.step.button")}
            onChange={(e) => edit((x) => (x.label = e.target.value))}
          />
        ) : (
          <span className="text-[15px]">«{step.label || step.to}»</span>
        )}
        {(p.canPath || step.comment_required) && (
          <label className="flex min-h-11 items-center gap-2.5">
            <input
              type="checkbox"
              className="size-4 flex-none accent-[var(--accent)]"
              checked={!!step.comment_required}
              disabled={!p.canPath}
              onChange={(e) => edit((x) => (x.comment_required = e.target.checked || undefined))}
            />
            <span>{t("elementPanel.step.reason")}</span>
          </label>
        )}
      </span>
    </Line>
  );
}

/** Chi può far passare l'elemento. */
export function Who({ p, at, open, toggle }: { p: Panel; at: number; open: boolean; toggle: () => void }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const step = p.s.def.transitions[at];
  if (step.system) return null;
  const own = ownRoles(p.meta, p.s.def);
  const roles = step.roles ?? [];
  const options: Option[] = [
    {
      id: "",
      name: t("elementPanel.anyone"),
      on: !roles.length,
      pick: () => p.edit((s) => (s.def.transitions[at].roles = undefined)),
    },
    ...p.meta.roles
      .filter((r) => all || own.has(r.key.toLowerCase()) || roles.includes(r.key))
      .map((r) => ({
        id: r.key,
        name: r.name,
        on: roles.includes(r.key),
        pick: () =>
          p.edit((s) => {
            const x = s.def.transitions[at];
            x.roles = roles.includes(r.key) ? roles.filter((k) => k !== r.key) : [...roles, r.key];
          }),
      })),
  ];
  return (
    <Line label={t("elementPanel.row.who")}>
      <Value open={open} readOnly={!p.canPath} onClick={toggle}>
        {capital(
          listed(
            options.filter((o) => o.on).map((o) => o.name),
            true,
          ),
        )}
      </Value>
      {open && (
        <Options ask={t("elementPanel.step.askWho")} options={options} many>
          {!all && own.size < p.meta.roles.length && (
            <TextButton onClick={() => setAll(true)}>{t("elementPanel.allRoles")}</TextButton>
          )}
        </Options>
      )}
    </Line>
  );
}

/** Aggiungere: un controllo che c'è già, un dato che dev'essere scritto, oppure qualcosa di nuovo. */
export function AddNeed({
  p,
  from,
  to,
  at,
  onNewField,
  onNewGate,
}: {
  p: Panel;
  from: string;
  to: string;
  at: number;
  onNewField: (from: string) => void;
  onNewGate: () => void;
}) {
  const t = useT();
  const d = p.s.def;
  const step = d.transitions[at];
  const base = baseFields(p.meta, p.locks, d);
  // I controlli che chiedono solo un dato stanno già tra i dati.
  const gates: Option[] = (d.gates ?? [])
    .filter((g) => {
      const f = onlyNeeds(g);
      return !step.gates?.includes(g.key) && !(f && base.some((b) => b.requirable && b.key.toLowerCase() === f));
    })
    .map((g) => ({
      id: g.key,
      name: g.name,
      on: false,
      pick: () =>
        p.edit((s) => {
          const x = s.def.transitions[at];
          x.gates = [...(x.gates ?? []), g.key];
        }),
    }));
  const fields = p.canFields && from ? requiredOptions({ ...p, phase: to }, base, false) : [];
  return (
    <div data-testid="aggiungi-serve">
      {gates.length > 0 && <Options ask={t("elementPanel.step.addCheck")} options={gates} many />}
      {fields.length > 0 && (
        <Options ask={t("elementPanel.step.addField")} options={fields} many>
          <TextButton onClick={() => onNewField(to)}>+ {t("elementPanel.createField")}</TextButton>
        </Options>
      )}
      <TextButton onClick={onNewGate}>+ {t("elementPanel.step.addOwn")}</TextButton>
    </div>
  );
}
