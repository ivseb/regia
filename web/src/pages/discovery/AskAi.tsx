import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import { useA, useAiConsent } from "./assistant";
import type { Desk } from "./model";
import { useN } from "./notebook";

/** Un comando che manda testi al servizio AI: la prima volta dice che cosa succede e chiede se va bene. */
export function AskAi({
  d,
  label,
  working,
  disabled,
  primary,
  run,
}: {
  d: Desk;
  label: string;
  /** Che cosa sta facendo, mentre lavora. */
  working?: string;
  disabled?: boolean;
  primary?: boolean;
  run: () => void;
}) {
  const t = useA();
  const tr = useN();
  const consent = useAiConsent(d);
  const [asking, ask] = useState(false);
  if (working)
    return (
      <p role="status">
        <AiMark busy /> {working}
      </p>
    );
  if (asking)
    return (
      <div className="ds-inset ds-stack" role="group" aria-label={label}>
        <p>{t("consent")}</p>
        <div className="ds-flex">
          <button
            type="button"
            className="btn btn-primary"
            disabled={disabled}
            onClick={() => {
              consent.give();
              ask(false);
              run();
            }}
          >
            {t("consent.go")}
          </button>
          <button type="button" className="btn" onClick={() => ask(false)}>
            {tr("cancel")}
          </button>
        </div>
      </div>
    );
  return (
    <button
      type="button"
      className={primary ? "btn btn-primary ds-fit" : "btn ds-fit"}
      disabled={disabled}
      onClick={() => (consent.given ? run() : ask(true))}
    >
      <AiMark /> {label}
    </button>
  );
}
