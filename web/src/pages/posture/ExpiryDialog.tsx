// Un rischio accettato che sta per scadere: rinnovarlo (risponde un'altra persona), chiuderlo adesso o lasciarlo scadere.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { addDays } from "../../lib/posture";
import { giorno } from "../devsecops/parts";
import { expiryNote } from "./items";
import { Option, RiskFacts, TechDetails } from "./WaiverDialog";
import { postureApi, type Waiver } from "./model";
import type { Decisions } from "./useDecisions";

type Choice = "" | "renew" | "close" | "wait";

export function ExpiryDialog({ w, d, onClose }: { w: Waiver; d: Decisions; onClose: () => void }) {
  const t = useT();
  const [choice, setChoice] = useState<Choice>("");
  const [text, setText] = useState("");
  const [today] = useState(() => new Date().toISOString().slice(0, 10));
  const max = addDays(today, w.max_days);
  // Si propone la stessa durata della volta prima, nei limiti della regola.
  const [until, setUntil] = useState(() => {
    const same = addDays(w.until > today ? w.until : today, Math.max(1, w.asked_days));
    return same > max ? max : same;
  });
  const renewable = w.can_renew && !w.plan;
  const ready =
    choice === "wait" ||
    (!!text.trim() && (choice === "close" || (choice === "renew" && until > today && until <= max)));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!ready) return;
    if (choice === "renew")
      d.act(w.id, t("posture.d.renewed"), () => postureApi.renew(w.id, text.trim(), until, w.compensating));
    if (choice === "close") d.act(w.id, t("posture.d.closed"), () => postureApi.revoke(w.id, text.trim()));
    onClose();
  };
  return (
    <Dialog wide title={t("posture.r.title", { app: w.application.title, date: giorno(w.until) })} onClose={onClose}>
      <RiskFacts w={w} />
      <p className="m-0 [overflow-wrap:anywhere]">{t("posture.r.was", { reason: w.reason })}</p>
      {expiryNote(w) && <p className="m-0 text-muted">{expiryNote(w)}</p>}
      {w.plan && w.can_renew && (
        <p className="m-0">
          <Link to="/devsecops/vulnerabilities" search={{ view: "exceptions" }}>
            {t("posture.r.plan")}
          </Link>
        </p>
      )}
      <form className="flex flex-col gap-3" onSubmit={submit}>
        <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
          <legend className="mb-2 p-0 font-semibold">{t("posture.w.legend")}</legend>
          {renewable && (
            <Option
              name="expiry"
              checked={choice === "renew"}
              onPick={() => setChoice("renew")}
              title={t("posture.r.renew", { date: giorno(until || w.until) })}
            >
              {t("posture.r.renewText")}
            </Option>
          )}
          {w.can_revoke && (
            <Option
              name="expiry"
              checked={choice === "close"}
              onPick={() => setChoice("close")}
              title={t("posture.r.close")}
            >
              {t("posture.r.closeText")}
            </Option>
          )}
          <Option
            name="expiry"
            checked={choice === "wait"}
            onPick={() => setChoice("wait")}
            title={t("posture.r.wait")}
          >
            {t("posture.r.waitText", { date: giorno(w.until) })}
          </Option>
        </fieldset>
        {(choice === "renew" || choice === "close") && (
          <div className="flex flex-wrap gap-3">
            <label className="flex min-w-0 flex-1 basis-52 flex-col gap-1">
              <span className="label">{t(choice === "renew" ? "posture.r.why" : "posture.r.closeWhy")}</span>
              <input className="field" maxLength={500} value={text} onChange={(e) => setText(e.target.value)} />
            </label>
            {choice === "renew" && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("posture.w.until")}</span>
                <input
                  type="date"
                  className="field"
                  value={until}
                  min={addDays(today, 1)}
                  max={max}
                  onChange={(e) => setUntil(e.target.value)}
                />
              </label>
            )}
          </div>
        )}
        <button type="submit" className="btn btn-primary self-start" disabled={!ready}>
          {t(
            choice === "renew"
              ? "posture.r.goRenew"
              : choice === "close"
                ? "posture.r.goClose"
                : choice === "wait"
                  ? "posture.r.goWait"
                  : "posture.w.goNone",
          )}
        </button>
      </form>
      <TechDetails w={w} />
    </Dialog>
  );
}
