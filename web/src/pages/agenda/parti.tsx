// Mattoni dell'agenda prenotabile (ondata 5, C10): date, finestre, allegati e il segno «in ritardo».
import { collab } from "../../api";
import { fmtDate, fmtTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { Chip } from "../DaFareParti";
import type { BookingFile, Slot } from "../../agendaApi";

/** Un giorno AAAA-MM-GG scritto nella lingua di chi guarda, senza lo scarto del fuso. */
export function dayOf(iso: string | null | undefined, opts?: Intl.DateTimeFormatOptions): string {
  if (!iso) return "—";
  const [y, m, d] = iso.slice(0, 10).split("-").map(Number);
  return fmtDate(new Date(y, (m || 1) - 1, d || 1), opts);
}

/** «mar 5 gen · 10:00–12:00» o, senza durata, solo l'ora di inizio. */
export function slotWhen(s: Pick<Slot, "scheduled_at" | "duration_minutes">): string {
  const start = new Date(s.scheduled_at);
  const day = fmtDate(start, { weekday: "short", day: "numeric", month: "short" });
  if (!s.duration_minutes) return `${day} · ${fmtTime(start)}`;
  const end = new Date(start.getTime() + s.duration_minutes * 60_000);
  return `${day} · ${fmtTime(start)}–${fmtTime(end)}`;
}

export function bytesOf(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} kB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

/** Gli allegati scelti per la seduta, scaricabili. */
export function AllegatiPrenotazione({ files }: { files: BookingFile[] }) {
  const t = useT();
  if (files.length === 0) return null;
  return (
    <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 text-[12.5px]" aria-label={t("agenda.allegati")}>
      {files.map((f) => (
        <li key={f.id} className="min-w-0">
          <a href={collab.contentUrl(f.id, true)} className="break-all text-accent underline" download>
            {f.name}
          </a>{" "}
          <span className="text-muted tabular">{bytesOf(f.size_bytes)}</span>
        </li>
      ))}
    </ul>
  );
}

/** La scadenza dell'esito: la data promessa e, se è passata senza esito, il ritardo. */
export function ScadenzaEsito({
  date,
  late,
  delivered,
  deliveredLate,
}: {
  date: string;
  late: boolean;
  delivered: boolean;
  deliveredLate: boolean | null;
}) {
  const t = useT();
  if (delivered) {
    return (
      <Chip tone={deliveredLate ? "flag" : "ok"}>
        {deliveredLate ? t("agenda.consegnatoInRitardo", { date: dayOf(date) }) : t("agenda.consegnato")}
      </Chip>
    );
  }
  return (
    <Chip tone={late ? "danger" : ""}>
      {late ? t("agenda.inRitardo", { date: dayOf(date) }) : t("agenda.entro", { date: dayOf(date) })}
    </Chip>
  );
}
