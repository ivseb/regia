// Che cosa si può fare adesso di una richiesta: chi ne risponde la prende in carico, dice che è in uso o chiede tempo; chi
// l'ha fatta risponde, sollecita o la ritira. Si vede solo il passo che tocca a chi guarda.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { actionsApi, type Action, type Step } from "../../api/actionsApi";
import { isFix, targetOf } from "../../lib/actions";
import { addDays, askState, postureApi, responsible } from "../posture/model";
import type { Decisions } from "../posture/useDecisions";

type Form = "" | "time" | "refuse" | "withdraw";
type Common = { a: Action; d: Decisions };

export function AskSteps({ a, d, secures, admin }: Common & { secures: boolean; admin: boolean }) {
  const t = useT();
  if (a.state === "closed") return null;
  const owner = a.waits === "owner";
  return (
    <>
      {owner && a.owns && <OwnerSteps a={a} d={d} />}
      {secures && !(owner && a.owns) && <SecuritySteps a={a} d={d} />}
      {owner && !a.owns && admin && (
        <details>
          <summary className="cursor-pointer text-[13px] text-muted">
            {t("actions.b.instead", { name: responsible(a.application) || t("actions.n.team") })}
          </summary>
          <div className="pt-2">
            <OwnerSteps a={a} d={d} />
          </div>
        </details>
      )}
    </>
  );
}

function OwnerSteps({ a, d }: Common) {
  const t = useT();
  const [form, setForm] = useState<Form>("");
  const step = (s: Step, label: string, note = "", until = "") =>
    d.act(a.id, label, () => actionsApi.step(a.id, s, note, until));
  if (!isFix(a))
    return (
      <Answer
        label={t("posture.m.answer")}
        go={t("posture.m.answerGo")}
        onSend={(text) => d.act(a.id, t("actions.b.answered"), () => postureApi.answer(a.id, text))}
      />
    );
  if (form === "time")
    return (
      <Answer
        label={t("actions.f.why")}
        go={t("actions.f.askTime")}
        after={a.due}
        onSend={(text, until) => step("time", t("actions.b.timeAsked"), text, until)}
        onBack={() => setForm("")}
      />
    );
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap gap-2">
        {a.state === "sent" ? (
          <button type="button" className="btn btn-primary" onClick={() => step("take", t("actions.b.taken"))}>
            {t("actions.b.take")}
          </button>
        ) : (
          <button type="button" className="btn btn-primary" onClick={() => step("done", t("actions.b.doneNow"))}>
            {t(a.kind === "control" ? "actions.b.doneControl" : "actions.b.done")}
          </button>
        )}
        <button type="button" className="btn" onClick={() => setForm("time")}>
          {t("actions.b.time")}
        </button>
      </div>
      {a.state !== "sent" && (
        <span className="text-[12.5px] text-muted">
          {t(a.kind === "control" ? "actions.b.doneControlHint" : "actions.b.doneHint")}
        </span>
      )}
    </div>
  );
}

function SecuritySteps({ a, d }: Common) {
  const t = useT();
  const [form, setForm] = useState<Form>("");
  const step = (s: Step, label: string, note = "") => d.act(a.id, label, () => actionsApi.step(a.id, s, note));
  if (form === "refuse" || form === "withdraw")
    return (
      <Answer
        label={t("actions.f.why")}
        go={t(form === "refuse" ? "actions.b.refuse" : "actions.b.withdraw")}
        optional={form === "withdraw"}
        onSend={(text) => step(form, t(form === "refuse" ? "actions.b.refused" : "actions.b.withdrawn"), text)}
        onBack={() => setForm("")}
      />
    );
  const again = () => d.ask(a.kind, targetOf(a), responsible(a.application));
  return (
    <div className="flex flex-wrap items-center gap-2">
      {a.state === "time" && (
        <>
          <button type="button" className="btn btn-primary" onClick={() => step("grant", t("actions.b.granted"))}>
            {t("actions.b.grant")}
          </button>
          <button type="button" className="btn" onClick={() => setForm("refuse")}>
            {t("actions.b.refuse")}
          </button>
        </>
      )}
      {a.state === "answered" && (
        <>
          <button type="button" className="btn btn-primary" onClick={() => step("seen", t("actions.b.seenNow"))}>
            {t("actions.b.seen")}
          </button>
          <button type="button" className="btn" onClick={again}>
            {t("actions.b.again")}
          </button>
        </>
      )}
      {a.state === "unconfirmed" && (
        <Link to="/settings/links" search={{ app: a.application.id }} className="btn btn-primary no-underline">
          {t("actions.b.links")}
        </Link>
      )}
      {a.waits === "owner" && askState(a) === "again" && (
        <button type="button" className="btn" onClick={again}>
          {t("posture.a.remind")}
        </button>
      )}
      {a.state !== "answered" && a.state !== "time" && (
        <button type="button" className="touch-44 text-[13px] text-muted underline" onClick={() => setForm("withdraw")}>
          {t("actions.b.withdraw")}
        </button>
      )}
    </div>
  );
}

/** Due parole e, per chiedere tempo, una data (dopo quella che c'è già). */
function Answer({
  label,
  go,
  after,
  optional,
  onSend,
  onBack,
}: {
  label: string;
  go: string;
  after?: string;
  optional?: boolean;
  onSend: (text: string, until: string) => void;
  onBack?: () => void;
}) {
  const t = useT();
  const [today] = useState(() => new Date().toISOString().slice(0, 10));
  const first = addDays(after && after > today ? after : today, 1);
  const [text, setText] = useState("");
  const [until, setUntil] = useState("");
  const dated = after !== undefined;
  const ready = (optional || !!text.trim()) && (!dated || until >= first);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready) onSend(text.trim(), until);
  };
  return (
    <form className="flex flex-col items-start gap-2" onSubmit={submit}>
      {dated && (
        <label className="flex flex-col gap-1">
          <span className="text-[12.5px] text-muted">{t("actions.f.until")}</span>
          <input
            type="date"
            className="field"
            min={first}
            required
            value={until}
            onChange={(e) => setUntil(e.target.value)}
          />
        </label>
      )}
      <label className="flex w-full min-w-0 flex-col gap-1">
        <span className="text-[12.5px] text-muted">
          {label} {optional && t("actions.f.optional")}
        </span>
        <textarea className="field" rows={2} maxLength={2000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary" disabled={!ready}>
          {go}
        </button>
        {onBack && (
          <button type="button" className="btn btn-quiet" onClick={onBack}>
            {t("actions.f.back")}
          </button>
        )}
      </div>
    </form>
  );
}
