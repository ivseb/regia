// Scheda «Percorso»: il disegno e, sotto, la fase scelta con il nome, il posto e le sue regole.
import { useEffect, useRef, useState } from "react";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { baseFields, listed, linkSentence, quoted, type Panel } from "./context";
import {
  drop,
  entries,
  linkFrom,
  linkTo,
  lockedFrom,
  mainPath,
  neighbours,
  rename,
  requiredFrom,
  rulesAnytime,
  rulesIn,
  same,
  shift,
} from "./model";
import { Options, TextButton } from "./parts";
import { PathDrawing } from "./PathDrawing";
import { eventFor } from "../processEditor/rulePhrases";
import { PhaseRules } from "./PhaseRules";
import { StepRules } from "./StepRules";
import { lives, RuleList } from "./RuleList";

export function PathTab({ p, onNewField }: { p: Panel; onNewField: (from: string) => void }) {
  const t = useT();
  const [panel, setPanel] = useState<"" | "name" | "drop">("");
  const main = mainPath(p.s.def);
  const at = main.findIndex((x) => same(x.name, p.phase));
  const fixed = (p.meta.fixed_phases ?? []).some((x) => same(x, p.phase));
  // Ciò che parte alla nascita si legge nella prima fase.
  const anytime = rulesAnytime(p.s.def).filter((r) => r.on !== "create" && lives(p, r));
  const pick = (name: string, from?: string) => {
    setPanel("");
    p.pick(name, from);
  };
  const move = (by: -1 | 1) => p.edit((s) => shift(s.def, p.phase, by));
  return (
    <div className="flex flex-col gap-5">
      <PathDrawing p={{ ...p, pick }} onAdded={() => setPanel("name")} />
      {p.from ? (
        <section aria-label={t("elementPanel.step.rules")}>
          <h2 className="m-0 flex min-h-11 items-center text-[20px] font-bold [overflow-wrap:anywhere]">
            {t("elementPanel.step.title", { from: p.from, to: p.phase })}
          </h2>
          <StepRules key={`${p.from}>${p.phase}`} p={p} from={p.from} to={p.phase} onNewField={onNewField} />
        </section>
      ) : (
        <section aria-label={t("elementPanel.phaseRules")}>
          <div className="flex flex-wrap items-center gap-x-5">
            <h2 className="m-0 min-w-0 flex-[1_1_200px] text-[20px] font-bold [overflow-wrap:anywhere]">{p.phase}</h2>
            {p.canPath && (
              <>
                {!fixed && (
                  <TextButton open={panel === "name"} onClick={() => setPanel(panel === "name" ? "" : "name")}>
                    {t("elementPanel.rename")}
                  </TextButton>
                )}
                {at > 1 && at < main.length - 1 && (
                  <TextButton onClick={() => move(-1)}>← {t("elementPanel.moveBefore")}</TextButton>
                )}
                {at > 0 && at < main.length - 2 && (
                  <TextButton onClick={() => move(1)}>{t("elementPanel.moveAfter")} →</TextButton>
                )}
                {!fixed && (
                  <TextButton open={panel === "drop"} onClick={() => setPanel(panel === "drop" ? "" : "drop")}>
                    {t("elementPanel.remove")}
                  </TextButton>
                )}
              </>
            )}
          </div>
          {fixed && p.canPath && <p className="m-0 text-[13px] text-muted">{t("elementPanel.fixedPhase")}</p>}
          {panel === "name" && <RenamePhase p={p} onDone={() => setPanel("")} />}
          {panel === "drop" && <DropPhase key={p.phase} p={p} onDone={() => setPanel("")} />}
          <PhaseRules key={p.phase} p={p} onNewField={onNewField} />
        </section>
      )}
      {(anytime.length > 0 || p.canPath) && (
        <section aria-label={t("elementPanel.anytime")}>
          <h2 className="m-0 text-[17px] font-bold">{t("elementPanel.anytime")}</h2>
          <p className="m-0 text-muted">{t("elementPanel.anytimeHelp")}</p>
          <RuleList
            p={p}
            rules={anytime}
            newOn={eventFor("change", { field: p.meta.fields?.[0]?.key })}
            addLabel={t("elementPanel.addAnytime")}
          />
        </section>
      )}
    </div>
  );
}

function RenamePhase({ p, onDone }: { p: Panel; onDone: () => void }) {
  const t = useT();
  const [name, setName] = useState(p.phase);
  const [wrong, setWrong] = useState<Key | "">("");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    input.current?.focus();
    input.current?.select();
  }, []);
  const apply = () => {
    const to = name.trim();
    const clash = !same(to, p.phase) && p.s.def.phases.some((x) => same(x.name, to));
    // Virgole, due punti e virgolette separano i valori nelle condizioni.
    if (/[,:"«»]/.test(to)) return setWrong("elementPanel.nameSigns");
    if (!to || clash) return setWrong(clash ? "elementPanel.nameTaken" : "");
    p.edit((s) => {
      // Il pulsante che porta qui segue il nome della fase, se nessuno gliene ha dato uno suo.
      for (const i of entries(s.def, p.phase)) {
        const x = s.def.transitions[i];
        if (!x.system && (!x.label || same(x.label, p.phase))) x.label = to;
      }
      if (to !== p.phase) rename(s, p.base, p.typeKey, p.phase, to);
    });
    p.pick(to);
    onDone();
  };
  return (
    <form
      className="my-2 flex max-w-[480px] flex-col gap-2 bg-side p-3"
      onSubmit={(e) => {
        e.preventDefault();
        apply();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("elementPanel.phaseName")}</span>
        <input
          ref={input}
          className="field"
          value={name}
          maxLength={60}
          aria-invalid={wrong !== ""}
          onChange={(e) => {
            setWrong("");
            setName(e.target.value);
          }}
        />
      </label>
      {wrong && (
        <p role="alert" className="m-0 text-danger">
          {t(wrong)}
        </p>
      )}
      <p className="m-0 text-[13px] text-muted">{t("elementPanel.renameFollows")}</p>
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary" disabled={!name.trim()}>
          {t("elementPanel.done")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("elementPanel.cancel")}
        </button>
      </div>
    </form>
  );
}

function DropPhase({ p, onDone }: { p: Panel; onDone: () => void }) {
  const t = useT();
  const d = p.s.def;
  const main = mainPath(d);
  const at = main.findIndex((x) => same(x.name, p.phase));
  const { prev, next } = neighbours(d, p.phase);
  const [dest, setDest] = useState((next ?? prev)?.name ?? "");
  const end = at === 0 || (at > 0 && at === main.length - 1);
  if (end || !dest)
    return (
      <div className="my-2 flex flex-col items-start gap-2 bg-side p-3">
        <p className="m-0 font-semibold">{t("elementPanel.cannotRemove", { phase: p.phase })}</p>
        <p className="m-0">{t(at === 0 ? "elementPanel.isStart" : "elementPanel.isEnd")}</p>
        <button type="button" className="btn" onClick={onDone}>
          {t("elementPanel.close")}
        </button>
      </div>
    );
  const base = baseFields(p.meta, p.locks, p.s.def);
  const isHere = (v: string) => v !== "" && same(v, p.phase);
  const data = [
    ...p.s.fields.filter((f) => isHere(f.from) || isHere(lockedFrom(d, f.until))).map((f) => f.name),
    ...base
      .filter((b) => isHere(requiredFrom(d, b.key)) || isHere(lockedFrom(d, p.s.locks[b.key] ?? "")))
      .map((b) => b.name),
  ];
  const links = p.s.links.filter(
    (l) => (l.from === p.typeKey && isHere(linkFrom(l))) || (l.to === p.typeKey && isHere(linkTo(l))),
  );
  const rules = rulesIn(d, p.phase).length;
  const run = () => {
    p.edit((s) => drop(s, p.base, p.typeKey, p.phase, dest));
    p.pick(dest);
    onDone();
  };
  return (
    <div className="my-2 flex flex-col gap-2 bg-side p-3" role="group" aria-label={t("elementPanel.removePhase")}>
      <p className="m-0 font-semibold">{t("elementPanel.removeAsk", { phase: p.phase })}</p>
      {prev && next && <p className="m-0">{t("elementPanel.removeJoins", { a: prev.name, b: next.name })}</p>}
      {data.length > 0 && <p className="m-0">{t("elementPanel.removeData", { list: listed(data) })}</p>}
      {links.map((l) => (
        <p key={l.key} className="m-0">
          {t("elementPanel.removeLink", { link: linkSentence(p, l) })}
        </p>
      ))}
      {rules > 0 && <p className="m-0">{t("elementPanel.removeRules", { count: rules })}</p>}
      <Options
        ask={t("elementPanel.removeWhere")}
        options={[prev, next]
          .filter((x) => x !== undefined)
          .map((x) => ({ id: x.name, name: quoted(x.name), on: dest === x.name, pick: () => setDest(x.name) }))}
      />
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary" onClick={run}>
          {t("elementPanel.removePhase")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("elementPanel.keep")}
        </button>
      </div>
    </div>
  );
}
