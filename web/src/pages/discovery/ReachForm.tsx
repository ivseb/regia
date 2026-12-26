import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { useR, useReachPreview } from "./reach";
import { ReachMap } from "./ReachMap";
import { SaveError } from "./SaveError";

const MAX_STARTS = 5;

/** Che cosa cambia e da dove parte: la strada si vede subito, prima di mandare qualcosa al servizio AI. */
export function ReachForm({
  d,
  question,
  starts = [],
  names,
  close,
}: {
  d: Desk;
  question: string;
  starts?: string[];
  names?: Record<string, string>;
  close: (sent: boolean) => void;
}) {
  const t = useR();
  const tr = useN();
  const save = useSaveEntry(d);
  const [v, set] = useState({ question: question.slice(0, 1000), start: starts });
  const preview = useReachPreview(d, v.start);
  const found = v.start.length ? preview.data : undefined;
  const code = found?.apps.filter((a) => a.code).length ?? 0;
  return (
    <form
      className="ds-inset ds-stack"
      data-testid="discovery-reach-form"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          {
            action: "lookup",
            consent: true,
            lookup: { kind: "reach", question: v.question.trim(), start: v.start },
          },
          { onSuccess: () => close(true) },
        );
      }}
    >
      <label>
        {t("what")}
        <textarea
          className="field"
          rows={3}
          autoFocus
          maxLength={1000}
          value={v.question}
          onChange={(ev) => set({ ...v, question: ev.target.value })}
        />
        <small>{t("whatHint")}</small>
      </label>
      <label>
        {t("from")}
        <EntitySelect
          kind="application"
          multiple
          hints={names}
          value={v.start}
          onChange={(start) => set({ ...v, start: start.slice(0, MAX_STARTS) })}
        />
        <small>{t("fromHint")}</small>
      </label>
      <ErrorNote error={v.start.length ? preview.error : null} />
      {found && (
        <div className="ds-stack" aria-live="polite">
          <p>
            {t("preview", { count: found.apps.length, code })} {!code && t("noCode")}{" "}
            {found.apps.length === v.start.length && t("alone")}{" "}
            {!!found.hidden && t("hidden", { count: found.hidden })} {found.more && t("more")}
          </p>
          <ReachMap apps={found.apps} />
        </div>
      )}
      <small>{t("consent")}</small>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !v.question.trim() || !code || preview.isFetching}>
          <AiMark /> {t("go")}
        </button>
        <button type="button" className="btn" onClick={() => close(false)}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}
