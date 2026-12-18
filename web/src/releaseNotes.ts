// Note di rilascio in Markdown, generate dagli elementi di un rilascio e raggruppate in novità,
// correzioni e altro (pagina /releases/$id). Modulo puro: la lingua arriva con t.
import type { NoteGroup, ReleaseDetail } from "./releasesApi";

export const NOTE_GROUPS: NoteGroup[] = ["new", "fix", "other"];

type Tr = (key: string, params?: Record<string, string | number>) => string;

/**
 * Applicazione e versione insieme, senza ripetersi: di un rilascio pianificato la versione può essere un nome
 * («App mobile 3.2.0» dell'applicazione «App mobile clienti», «Rilascio di dicembre»).
 */
export function releaseName(service: string, version: string): string {
  const nome = /\s/.test(version.trim());
  const prima = (s: string) => s.trim().split(/\s+/)[0].toLowerCase();
  if (!service || (nome && prima(service) === prima(version))) return version;
  return nome ? `${service}, ${version}` : `${service} ${version}`;
}

// Il numero può coincidere con il codice della richiesta. In quel caso il
// riferimento operativo del change è la chiave della sua scheda.
export function changeLabel(change: NonNullable<ReleaseDetail["release"]["change"]>) {
  return change.number === change.request_key && change.element_key ? change.element_key : change.number;
}

export function releaseNotesMarkdown(d: ReleaseDetail, t: Tr, day: (iso: string) => string): string {
  const r = d.release;
  const planned = d.plan && d.plan.status !== "released";
  const lines = [
    `# ${releaseName(r.service, r.version)}`,
    "",
    t(
      planned
        ? "releases.manage.note_pianificato"
        : r.environment
          ? "releases.note.meta"
          : "environments.pubblicata.note",
      {
        ambiente: r.environment,
        data: day(r.at),
      },
    ),
  ];
  // Dichiarato a mano, senza pipeline: resta scritto anche nelle note (devsecops/plans_manual.go).
  if (r.manual)
    lines.push(
      "",
      t("releases.pianificato.note_a_mano", {
        nome: r.manual.by ?? "—",
        quando: day(r.manual.at),
        motivo: r.manual.reason.replace(/\s+/g, " ").trim(),
      }),
    );
  if (r.change) lines.push("", t("releases.note.change", { change: changeLabel(r.change) }));
  for (const g of NOTE_GROUPS) {
    const items = d.items.filter((i) => i.group === g && (planned || i.proof === "manifest" || i.proof === "attested"));
    if (items.length === 0) continue;
    lines.push("", `## ${t(`releases.gruppo.${g}`)}`, "");
    for (const i of items) lines.push(`- ${i.title.replace(/\s+/g, " ").trim()} (${i.key})`);
  }
  const omitted = planned ? 0 : d.items.filter((i) => i.proof !== "manifest" && i.proof !== "attested").length;
  if (omitted) lines.push("", t("releases.scope.omitted", { n: omitted }));
  if (d.items.length === 0) lines.push("", t("releases.note.vuote"));
  return lines.join("\n") + "\n";
}

/** Nome del file .md: servizio e versione, senza caratteri strani. */
export function notesFileName(service: string, version: string, suffix = ""): string {
  return `note-${service}-${version}${suffix}.md`.replace(/[^\w.-]+/g, "-");
}
