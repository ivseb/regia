// Conferma in pagina prima di un'azione che non si disfa (fissare la baseline, inviare uno status
// report, pianificare le voci senza date): il primo clic apre la domanda con ciò che succederà, il
// secondo la esegue. Niente finestre del browser: resta nel flusso della pagina e si legge a 375 px.
import { useState, type ReactNode } from "react";
import { useT } from "../../i18n/react";

export function ConfirmStep({
  label,
  question,
  confirmLabel,
  onConfirm,
  disabled,
  primary = true,
  className = "",
  testId,
  children,
}: {
  label: ReactNode;
  question: string;
  confirmLabel: string;
  onConfirm: () => void;
  disabled?: boolean;
  primary?: boolean;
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
        className={`btn touch-44 ${primary ? "btn-primary" : ""} ${className}`}
        disabled={disabled}
        data-testid={testId}
        onClick={() => setAsking(true)}
      >
        {label}
      </button>
    );
  return (
    <div
      role="group"
      aria-label={question}
      className={`flex min-w-0 max-w-xl flex-col gap-2 border border-hair bg-sel/40 p-3 ${className}`}
      data-testid={testId ? `${testId}-conferma` : undefined}
    >
      <p className="m-0 text-[13px]">{question}</p>
      {children}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={disabled}
          data-testid={testId ? `${testId}-si` : undefined}
          onClick={() => {
            setAsking(false);
            onConfirm();
          }}
        >
          {confirmLabel}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setAsking(false)}>
          {t("projects.governance.confirm.cancel")}
        </button>
      </div>
    </div>
  );
}
