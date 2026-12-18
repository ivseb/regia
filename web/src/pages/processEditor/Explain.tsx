import { useId, useState, type ReactNode } from "react";
import { useT } from "../../i18n/react";

/** Il «?» accanto a un campo: la spiegazione sta dietro, si apre al clic o con la tastiera e non occupa spazio finché non serve. */
export function Explain({ children }: { children: ReactNode }) {
  const t = useT();
  const id = useId();
  const [open, setOpen] = useState(false);
  return (
    <span className="inline-flex min-w-0 flex-col">
      <button
        type="button"
        className="inline-flex min-h-11 min-w-11 items-center justify-center self-start"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={t("regole.spiega")}
        title={t("regole.spiega")}
        onClick={() => setOpen(!open)}
      >
        <span
          className="inline-flex size-5 items-center justify-center rounded-full border border-rule font-mono text-[11px] font-bold text-muted"
          aria-hidden="true"
        >
          ?
        </span>
      </button>
      {open && (
        <span id={id} role="note" className="max-w-[60ch] text-[12px] text-muted">
          {children}
        </span>
      )}
    </span>
  );
}
