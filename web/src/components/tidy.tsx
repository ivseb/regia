// Mattoni della pulizia dell'interfaccia, uguali in tutte le pagine: scelte ricordate per persona,
// spiegazioni a richiesta («?»), menu «Altro» e gruppi chiudibili con il riepilogo nella riga.
import { useEffect, useId, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { useMe } from "../shell";
import { useT } from "../i18n/react";

const largo = typeof window === "undefined" ? null : window.matchMedia("(min-width: 1280px)");
/** Lo schermo ha spazio per una colonna di lato (dai 1280 px in su). */
export function useLargo(): boolean {
  return useSyncExternalStore(
    (cb) => {
      largo?.addEventListener("change", cb);
      return () => largo?.removeEventListener("change", cb);
    },
    () => largo?.matches ?? true,
  );
}

/** Una scelta aperto/chiuso ricordata per persona, su questo browser. Senza archivio vale il predefinito. */
export function useRicordato(id: string, iniziale: boolean): [boolean, (v: boolean) => void] {
  const member = useMe().data?.active_tenant?.member_id ?? "";
  const key = `regia.vista.${member}.${id}`;
  const leggi = () => {
    try {
      const v = localStorage.getItem(key);
      return v === null ? iniziale : v === "1";
    } catch {
      return iniziale;
    }
  };
  const [stato, setStatus] = useState(() => ({ key, v: leggi() }));
  // Cambiando persona o organizzazione (o arrivando «me» dopo) si rilegge la sua scelta.
  const v = stato.key === key ? stato.v : leggi();
  return [
    v,
    (nuovo) => {
      setStatus({ key, v: nuovo });
      try {
        localStorage.setItem(key, nuovo ? "1" : "0");
      } catch {
        /* non ricordata */
      }
    },
  ];
}

/**
 * La spiegazione di una pagina o di una sezione: un «?» accanto al titolo che la apre in una riga sotto.
 * Parte chiusa e la scelta si ricorda. `bottone` va accanto al titolo (fuori dall'intestazione, così il suo
 * nome resta il titolo), `testo` sotto.
 */
export function useExplain(id: string, testo: ReactNode, titolo: string): { bottone: ReactNode; testo: ReactNode } {
  const t = useT();
  const [open, setOpen] = useRicordato(`spiega.${id}`, false);
  const corpo = useId();
  if (!testo) return { bottone: null, testo: null };
  return {
    bottone: (
      <button
        type="button"
        className="spiega-btn"
        aria-expanded={open}
        aria-controls={corpo}
        aria-label={t(open ? "tidy.explain.close" : "tidy.explain.open", { title: titolo })}
        title={t(open ? "tidy.explain.close" : "tidy.explain.open", { title: titolo })}
        onClick={() => setOpen(!open)}
      >
        ?
      </button>
    ),
    testo: open ? (
      <div id={corpo} className="m-0 max-w-3xl text-[12.5px] text-muted">
        {testo}
      </div>
    ) : null,
  };
}

/** Il titolo di una sezione con il suo «?» e, a destra, i comandi: la forma comune a tutte le pagine. */
export function SectionTitle({
  id,
  title,
  count,
  hint,
  aside,
  level = 2,
}: {
  id: string;
  title: string;
  count?: ReactNode;
  hint?: ReactNode;
  aside?: ReactNode;
  level?: 2 | 3;
}) {
  const s = useExplain(id, hint, title);
  const H = `h${level}` as "h2" | "h3";
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex min-w-0 items-center gap-2 border-b border-hair pb-1">
        <H className="label m-0 flex min-w-0 items-baseline gap-2">
          {title}
          {count !== undefined && <span className="font-mono text-[12px] font-normal text-muted tabular">{count}</span>}
        </H>
        {s.bottone}
        {aside && <div className="ml-auto flex shrink-0 items-center gap-2">{aside}</div>}
      </div>
      {s.testo}
    </div>
  );
}

/**
 * Il menu «Altro»: le azioni secondarie della pagina o della riga. Si chiude con Esc, col clic fuori e dopo
 * aver scelto; resta dentro lo schermo anche sul telefono.
 */
export function Altro({
  label,
  text,
  testId,
  className = "",
  compatto = false,
  keep = false,
  ruolo,
  quieto = false,
  children,
}: {
  label?: string;
  /** Al posto di «Altro», quando il menu raccoglie una cosa sola. */ text?: string;
  testId?: string;
  className?: string;
  /** Solo i tre puntini, per le righe. */ compatto?: boolean;
  /** Non si chiude al clic dentro (contiene campi). */ keep?: boolean;
  /** «menu» quando le voci sono menuitem. */ ruolo?: "menu";
  quieto?: boolean;
  children: ReactNode;
}) {
  const t = useT();
  const ref = useRef<HTMLDetailsElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [dx, setDx] = useState(0);
  useLayoutEffect(() => {
    if (!open || !menu.current) return;
    const r = menu.current.getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    const left = r.left - dx;
    const right = r.right - dx;
    setDx(left < 8 ? 8 - left : right > vw - 8 ? vw - 8 - right : 0);
  }, [open, dx]);
  useEffect(() => {
    if (!open) return;
    const chiudi = () => {
      if (ref.current) ref.current.open = false;
    };
    const giu = (e: Event) => {
      // L'elenco di un menu a tendina sta in fondo alla pagina, ma chi sceglie una voce è ancora qui dentro.
      const target = e.target as Element;
      if (!ref.current?.contains(target) && !target.closest("[data-select-list]")) chiudi();
    };
    const tasto = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      const inside = ref.current?.contains(document.activeElement);
      chiudi();
      if (inside) ref.current?.querySelector("summary")?.focus();
    };
    document.addEventListener("pointerdown", giu);
    document.addEventListener("keydown", tasto);
    return () => {
      document.removeEventListener("pointerdown", giu);
      document.removeEventListener("keydown", tasto);
    };
  }, [open]);
  return (
    <details
      ref={ref}
      className={`altro ${className}`}
      data-testid={testId}
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary className={`btn ${compatto ? "btn-quiet !px-2" : quieto ? "btn-quiet" : ""}`} aria-label={label}>
        {compatto ? (
          <span aria-hidden="true" className="tracking-[2px]">
            •••
          </span>
        ) : (
          (text ?? t("tidy.more"))
        )}
        {compatto && !label && <span className="sr-only">{t("tidy.more")}</span>}
      </summary>
      <div
        ref={menu}
        className="altro-menu"
        role={ruolo}
        style={dx ? { transform: `translateX(${dx}px)` } : undefined}
        onClick={(e) => {
          if (!keep && (e.target as HTMLElement).closest("a, button") && ref.current) ref.current.open = false;
        }}
      >
        {children}
      </div>
    </details>
  );
}

/** Un gruppo della pagina che si apre a richiesta: titolo, riepilogo nella riga e scelta ricordata. */
export function Gruppo({
  id,
  title,
  count,
  recap,
  aperto = false,
  openNow,
  testId,
  children,
}: {
  id: string;
  title: string;
  count?: ReactNode;
  recap?: ReactNode;
  aperto?: boolean;
  /** Quando cambia (e non è vuoto) il gruppo si apre: qualcosa nella pagina porta qui dentro. */ openNow?: string;
  testId?: string;
  children: ReactNode;
}) {
  const [open, setOpen] = useRicordato(`gruppo.${id}`, aperto);
  useEffect(() => {
    if (!openNow) return;
    setOpen(true);
    const a = window.setTimeout(
      () => document.getElementById(id)?.scrollIntoView({ block: "nearest", behavior: "smooth" }),
      60,
    );
    return () => window.clearTimeout(a);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [openNow]);
  return (
    <details
      id={id}
      open={open}
      data-testid={testId}
      className="group flex min-w-0 scroll-mt-16 flex-col border-b border-hair"
      onToggle={(e) => e.currentTarget.open !== open && setOpen(e.currentTarget.open)}
    >
      <summary className="flex min-h-11 cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-0 py-1.5 [&::-webkit-details-marker]:hidden">
        <h2 className="label m-0 flex items-baseline gap-2">
          <span aria-hidden="true" className="inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          {title}
          {count !== undefined && <span className="font-mono text-[12px] font-normal text-muted tabular">{count}</span>}
        </h2>
        {recap && <span className="min-w-0 text-[13px] text-muted">{recap}</span>}
      </summary>
      <div className="flex min-w-0 flex-col gap-3 pt-1 pb-4">{children}</div>
    </details>
  );
}

/** Il numero con la sua etichetta, su una riga: i contatori in testa a una pagina. */
export function Numero({
  label,
  value,
  tone,
}: {
  label: ReactNode;
  value: ReactNode;
  tone?: "flag" | "danger" | "ok";
}) {
  return (
    <div className="flex min-w-0 flex-col">
      <dt className="text-[12px] text-muted">{label}</dt>
      <dd
        className={`m-0 text-[15px] font-semibold tabular ${tone === "danger" ? "text-danger" : tone === "flag" ? "text-flag" : tone === "ok" ? "text-ok" : ""}`}
      >
        {value}
      </dd>
    </div>
  );
}
