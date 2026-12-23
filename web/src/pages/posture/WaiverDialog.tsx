// La scheda per decidere: che cosa succede, dove, chi chiede e perché, due scelte con le loro conseguenze. I codici
// stanno chiusi in fondo. Chi non deve decidere la legge e basta.
import { useState, type FormEvent, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Dialog } from "../../components/work-ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { daysUntil } from "../../lib/posture";
import { giorno } from "../devsecops/parts";
import { AskNote } from "./items";
import { whoAnswers, type Decisions } from "./useDecisions";
import type { Waiver } from "./model";

const REASONS = ["protected", "service", "noFix", "other"] as const;
type Reason = (typeof REASONS)[number];
type Choice = "" | "accept" | "reject";

export function Option({
  name,
  checked,
  onPick,
  title,
  children,
}: {
  name: string;
  checked: boolean;
  onPick: () => void;
  title: string;
  children: ReactNode;
}) {
  return (
    <label
      className={`flex min-w-0 cursor-pointer flex-col gap-1 border p-3 ${checked ? "border-accent bg-sel" : "border-hair hover:border-rule"}`}
    >
      <span className="flex items-center gap-2 font-semibold">
        <input type="radio" name={name} checked={checked} onChange={onPick} />
        {title}
      </span>
      <span className="text-[13px] text-muted">{children}</span>
    </label>
  );
}

/** Che cosa è il problema e quanto pesa, senza codici. */
export function RiskFacts({ w }: { w: Waiver }) {
  const t = useT();
  return (
    <p className="m-0">
      {t(`posture.w.severity.${w.worst}` as Key)} {w.exploited && <strong>{t("posture.w.exploited")}</strong>}{" "}
      {t(w.application.exposed ? "posture.w.exposed" : "posture.w.notExposed")}{" "}
      {w.lost_protection && <strong>{t("posture.i.lost", { name: w.lost_protection })}</strong>}{" "}
      {w.newly_exploited && <strong>{t("posture.i.newlyExploited")}</strong>}
    </p>
  );
}

export function TechDetails({ w }: { w: Waiver }) {
  const t = useT();
  return (
    <details className="border-t border-hair pt-2">
      <summary className="cursor-pointer text-[13px] text-muted">{t("posture.w.tech")}</summary>
      <div className="flex flex-col gap-1 pt-2 text-[13px] [overflow-wrap:anywhere]">
        <span>{t("posture.w.key", { key: w.key })}</span>
        <span>{t("posture.w.cves", { list: w.cves.join(", ") })}</span>
        {w.packages.length > 0 && <span>{t("posture.w.packages", { list: w.packages.join(", ") })}</span>}
        <Link to="/devsecops/vulnerabilities" search={{ view: "exceptions" }}>
          {t("posture.w.openAll")}
        </Link>
      </div>
    </details>
  );
}

function Request({ w }: { w: Waiver }) {
  const t = useT();
  const p = { name: w.requested_by, date: giorno(w.until), days: t("posture.w.days", { count: w.asked_days }) };
  return (
    <div className="flex flex-col gap-1.5 border-l-2 border-hair pl-3">
      <span>{t(w.requested_by ? "posture.w.asks" : "posture.w.asksAnon", p)}</span>
      <span className="font-semibold [overflow-wrap:anywhere]">«{w.reason}»</span>
      <span>{w.compensating ? t("posture.w.meanwhile", { text: w.compensating }) : t("posture.w.noMeanwhile")}</span>
      <span className="text-[13px] text-muted">
        {t("posture.w.max", { days: t("posture.w.days", { count: w.max_days }) })}{" "}
        {w.renewals === 1
          ? t("posture.w.renewalOnce")
          : w.renewals > 1 && t("posture.w.renewal", { count: w.renewals })}
      </span>
      {w.ask && (
        <span className="text-[13px]">
          {w.ask.message ? t("posture.w.asked", { text: w.ask.message }) : t("posture.w.askedPlain")}{" "}
          <AskNote ask={w.ask} />
        </span>
      )}
    </div>
  );
}

/** La domanda a chi ha chiesto di aspettare: la decisione resta aperta. */
function AskForm({ onSend, onBack }: { onSend: (text: string) => void; onBack: () => void }) {
  const t = useT();
  const [text, setText] = useState("");
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (text.trim()) onSend(text.trim());
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("posture.w.askLabel")}</span>
        <textarea
          className="field"
          rows={3}
          maxLength={2000}
          autoFocus
          value={text}
          placeholder={t("posture.w.askHint")}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary" disabled={!text.trim()}>
          {t("posture.w.askGo")}
        </button>
        <button type="button" className="btn btn-quiet" onClick={onBack}>
          {t("posture.w.askBack")}
        </button>
      </div>
    </form>
  );
}

function AcceptFields({
  w,
  until,
  setUntil,
  reason,
  setReason,
  other,
  setOther,
}: {
  w: Waiver;
  until: string;
  setUntil: (v: string) => void;
  reason: Reason | "";
  setReason: (v: Reason | "") => void;
  other: string;
  setOther: (v: string) => void;
}) {
  const t = useT();
  const [tomorrow] = useState(() => new Date(Date.now() + 86_400_000).toISOString().slice(0, 10));
  return (
    <div className="flex flex-wrap gap-3">
      <label className="flex min-w-0 flex-1 basis-52 flex-col gap-1">
        <span className="label">{t("posture.w.why")}</span>
        <Select className="field" value={reason} onChange={(e) => setReason(e.target.value as Reason | "")}>
          <option value="">{t("posture.w.choose")}</option>
          {REASONS.map((r) => (
            <option key={r} value={r}>
              {t(`posture.w.r.${r}`)}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("posture.w.until")}</span>
        <input
          type="date"
          className="field"
          value={until}
          min={tomorrow}
          max={w.until}
          title={t("posture.w.untilHint")}
          onChange={(e) => setUntil(e.target.value)}
        />
      </label>
      {reason === "other" && (
        <label className="flex basis-full flex-col gap-1">
          <span className="label">{t("posture.w.other")}</span>
          <input className="field" maxLength={300} value={other} onChange={(e) => setOther(e.target.value)} />
        </label>
      )}
    </div>
  );
}

function Decide({ w, d, onClose, onAsk }: { w: Waiver; d: Decisions; onClose: () => void; onAsk: () => void }) {
  const t = useT();
  const [choice, setChoice] = useState<Choice>("");
  const [reason, setReason] = useState<Reason | "">("");
  const [other, setOther] = useState("");
  const [note, setNote] = useState("");
  const [until, setUntil] = useState(w.until);
  const left = daysUntil(until);
  const dateOk = !!until && left > 0 && until <= w.until;
  const ready =
    choice === "reject" || (choice === "accept" && dateOk && !!reason && (reason !== "other" || !!other.trim()));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!ready) return;
    d.decide(
      w,
      choice === "accept"
        ? { accept: true, until, reason: reason === "other" ? other.trim() : t(`posture.w.r.${reason as Reason}`) }
        : { accept: false, reason: note.trim() || t("posture.w.noteDefault") },
    );
    onClose();
  };
  return (
    <form className="flex flex-col gap-3" onSubmit={submit}>
      <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
        <legend className="mb-2 p-0 font-semibold">{t("posture.w.legend")}</legend>
        <div className="grid gap-2 md:grid-cols-2">
          <Option
            name="decision"
            checked={choice === "accept"}
            onPick={() => setChoice("accept")}
            title={t("posture.w.accept", { date: giorno(dateOk ? until : w.until) })}
          >
            {t("posture.w.acceptText", {
              days: t("posture.w.days", { count: dateOk ? left : daysUntil(w.until) }),
            })}
          </Option>
          <Option
            name="decision"
            checked={choice === "reject"}
            onPick={() => setChoice("reject")}
            title={t("posture.w.reject")}
          >
            {t("posture.w.rejectText")}
          </Option>
        </div>
      </fieldset>
      {choice === "accept" && <AcceptFields {...{ w, until, setUntil, reason, setReason, other, setOther }} />}
      {choice === "accept" && w.then.length > 0 && (
        <p className="m-0 text-[13px]">{t("posture.w.then", { names: w.then.join(", ") })}</p>
      )}
      {choice === "reject" && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("posture.w.note")}</span>
          <input className="field" maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
      )}
      {w.by_admin && (
        <p className="m-0 text-[13px] text-flag">{t("posture.w.byAdmin", { names: w.waiting.join(", ") })}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary" disabled={!ready}>
          {t(
            choice === "accept"
              ? "posture.w.goAccept"
              : choice === "reject"
                ? "posture.w.goReject"
                : "posture.w.goNone",
          )}
        </button>
        <button type="button" className="btn btn-quiet" onClick={onAsk}>
          {t("posture.w.ask")}
        </button>
      </div>
    </form>
  );
}

export function WaiverDialog({ w, d, onClose }: { w: Waiver; d: Decisions; onClose: () => void }) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  return (
    <Dialog wide title={t("posture.w.title", { app: w.application.title })} onClose={onClose}>
      <RiskFacts w={w} />
      <Request w={w} />
      {asking ? (
        <AskForm
          onBack={() => setAsking(false)}
          onSend={(text) => {
            d.ask("waiver", w.id, whoAnswers(w), text);
            onClose();
          }}
        />
      ) : w.can_decide ? (
        <Decide w={w} d={d} onClose={onClose} onAsk={() => setAsking(true)} />
      ) : (
        w.waiting.length > 0 && <p className="m-0">{t("posture.i.waits", { names: w.waiting.join(", ") })}</p>
      )}
      <TechDetails w={w} />
    </Dialog>
  );
}
