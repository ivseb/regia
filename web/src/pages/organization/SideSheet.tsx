import { useEffect, useRef, type ReactNode } from "react";
import { useT } from "../../i18n/react";

/** Scheda laterale: a destra, accanto all'organigramma che resta usabile; a tutto schermo sul telefono. */
export function SideSheet({
  title,
  detail,
  wide,
  children,
  onClose,
}: {
  title: string;
  detail?: ReactNode;
  wide?: boolean;
  children: ReactNode;
  onClose: () => void;
}) {
  const t = useT();
  const ref = useRef<HTMLElement>(null);
  const close = useRef(onClose);
  close.current = onClose;
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    ref.current?.focus({ preventScroll: true });
    // Una finestra aperta sopra la scheda si chiude per prima.
    const key = (e: KeyboardEvent) =>
      e.key === "Escape" && !document.querySelector("[role=dialog], [role=listbox]") && close.current();
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("keydown", key);
      before?.focus?.({ preventScroll: true });
    };
  }, [title]);
  return (
    <section
      ref={ref}
      tabIndex={-1}
      aria-label={title}
      className={`fixed inset-0 z-50 flex flex-col overflow-y-auto border-rule bg-bg shadow-xl outline-none md:left-auto md:w-full md:border-l ${wide ? "md:max-w-[680px]" : "md:max-w-[440px]"}`}
    >
      <header className="sticky top-0 z-10 flex items-start justify-between gap-3 border-b border-hair bg-bg px-4 py-3 md:px-5">
        <div className="grid min-w-0 gap-0.5">
          <h2 className="m-0 break-words text-lg font-bold">{title}</h2>
          {detail}
        </div>
        <button type="button" className="btn min-h-11 shrink-0" onClick={onClose}>
          {t("common.close")}
        </button>
      </header>
      <div className="grid min-w-0 content-start gap-6 px-4 py-4 md:px-5">{children}</div>
    </section>
  );
}
