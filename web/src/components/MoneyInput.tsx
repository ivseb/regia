import { useEffect, useId, useRef, useState, type InputHTMLAttributes } from "react";
import { useT } from "../i18n/react";
import { amountText, parseAmount } from "../lib/money";

/**
 * Campo per un importo. Chi scrive vede subito se non lo si legge, e il modulo che lo contiene non si invia: un importo
 * non capito non deve mai salvarsi come zero. All'uscita dal campo l'importo si riscrive con le migliaia separate.
 */
export function MoneyInput({
  value,
  onValue,
  className = "",
  ...rest
}: Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange" | "inputMode"> & {
  value: string;
  onValue: (text: string) => void;
}) {
  const t = useT();
  const ref = useRef<HTMLInputElement>(null);
  const errorId = useId();
  const bad = value.trim() !== "" && parseAmount(value) == null;
  const message = t("money.unreadable");
  useEffect(() => ref.current?.setCustomValidity(bad ? message : ""), [bad, message]);
  return (
    <>
      <input
        ref={ref}
        {...rest}
        className={`field text-right tabular ${bad ? "border-danger" : ""} ${className}`}
        inputMode="decimal"
        value={value}
        aria-invalid={bad || undefined}
        aria-describedby={[rest["aria-describedby"], bad ? errorId : ""].filter(Boolean).join(" ") || undefined}
        onChange={(e) => onValue(e.target.value)}
        onBlur={(e) => {
          const cents = parseAmount(value);
          if (cents != null) onValue(amountText(cents));
          rest.onBlur?.(e);
        }}
      />
      {bad && (
        <span id={errorId} className="text-[12px] font-semibold text-danger">
          {message}
        </span>
      )}
    </>
  );
}

/**
 * Il campo per i dati che tengono l'importo in unità e non in centesimi. Un testo che non si legge si consegna com'è:
 * lo rifiuta il server, se il modulo non l'ha già fermato.
 */
export function MoneyValueInput({
  amount,
  onAmount,
  ...rest
}: Omit<Parameters<typeof MoneyInput>[0], "value" | "onValue"> & {
  amount: number | string | null | undefined;
  onAmount: (amount: number | string | null) => void;
}) {
  const [text, setText] = useState(typeof amount === "number" ? amountText(amount * 100) : (amount ?? ""));
  return (
    <MoneyInput
      {...rest}
      value={text}
      onValue={(v) => {
        setText(v);
        const cents = parseAmount(v);
        onAmount(v.trim() === "" ? null : cents == null ? v : cents / 100);
      }}
    />
  );
}
