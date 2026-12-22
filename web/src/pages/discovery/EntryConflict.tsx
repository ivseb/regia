import { useN } from "./notebook";

/** Un'altra persona ha salvato mentre si scriveva: si vede la sua versione e si sceglie quale tenere. */
export function EntryConflict({ text, keep, take }: { text: string; keep: () => void; take: () => void }) {
  const t = useN();
  return (
    <div className="ds-inset ds-stack" role="alert">
      <strong>{t("conflict")}</strong>
      <details open>
        <summary>{t("conflict.theirs")}</summary>
        <div className="ds-read dn-scroll">{text}</div>
      </details>
      <div className="ds-flex">
        <button type="button" className="btn btn-primary" onClick={keep}>
          {t("conflict.keep")}
        </button>
        <button type="button" className="btn" onClick={take}>
          {t("conflict.take")}
        </button>
      </div>
    </div>
  );
}
