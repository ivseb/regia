// «Che cosa puoi fare»: le tre risposte a un problema grave, ognuna con ciò che succede dopo e dove la si ritrova. Si
// vedono solo quelle che chi guarda può dare davvero.
import { useState, type FormEvent } from "react";
import { Select } from "../../components/select";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { actionsApi } from "../../api/actionsApi";
import type { FleetApp } from "../../api/fleetApi";
import { postureApi } from "../../api/postureApi";
import { addDays, askState, responsible } from "../../lib/posture";
import { giorno } from "../devsecops/parts";
import { fixText } from "../fleet/words";
import type { Decisions } from "../posture/useDecisions";
import { Option } from "../posture/WaiverDialog";
import { JUSTIFICATION } from "../vulnerabilities/parts";

export type Choice = "ask" | "accept" | "not_ours";

/** Le scelte di chi guarda, nell'ordine in cui conviene pensarci. */
export function choicesFor(a: FleetApp, secures: boolean, acts: boolean): Choice[] {
  return [
    ...(secures && responsible(a.application) && askState(a.ask) !== "wait" ? (["ask"] as const) : []),
    ...(acts ? (["accept"] as const) : []),
    ...(secures || (acts && a.application.yours) ? (["not_ours"] as const) : []),
  ];
}

type Props = { a: FleetApp; choices: Choice[]; d: Decisions; onClose: () => void };

export function WhatToDo({ a, choices, d, onClose }: Props) {
  const t = useT();
  const [today] = useState(() => new Date().toISOString().slice(0, 10));
  const [choice, setChoice] = useState<Choice>(choices[0]);
  const [which, setWhich] = useState(0);
  const [text, setText] = useState("");
  const [why, setWhy] = useState("");
  const [until, setUntil] = useState(addDays(today, 30));
  const who = responsible(a.application);
  const fix = a.fixes[which] ?? a.fixes[0];
  const ready = choice === "ask" || (!!text.trim() && until > today && (choice === "accept" || !!why));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!ready) return;
    if (choice === "ask")
      d.act(
        a.application.id,
        t("posture.d.askedNow", { name: who }),
        () => postureApi.ask("reach", a.application.id, text.trim()),
        t("actions.d.sentAsk"),
      );
    else
      d.act(
        a.application.id,
        t("actions.d.saved"),
        () =>
          actionsApi.setAside({
            application: a.application.id,
            package: fix.package,
            problem: fix.problem,
            choice,
            reason: text.trim(),
            justification: choice === "not_ours" ? why : undefined,
            until,
          }),
        t("actions.d.sentOther"),
      );
    onClose();
  };
  return (
    <Dialog wide title={t("actions.d.title", { name: a.application.title })} onClose={onClose}>
      <form className="flex flex-col gap-4" onSubmit={submit}>
        <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
          <legend className="sr-only">{t("actions.d.choose")}</legend>
          {choices.map((c) => (
            <Option key={c} name="what" checked={choice === c} onPick={() => setChoice(c)} title={t(`actions.d.${c}`)}>
              {c === "ask"
                ? a.due_at
                  ? t(a.when === "late" ? "actions.d.askWhyPast" : "actions.d.askWhyDue", {
                      name: who,
                      date: giorno(a.due_at),
                      count: a.fixes.length,
                    })
                  : t("actions.d.askWhy", { name: who, count: a.fixes.length })
                : t(`actions.d.${c}Why`)}
            </Option>
          ))}
        </fieldset>
        {choice !== "ask" && a.fixes.length > 1 && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("actions.d.which")}</span>
            <Select className="field" value={String(which)} onChange={(e) => setWhich(Number(e.target.value))}>
              {a.fixes.map((f, i) => (
                <option key={f.package + f.problem} value={String(i)}>
                  {fixText(f)}
                </option>
              ))}
            </Select>
          </label>
        )}
        {choice === "not_ours" && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("actions.d.because")}</span>
            <Select className="field" value={why} onChange={(e) => setWhy(e.target.value)}>
              <option value="">{t("posture.f.choose")}</option>
              {Object.entries(JUSTIFICATION).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">
            {t(choice === "ask" ? "actions.d.message" : "actions.d.reason")}{" "}
            {choice === "ask" && t("actions.f.optional")}
          </span>
          <textarea
            className="field"
            rows={2}
            maxLength={2000}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        </label>
        {choice !== "ask" && (
          <label className="flex flex-col gap-1 sm:max-w-[14rem]">
            <span className="label">{t("actions.d.until")}</span>
            <input
              type="date"
              className="field"
              min={addDays(today, 1)}
              required
              value={until}
              onChange={(e) => setUntil(e.target.value)}
            />
          </label>
        )}
        <div className="flex flex-col gap-1 border-l-2 border-hair pl-3">
          <b>{t("actions.d.then")}</b>
          <ol className="m-0 list-decimal pl-5">
            {[1, 2, 3].map((n) => (
              <li key={n}>{t(`actions.d.${choice}${n}` as Key)}</li>
            ))}
          </ol>
          <span className="text-[13px] text-muted">{t("actions.d.follow")}</span>
        </div>
        <div className="flex flex-wrap gap-2">
          <button type="submit" className="btn btn-primary" disabled={!ready}>
            {t(choice === "ask" ? "actions.d.go" : choice === "accept" ? "actions.d.goAccept" : "actions.d.goNot")}
          </button>
          <button type="button" className="btn btn-quiet" onClick={onClose}>
            {t("actions.f.back")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
