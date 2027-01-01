// Pezzi comuni del work management: scelta dello spazio, segno del tipo, priorità, persona,
// finestra di dialogo (foglio dal basso sul telefono), registrazione rapida delle ore.
import { Select } from "./select";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote } from "./ui";
import { COLOR_DOT } from "./fields";
import { useT } from "../i18n/react";
import { loc } from "../i18n/format";
import { useTypeNames } from "../api/typesApi";
import { initials, personTint, typeTint } from "../lib/tints";
import { TYPE_MARK, fmtMinutes, lastSpace, rememberSpace, workApi, type Option } from "../api/workApi";

/**
 * Spazi dei team e quello scelto: dalla query, poi l'ultimo team scelto dalla persona, poi il primo team di
 * cui è membro, poi il primo dell'elenco. Si ricorda solo una scelta vera (la query
 * o il selettore), non il ripiego: altrimenti il primo team in ordine alfabetico diventerebbe «l'ultimo usato».
 */
export function pickSpace<T extends { key: string; mine?: boolean }>(
  items: T[],
  wanted?: string,
  last?: string,
): string | undefined {
  return (
    items.find((s) => s.key === wanted)?.key ??
    items.find((s) => s.key === last)?.key ??
    items.find((s) => s.mine)?.key ??
    items[0]?.key
  );
}

export function useSpaces(wanted?: string) {
  const spaces = useQuery({ queryKey: ["work", "spaces"], queryFn: workApi.spaces, staleTime: 60_000 });
  const items = spaces.data?.items ?? [];
  const current = pickSpace(items, wanted, lastSpace());
  const chosen = items.some((s) => s.key === wanted) ? wanted : undefined;
  useEffect(() => {
    if (chosen) rememberSpace(chosen);
  }, [chosen]);
  return { spaces, items, current };
}

export function SpacePicker({
  value,
  items,
  onChange,
}: {
  value?: string;
  items: { key: string; team: string }[];
  onChange: (k: string) => void;
}) {
  const t = useT();
  return (
    <label className="flex items-center gap-2">
      <span className="label text-muted">{t("work.workui.team")}</span>
      <Select className="field w-auto py-1.5" value={value ?? ""} onChange={(e) => onChange(e.target.value)}>
        {items.map((s) => (
          <option key={s.key} value={s.key}>
            {s.team} · {s.key}
          </option>
        ))}
      </Select>
    </label>
  );
}

/** Segno del tipo: lettera in un quadratino (epic e bug marcati). */
export function TypeMark({ type }: { type: string }) {
  const tn = useTypeNames();
  const base = TYPE_MARK[type] ?? { letter: type.slice(0, 1).toUpperCase(), name: type };
  const m = { ...base, name: tn.name(type, base.name) };
  return (
    <span
      title={m.name}
      aria-label={m.name}
      className="inline-flex h-4 min-w-4 shrink-0 items-center justify-center px-1 text-[10px] leading-none font-extrabold text-chip-ink uppercase"
      style={{ background: `var(--m-${typeTint(type)})` }}
    >
      {m.letter}
    </span>
  );
}

export function PriorityDot({ opt, label = false }: { opt?: Option; label?: boolean }) {
  const t = useT();
  if (!opt) return null;
  return (
    <span
      className="inline-flex min-w-0 items-center gap-1 text-[11.5px]"
      title={t("work.workui.priorityTitle", { name: opt.name })}
    >
      <span className={`size-2 shrink-0 ${COLOR_DOT[opt.color] ?? "bg-hair"}`} aria-hidden="true" />
      {label ? (
        <span className="min-w-0 break-words">{opt.name}</span>
      ) : (
        <span className="sr-only">{t("work.workui.priority", { name: opt.name })}</span>
      )}
    </span>
  );
}

export function Person({ name, size = 20 }: { name?: string; size?: number }) {
  const t = useT();
  if (!name) return null; // senza assegnatario non si ripete un testo su ogni scheda
  const ini = initials(name);
  return (
    <span
      title={name}
      aria-label={t("work.workui.assignedTo", { name })}
      style={{ width: size, height: size, background: `var(--m-${personTint(name)})` }}
      className="inline-flex shrink-0 items-center justify-center rounded-full text-[9.5px] font-bold text-chip-ink"
    >
      {ini}
    </span>
  );
}

/** Finestra modale: al centro su desktop, foglio dal basso sotto i 768 px. Esc chiude. */
export function Dialog({
  title,
  onClose,
  children,
  wide,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  const t = useT();
  const ref = useRef<HTMLDivElement>(null);
  // Chi apre la finestra passa quasi sempre una funzione nuova a ogni disegno: il fuoco si sposta solo all'apertura.
  const dismiss = useRef(onClose);
  dismiss.current = onClose;
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null;
    // Il fuoco va sul primo campo; se non ce n'è, sul primo pulsante («Chiudi»).
    const el = ref.current;
    (
      el?.querySelector<HTMLElement>("input:not([type=hidden]), select, textarea") ??
      el?.querySelector<HTMLElement>("button")
    )?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && dismiss.current();
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      prev?.focus?.();
    };
  }, []);
  return (
    <div
      className="fixed inset-0 z-[60] flex items-end justify-center bg-fg/30 md:items-center"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={`flex max-h-[85dvh] w-full flex-col gap-3 overflow-y-auto border-t-2 border-rule bg-bg p-4 md:border-2 ${wide ? "md:w-[560px]" : "md:w-[420px]"}`}
      >
        <div className="flex items-baseline justify-between gap-3">
          <h2 className="m-0 text-[17px] font-bold">{title}</h2>
          <button
            type="button"
            className="touch-44 shrink-0 text-[12px] text-muted underline hover:text-fg"
            onClick={onClose}
          >
            {t("work.workui.close")}
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}

const today = () => {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
};

/** Registrazione rapida delle ore: durata ("1h 30m", "2", "1g"), data, nota. */
export function TimeLogForm({ refKey, onDone, compact }: { refKey: string; onDone?: () => void; compact?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [duration, setDuration] = useState("");
  const [day, setDay] = useState(today());
  const [text, setText] = useState("");
  const log = useMutation({
    mutationFn: () => workApi.logTime(refKey, { duration, date: day, text }),
    onSuccess: (r) => {
      setDuration("");
      setText("");
      qc.setQueryData(["work", "time", refKey], r.time);
      qc.invalidateQueries({ queryKey: ["activity"] });
      onDone?.();
    },
  });
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        log.mutate();
      }}
    >
      <div
        className={`grid gap-2 ${compact ? "grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]" : "grid-cols-[minmax(0,1fr)_minmax(0,1fr)]"}`}
      >
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("work.workui.time")}</span>
          <input
            className="field font-mono"
            required
            inputMode="text"
            placeholder="1h 30m"
            aria-describedby={`aiuto-ore-${refKey}`}
            value={duration}
            onChange={(e) => setDuration(e.target.value)}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("work.workui.day")}</span>
          <input
            className="field"
            type="date"
            required
            max={today()}
            value={day}
            onChange={(e) => setDay(e.target.value)}
          />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("work.workui.noteOptional")}</span>
        <input className="field" maxLength={1000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <span id={`aiuto-ore-${refKey}`} className="text-[12px] text-muted">
        {t("work.workui.timeHelp")}
      </span>
      <ErrorNote error={log.error} />
      <span className="flex items-center gap-3">
        <button className="btn btn-primary" disabled={log.isPending || !duration.trim()}>
          {log.isPending ? t("work.workui.logging") : t("work.workui.log")}
        </button>
        {log.isSuccess && (
          <span className="text-[12.5px] text-ok">
            {t("work.workui.logged", { time: fmtMinutes(log.data.time.entries[0]?.minutes ?? 0) })}
          </span>
        )}
      </span>
    </form>
  );
}

/** Barra di avanzamento sottile (percentuale 0-100). */
export function ProgressBar({ percent, label }: { percent: number; label: string }) {
  const p = Math.max(0, Math.min(100, percent));
  return (
    <span className="flex items-center gap-2" aria-label={label}>
      <span className="relative block h-1.5 flex-1 bg-hair" aria-hidden="true">
        <span className={`absolute inset-y-0 left-0 ${p >= 100 ? "bg-ok" : "bg-accent"}`} style={{ width: `${p}%` }} />
      </span>
      <span className="w-12 text-right font-mono text-[11.5px] tabular">
        {p.toLocaleString(loc(), { maximumFractionDigits: 1 })}%
      </span>
    </span>
  );
}

/**
 * Chip «Solo i miei»: aggiunge o toglie `assegnatario: me` dalla query del filtro.
 * Con `bar` sta dentro la barra del filtro, a destra del campo: una riga in meno sopra il lavoro.
 */
const MINE = "assegnatario: me";
export function MineChip({
  q,
  onChange,
  bar = false,
}: {
  q?: string;
  onChange: (q: string | undefined) => void;
  bar?: boolean;
}) {
  const t = useT();
  const on = (q ?? "").includes(MINE);
  const look = bar
    ? `border-l border-hair px-3.5 ${on ? "bg-fg text-bg" : "bg-bg text-fg hover:bg-sel/60"}`
    : `border px-3 py-1 ${on ? "border-fg bg-fg text-bg" : "border-rule text-fg hover:bg-sel/60"}`;
  return (
    <button
      type="button"
      aria-pressed={on}
      className={`touch-44 text-[12.5px] font-semibold ${look}`}
      onClick={() => {
        const rest = (q ?? "").replace(MINE, "").replace(/\s+/g, " ").trim();
        onChange(on ? rest || undefined : `${rest} ${MINE}`.trim());
      }}
    >
      {t("work.workui.mine")}
    </button>
  );
}

/** Banner per chi apre una pagina di lavoro senza poterla modificare. Dice a chi chiedere il
 *  permesso (from: gli amministratori); al referente del team ricorda che gli sprint li gestisce lui. */
export function ReadOnlyBanner({ what, from, lead }: { what: string; from?: string[]; lead?: boolean }) {
  const t = useT();
  const who = from && from.length > 0 ? from.join(", ") : "";
  const help =
    lead && who
      ? t("work.workui.readOnlyLead", { who })
      : who
        ? t("work.workui.readOnlyFrom", { who })
        : t("work.workui.readOnlyHelp");
  return (
    <p role="note" className="mx-4 mb-3 mt-0 border-l-[3px] border-muted bg-sel/40 px-3 py-2 text-[12.5px] md:mx-7">
      <span className="font-semibold">{lead ? t("work.workui.readOnlyCards") : t("work.workui.readOnly")}</span> {what}{" "}
      {help}
    </p>
  );
}
