import { useState } from "react";
import { useN } from "./notebook";

/** Un'azione che non si annulla chiede conferma sul posto, dicendo che cosa succede. */
export function ConfirmButton({
  label,
  question,
  busy,
  confirm,
}: {
  label: string;
  question: string;
  busy: boolean;
  confirm: () => void;
}) {
  const t = useN();
  const [asking, ask] = useState(false);
  if (!asking)
    return (
      <button type="button" className="ds-link ds-fit" onClick={() => ask(true)}>
        {label}
      </button>
    );
  return (
    <div className="ds-inset ds-stack" role="group" aria-label={label}>
      <p>{question}</p>
      <div className="ds-flex">
        <button type="button" className="btn btn-primary" disabled={busy} onClick={confirm}>
          {label}
        </button>
        <button type="button" className="btn" onClick={() => ask(false)}>
          {t("cancel")}
        </button>
      </div>
    </div>
  );
}
