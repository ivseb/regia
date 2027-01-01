// Conferma in pagina prima di un'azione che non si disfa (fissare la baseline, inviare uno status
// report, pianificare le voci senza date): il primo clic apre la domanda con ciò che succederà, il
// secondo la esegue. Con `effects` la domanda elenca le conseguenze: che cosa si perde, si sposta o resta a metà. Niente finestre del browser: resta nel flusso della pagina e si legge a 375 px.
import { useState, type ReactNode } from "react";
import { useT } from "../i18n/react";

export function ConfirmStep({
  label,
  question,
  confirmLabel,
  onConfirm,
  disabled,
  ready = true,
  primary = true,
  danger,
  link,
  effects = [],
  className = "",
  testId,
  cancelLabel,
  children,
}: {
  label: ReactNode;
  question: string;
  confirmLabel: string;
  onConfirm: () => void;
  disabled?: boolean;
  /** Falso finché manca un campo obbligatorio della domanda: si può aprire, non confermare. */
  ready?: boolean;
  primary?: boolean;
  /** L'azione cancella o toglie qualcosa. */
  danger?: boolean;
  /** Il primo clic è un collegamento nel testo, per le righe delle tabelle. */
  link?: boolean;
  /** «Che cosa succede»: una riga per conseguenza; le vuote non si mostrano. */
  effects?: ReactNode[];
  /** Per non confondere la rinuncia con l'azione, quando anche questa si chiama «Annulla». */
  cancelLabel?: string;
  className?: string;
  testId?: string;
  /** Campi dentro la domanda (per esempio una data di partenza). */
  children?: ReactNode;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  if (!asking)
    return (
      <button
        type="button"
        className={`touch-44 ${link ? `underline ${danger ? "text-muted hover:text-danger" : "text-accent"}` : `btn ${danger ? "btn-danger" : primary ? "btn-primary" : ""}`} ${className}`}
        disabled={disabled}
        data-testid={testId}
        onClick={() => setAsking(true)}
      >
        {label}
      </button>
    );
  const shown = effects.filter(Boolean);
  return (
    <div
      role="group"
      aria-label={question}
      className={`flex min-w-0 max-w-xl flex-col gap-2 border border-hair bg-sel/40 p-3 ${className}`}
      data-testid={testId ? `${testId}-conferma` : undefined}
    >
      <p className="m-0 text-[13px]">{question}</p>
      {shown.length > 0 && (
        <div className="flex flex-col gap-1 text-[13px]">
          <p className="m-0 font-semibold">{t("common.whatHappens")}</p>
          <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
            {shown.map((e, i) => (
              <li key={i}>{e}</li>
            ))}
          </ul>
        </div>
      )}
      {children}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={`btn touch-44 ${danger ? "btn-danger" : "btn-primary"}`}
          disabled={disabled || !ready}
          data-testid={testId ? `${testId}-si` : undefined}
          onClick={() => {
            setAsking(false);
            onConfirm();
          }}
        >
          {confirmLabel}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setAsking(false)}>
          {cancelLabel ?? t("projects.governance.confirm.cancel")}
        </button>
      </div>
    </div>
  );
}
