// La conferma in pagina con il perché obbligatorio: per le decisioni che si ritirano e che qualcun altro leggerà nel
// registro (un'eccezione, un superamento del gate).
import { useState } from "react";
import { ConfirmStep } from "./ConfirmStep";

export function ConfirmReason({
  label,
  question,
  confirmLabel,
  reasonLabel,
  effects,
  disabled,
  onConfirm,
}: {
  label: string;
  question: string;
  confirmLabel: string;
  reasonLabel: string;
  effects?: string[];
  disabled?: boolean;
  onConfirm: (reason: string) => void;
}) {
  const [reason, setReason] = useState("");
  return (
    <ConfirmStep
      link
      danger
      className="text-[12px]"
      label={label}
      question={question}
      confirmLabel={confirmLabel}
      effects={effects}
      disabled={disabled}
      ready={reason.trim() !== ""}
      onConfirm={() => onConfirm(reason.trim())}
    >
      <label className="flex min-w-0 flex-col gap-1 text-[13px]">
        <span className="label">{reasonLabel}</span>
        <textarea
          className="field min-h-16"
          required
          maxLength={1000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
    </ConfirmStep>
  );
}
