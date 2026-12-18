// Spiegazione dei termini: `<Term k="impatto">impatto</Term>` sottolinea la parola e, al passaggio del
// mouse, con il focus da tastiera o al tocco, mostra una frase semplice (glossario in i18n/it/help.ts).
// Accessibile: la parola è un pulsante raggiungibile con Tab, il testo è collegato con aria-describedby,
// Esc lo chiude. Il riquadro è `fixed` e si tiene dentro lo schermo (nessuno scroll orizzontale sul telefono).
import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useT } from "./i18n/react";

export const TERMS = [
  "richiesta",
  "fase",
  "valutazione",
  "impatto",
  "epic",
  "story",
  "approvazione",
  "regola",
  "processo",
  "versione",
  "progetto",
  "workpackage",
  "spazio",
  "ciclo",
  "gate",
  "change",
  "rilascio",
  "certificazione",
  // Sigle e termini della panoramica del progetto (verifica di usabilità, G15).
  "baseline",
  "sal",
] as const;
export type TermKey = (typeof TERMS)[number];

/** La pagina della documentazione con lo schema degli oggetti e il glossario (docs/come-funziona.md). */
export const DOCS_COME_FUNZIONA = "https://ivseb.github.io/regia/documentazione/come-funziona/";

/** Posizione `fixed` sotto (o sopra) l'ancora, dentro i margini dello schermo. */
function placeNear(anchor: DOMRect, w: number, h: number) {
  const vw = document.documentElement.clientWidth;
  const vh = window.innerHeight;
  const left = Math.max(8, Math.min(anchor.left, vw - w - 8));
  const below = anchor.bottom + 6;
  const top = below + h > vh - 8 && anchor.top - h - 6 > 8 ? anchor.top - h - 6 : below;
  return { left, top };
}

export function Term({ k, children }: { k: TermKey; children: ReactNode }) {
  const t = useT();
  const id = useId();
  const btn = useRef<HTMLButtonElement>(null);
  const tip = useRef<HTMLSpanElement>(null);
  const [open, setOpen] = useState(false);
  const [pinned, setPinned] = useState(false); // aperto dal tocco o dal clic: resta finché non si chiude
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  const close = useCallback(() => {
    setOpen(false);
    setPinned(false);
  }, []);

  // Posizione: sotto la parola, dentro i margini dello schermo; sopra se sotto non c'è spazio.
  useLayoutEffect(() => {
    if (!open || !btn.current || !tip.current) return;
    setPos(placeNear(btn.current.getBoundingClientRect(), tip.current.offsetWidth, tip.current.offsetHeight));
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
    };
    const onDown = (e: Event) => {
      if (!pinned) return;
      const n = e.target as Node;
      if (!btn.current?.contains(n) && !tip.current?.contains(n)) close();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onDown);
    window.addEventListener("scroll", close, true);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
    };
  }, [open, pinned, close]);

  return (
    <>
      <button
        ref={btn}
        type="button"
        className="m-0 inline cursor-help border-0 border-b border-dotted border-muted bg-transparent p-0 text-inherit [font:inherit] hover:border-fg"
        aria-describedby={open ? id : undefined}
        aria-expanded={open}
        data-term={k}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => !pinned && setOpen(false)}
        onFocus={() => setOpen(true)}
        onBlur={() => !pinned && setOpen(false)}
        onClick={(e) => {
          e.preventDefault();
          if (open && pinned) close();
          else {
            setOpen(true);
            setPinned(true);
          }
        }}
      >
        {children}
      </button>
      {open &&
        createPortal(
          <span
            ref={tip}
            id={id}
            role="tooltip"
            style={{
              position: "fixed",
              left: pos?.left ?? 0,
              top: pos?.top ?? 0,
              visibility: pos ? "visible" : "hidden",
            }}
            className="z-50 block w-[min(18rem,calc(100vw-16px))] border border-rule bg-bg px-3 py-2 text-left text-[12.5px] font-normal normal-case leading-snug tracking-normal text-fg shadow-sm"
          >
            {t(`help.term.${k}`)}
          </span>,
          document.body,
        )}
    </>
  );
}

/**
 * Il «?» accanto a un'intestazione (richiesta, impatto, progetto, work package…): al clic o con
 * Invio apre una definizione di una riga presa dal glossario e il link alla pagina «Come si
 * collegano le cose». È un pulsante che apre e chiude un riquadro (aria-expanded, aria-controls);
 * Esc lo chiude e rimette il fuoco sul pulsante, come il clic fuori.
 */
export function TermHint({ k, className = "" }: { k: TermKey; className?: string }) {
  const t = useT();
  const id = useId();
  const btn = useRef<HTMLButtonElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);
  const term = t(`help.name.${k}`);

  useLayoutEffect(() => {
    if (!open || !btn.current || !box.current) return;
    setPos(placeNear(btn.current.getBoundingClientRect(), box.current.offsetWidth, box.current.offsetHeight));
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        btn.current?.focus();
      }
    };
    const onDown = (e: Event) => {
      const n = e.target as Node;
      if (!btn.current?.contains(n) && !box.current?.contains(n)) setOpen(false);
    };
    const onMove = () => setOpen(false);
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onDown);
    window.addEventListener("resize", onMove);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown);
      window.removeEventListener("resize", onMove);
    };
  }, [open]);

  return (
    <>
      <button
        ref={btn}
        type="button"
        data-term-hint={k}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={t("help.hint", { term })}
        title={t("help.hint", { term })}
        onClick={() => {
          setPos(null);
          setOpen((o) => !o);
        }}
        className={`spiega-btn font-mono align-middle ${className}`}
      >
        ?
      </button>
      {/* Subito dopo il pulsante (non in un portale): con Tab si arriva al link senza giri. */}
      {open && (
        <div
          ref={box}
          id={id}
          data-term-box={k}
          style={{
            position: "fixed",
            left: pos?.left ?? 0,
            top: pos?.top ?? 0,
            visibility: pos ? "visible" : "hidden",
          }}
          className="z-50 flex w-[min(20rem,calc(100vw-16px))] flex-col gap-1.5 border border-rule bg-bg px-3 py-2.5 text-left font-sans text-[13px] font-normal normal-case leading-snug tracking-normal text-fg shadow-sm"
        >
          <span className="font-semibold">{term}</span>
          <span>{t(`help.term.${k}`)}</span>
          <a
            href={`${DOCS_COME_FUNZIONA}#glossario`}
            target="_blank"
            rel="noreferrer noopener"
            className="text-accent underline"
          >
            {t("help.more")}
          </a>
        </div>
      )}
    </>
  );
}
