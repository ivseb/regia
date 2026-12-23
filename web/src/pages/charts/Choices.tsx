// Una scelta fra poche voci sempre in vista: pulsanti che si comportano come un gruppo di opzioni.
import { useId } from "react";

export type Choice<T extends string> = { value: T; label: string; disabled?: boolean };

export function Choices<T extends string>({
  title,
  options,
  value,
  onChange,
  wide,
  note,
}: {
  title: string;
  options: Choice<T>[];
  value: T;
  onChange: (v: T) => void;
  /** Una voce per riga: nomi lunghi. */
  wide?: boolean;
  note?: string;
}) {
  const name = useId();
  return (
    <fieldset className="m-0 min-w-0 border-0 p-0">
      <legend className="mb-2 p-0 text-[14px] font-semibold">{title}</legend>
      <div className={`grid gap-1.5 ${wide ? "grid-cols-1 max-md:grid-cols-2" : "grid-cols-2"}`}>
        {options.map((o) => (
          <label
            key={o.value}
            className={`flex min-h-10 cursor-pointer items-center rounded-md border px-3 py-1.5 text-[14px] has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent max-md:min-h-11 ${
              o.value === value
                ? "border-accent bg-sel font-semibold ring-1 ring-accent"
                : o.disabled
                  ? "cursor-not-allowed border-hair text-muted"
                  : "border-hair hover:border-rule"
            }`}
          >
            <input
              type="radio"
              className="sr-only"
              name={name}
              value={o.value}
              checked={o.value === value}
              disabled={o.disabled}
              onChange={() => onChange(o.value)}
            />
            {o.label}
          </label>
        ))}
      </div>
      {note && <p className="m-0 mt-2 text-[13px] text-muted">{note}</p>}
    </fieldset>
  );
}
