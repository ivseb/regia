// Scheda «Legami»: che cosa succede tra questo elemento e gli altri, in una frase per ogni legame, e gli
// altri processi che si aprono dalle sue fasi.
import { useState } from "react";
import type { Rule } from "../../api";
import type { LinkState } from "../../api/elementPanelApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { splitOn } from "../processEditor/model";
import { actionPhrase } from "../processEditor/rulePhrases";
import { capital, linkSentence, quoted, type Panel } from "./context";
import { linkFrom, linkTo, mainPath, same } from "./model";
import { Options, TextButton, Value } from "./parts";

/** Azioni che aprono un altro processo o un altro elemento. */
const OPENS = ["open_review", "apply_baseline", "create_linked", "create_epic", "register_in_portfolio"];

export const linksOf = (p: Pick<Panel, "s" | "typeKey">) =>
  p.s.links.filter((l) => l.from === p.typeKey || l.to === p.typeKey);
export function opened(p: Pick<Panel, "s" | "meta">): { rule: Rule; phase: string; action: Rule["actions"][number] }[] {
  const on = (kind: string) => OPENS.includes(kind) && !p.meta.actions.find((a) => a.kind === kind)?.off;
  return (p.s.def.rules ?? []).flatMap((rule) => {
    const [ev, phase] = splitOn(rule.on);
    if (ev !== "enter") return [];
    return rule.actions.filter((a) => on(a.kind)).map((action) => ({ rule, phase, action }));
  });
}

export function LinksTab({ p, phasesOf }: { p: Panel; phasesOf: (typeKey: string) => string[] }) {
  const t = useT();
  const [open, setOpen] = useState("");
  const mine = linksOf(p);
  const others = [...new Set(mine.map((l) => (l.from === p.typeKey ? l.to : l.from)))];
  const more = opened(p);
  const phases = (k: string) => (k === p.typeKey ? mainPath(p.s.def).map((x) => x.name) : phasesOf(k));
  const set = (l: LinkState, fn: (x: LinkState) => void) =>
    p.edit((s) => {
      const x = s.links.find((y) => y.key === l.key);
      if (x) fn(x);
    });
  return (
    <div className="flex flex-col gap-6">
      {others.map((k) => (
        <section key={k}>
          <div className="flex flex-wrap items-center gap-x-5">
            <h2 className="m-0 flex-[1_1_240px] text-[17px] font-bold">
              {t("elementPanel.withType", { name: p.typeName(k) })}
            </h2>
            <TextButton onClick={() => p.goType(k)}>{t("elementPanel.openType", { name: p.typeName(k) })} →</TextButton>
          </div>
          {mine
            .filter((l) => l.from === k || l.to === k)
            .map((l) => {
              const can = p.canLinks && !l.fixed;
              const side = open === `${l.key}:from` ? "from" : open === `${l.key}:to` ? "to" : "";
              const toggle = (x: "from" | "to") => setOpen(open === `${l.key}:${x}` ? "" : `${l.key}:${x}`);
              const type = side === "to" ? l.to : l.from;
              const now = side === "to" ? linkTo(l) : linkFrom(l);
              const word = (x: "start" | "middle") =>
                t(`elementPanel.link.${l.kind}.${x}` as Key, { from: p.the(l.from), to: p.the(l.to) });
              return (
                <div key={l.key} className="flex gap-3 border-t border-hair py-1" data-testid="legame">
                  <label className="flex min-h-11 min-w-8 flex-none cursor-pointer items-center self-start">
                    <input
                      type="checkbox"
                      className="size-4 accent-[var(--accent)]"
                      checked={l.enabled}
                      disabled={!can}
                      aria-label={linkSentence(p, l)}
                      onChange={() => set(l, (x) => (x.enabled = !x.enabled))}
                    />
                  </label>
                  <div className="min-w-0 flex-1">
                    <div
                      className={`flex flex-wrap items-center gap-x-1.5 text-[15px] ${l.enabled ? "" : "text-muted"}`}
                    >
                      <span>{capital(word("start"))}</span>
                      <Value open={side === "from"} readOnly={!can} onClick={() => toggle("from")}>
                        {quoted(linkFrom(l))}
                      </Value>
                      <span>{word("middle")}</span>
                      <Value open={side === "to"} readOnly={!can || l.kind === "create"} onClick={() => toggle("to")}>
                        {quoted(linkTo(l))}
                      </Value>
                      <span className="text-[13px] text-muted">
                        {l.fixed ? t("elementPanel.always") : l.enabled ? "" : t("elementPanel.off")}
                      </span>
                    </div>
                    {side && (
                      <Options
                        ask={capital(t("elementPanel.whichPhase", { name: p.the(type) }))}
                        options={phases(type).map((x) => ({
                          id: x,
                          name: quoted(x),
                          on: same(now, x),
                          pick: () =>
                            set(l, (y) => {
                              if (side === "to") y.to_phase = same(x, y.to_default) ? "" : x;
                              else y.from_phase = same(x, y.from_default) ? "" : x;
                            }),
                        }))}
                      />
                    )}
                  </div>
                </div>
              );
            })}
        </section>
      ))}
      {more.length > 0 && (
        <section>
          <h2 className="m-0 pb-1 text-[17px] font-bold">{t("elementPanel.otherProcesses")}</h2>
          {more.map(({ rule, phase, action }, i) => (
            <div
              key={`${rule.key}-${i}`}
              className="flex min-h-11 flex-wrap items-center gap-x-2 border-t border-hair text-[15px]"
            >
              <span>{t("elementPanel.opensAt", { what: capital(actionPhrase(t, action, p.refs, p.names)) })}</span>
              <TextButton
                strong
                onClick={() => {
                  p.goTab("path");
                  p.pick(phase);
                }}
              >
                {quoted(phase)}
              </TextButton>
            </div>
          ))}
        </section>
      )}
    </div>
  );
}
