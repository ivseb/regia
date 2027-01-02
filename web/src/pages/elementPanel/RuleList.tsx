// Le regole in parole: si leggono, si tolgono e si cambiano nello stesso punto.
import { useEffect, useRef, useState } from "react";
import type { Rule } from "../../api";
import { useT } from "../../i18n/react";
import { ActionEditor } from "../processEditor/ActionEditor";
import { RuleSentence } from "../processEditor/RuleSentence";
import { keyFrom } from "../processEditor/model";
import { ruleSentence } from "../processEditor/rulePhrases";
import type { Panel } from "./context";
import { TextButton } from "./parts";

/** La lunghezza massima del nome di una regola. */
const NAME = 80;

/** La regola ha almeno un'azione che può avere effetto con i moduli accesi. */
export const lives = (p: Pick<Panel, "meta">, r: Rule) =>
  !r.actions.length || r.actions.some((a) => !p.meta.actions.find((x) => x.kind === a.kind)?.off);

export function RuleList({
  p,
  rules,
  newOn,
  addLabel,
  startNew,
}: {
  p: Panel;
  rules: Rule[];
  newOn: string;
  addLabel: string;
  /** Si apre già su una regola nuova: chi arriva qui ha appena chiesto di aggiungerla. */
  startNew?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState("");
  const phases = p.s.def.phases.map((x) => x.name);
  const live = { ...p.meta, actions: p.meta.actions.filter((a) => !a.off) };
  const change = (key: string, fn: (r: Rule) => void) =>
    p.edit((s) => {
      const r = s.def.rules?.find((x) => x.key === key);
      if (r) fn(r);
    });
  const add = () => {
    const name = t("elementPanel.newRule");
    const key = keyFrom(
      name,
      (p.s.def.rules ?? []).map((r) => r.key),
    );
    p.edit((s) => (s.def.rules = [...(s.def.rules ?? []), { key, name, on: newOn, actions: [] }]));
    setOpen(key);
  };
  const started = useRef(false);
  useEffect(() => {
    if (!startNew || started.current) return;
    started.current = true;
    add();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // Il nome di una regola si scrive da sé, dalla sua frase, finché nessuno gliene dà uno.
  const written = (r: Rule) => ruleSentence(t, r, p.refs, p.names).replace(/\.$/, "").slice(0, NAME);
  const close = (r: Rule) => {
    if (r.name === t("elementPanel.newRule") && r.actions.length) change(r.key, (x) => (x.name = written(x)));
    setOpen("");
  };
  // Cambiando la regola cambia anche il nome, se era quello scritto da sé.
  const edit = (r: Rule, fn: (x: Rule) => void) => {
    const own = r.name !== written(r);
    change(r.key, (x) => {
      fn(x);
      if (!own && x.actions.length) x.name = written(x);
    });
  };
  // Cambiando «quando», la regola aperta può non essere più di questo elenco: resta qui finché non la si chiude.
  const moved = p.s.def.rules?.find((r) => r.key === open && !rules.includes(r));
  return (
    <div className="flex flex-col">
      {(moved ? [...rules, moved] : rules).map((r) => (
        <div key={r.key} data-testid="regola" className={open === r.key ? "my-1 bg-side p-3" : ""}>
          <div className="flex flex-wrap items-center gap-x-4">
            <span className="min-w-0 flex-[1_1_260px] py-2 text-[15px] [overflow-wrap:anywhere]">
              {ruleSentence(t, r, p.refs, p.names)}
            </span>
            {p.canPath && (
              <span className="flex gap-x-4">
                <TextButton open={open === r.key} onClick={() => (open === r.key ? close(r) : setOpen(r.key))}>
                  {t(open === r.key ? "elementPanel.done" : "elementPanel.change")}
                </TextButton>
                <TextButton onClick={() => p.edit((s) => (s.def.rules = s.def.rules?.filter((x) => x.key !== r.key)))}>
                  {t("elementPanel.remove")}
                </TextButton>
              </span>
            )}
          </div>
          {open === r.key && (
            <RuleSentence
              rule={r}
              def={p.s.def}
              meta={live}
              refs={p.refs}
              extraValues={{ state: phases }}
              setRule={(fn) => edit(r, fn)}
              renderOther={(a, j) => (
                <ActionEditor
                  action={a}
                  schema={p.meta.actions.find((x) => x.kind === a.kind)}
                  schemas={live.actions}
                  meta={live}
                  phases={phases}
                  onChange={(n) => edit(r, (x) => (x.actions[j] = n))}
                  onRemove={() => edit(r, (x) => x.actions.splice(j, 1))}
                />
              )}
            />
          )}
        </div>
      ))}
      {p.canPath && <TextButton onClick={add}>+ {addLabel}</TextButton>}
    </div>
  );
}
