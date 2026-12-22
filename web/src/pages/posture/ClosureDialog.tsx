// La conferma di una seconda persona: qualcuno ha detto che un problema non conta, qui un altro è d'accordo o no.
import { useState } from "react";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { JUSTIFICATION } from "../vulnerabilities/parts";
import { postureApi, type Closure } from "./model";
import type { Decisions } from "./useDecisions";
import { Option } from "./WaiverDialog";

export function ClosureDialog({ c, d, onClose }: { c: Closure; d: Decisions; onClose: () => void }) {
  const t = useT();
  const [choice, setChoice] = useState<"" | "yes" | "no">("");
  const [note, setNote] = useState("");
  const accept = choice === "yes";
  return (
    <Dialog wide title={t("posture.k.title", { name: c.author || t("posture.k.someone") })} onClose={onClose}>
      <p className="m-0">
        {t(`posture.w.severity.${c.worst}` as Key)} {c.exploited && <strong>{t("posture.w.exploited")}</strong>}{" "}
        {t("posture.k.where", { apps: c.applications.map((a) => a.title).join(", ") })}
      </p>
      <div className="flex flex-col gap-1.5 border-l-2 border-hair pl-3">
        <span>{t(`posture.k.said.${c.kind}`)}</span>
        {c.justification && <span>{JUSTIFICATION[c.justification] ?? c.justification}</span>}
        {c.note && <span className="font-semibold [overflow-wrap:anywhere]">«{c.note}»</span>}
        <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
          {c.package ? t("posture.i.problem", { cve: c.problem, package: c.package }) : c.problem}
          {c.summary && `: ${c.summary}`}
        </span>
      </div>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!choice || (!accept && !note.trim())) return;
          d.act(
            c.id,
            t(accept ? "posture.k.markYes" : "posture.k.markNo"),
            () => postureApi.confirmClosure(c.kind, c.id, accept, note.trim()),
            t(accept ? "posture.k.toastYes" : "posture.k.toastNo"),
          );
          onClose();
        }}
      >
        <fieldset className="m-0 grid grid-cols-1 gap-3 border-0 p-0 md:grid-cols-2">
          <legend className="label mb-1.5 p-0">{t("posture.w.legend")}</legend>
          <Option name="closure" checked={accept} onPick={() => setChoice("yes")} title={t("posture.k.yes")}>
            {t("posture.k.yesText")}
          </Option>
          <Option name="closure" checked={choice === "no"} onPick={() => setChoice("no")} title={t("posture.k.no")}>
            {t("posture.k.noText")}
          </Option>
        </fieldset>
        {choice === "no" && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("posture.k.why")}</span>
            <textarea
              className="field"
              rows={2}
              required
              maxLength={1500}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
        )}
        {c.by_admin && <p className="m-0 text-[13px] text-muted">{t("posture.k.byAdmin")}</p>}
        <button type="submit" className="btn btn-primary self-start" disabled={!choice || (!accept && !note.trim())}>
          {t(choice === "yes" ? "posture.k.goYes" : choice === "no" ? "posture.k.goNo" : "posture.w.goNone")}
        </button>
      </form>
    </Dialog>
  );
}
