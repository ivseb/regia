import { useMeetingApi } from "../../cabSessionApi";
// Le azioni sulla seduta (verifica di usabilità, G10): «Modifica» per data, ora, luogo e collegamento
// finché è pianificata o convocata; «Inizia la seduta» e «Annulla la seduta…» chiedono conferma, e
// l'annullamento la motivazione. Ordine del giorno e presenze restano quando la seduta si sposta.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { type MeetingMore } from "../../comitatiApi";
import { useMe } from "../../shell";

type Mode = "" | "edit" | "start" | "cancel";

const pad = (n: number) => String(n).padStart(2, "0");
/** Data e ora locali per il campo datetime-local. */
const localInput = (iso: string) => {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

/** I pulsanti nell'intestazione della seduta; il modulo aperto compare sotto (SedutaPannello). */
export function SedutaAzioni({
  m,
  mode,
  setMode,
  convene,
  pending,
}: {
  m: MeetingMore;
  mode: Mode;
  setMode: (m: Mode) => void;
  convene: () => void;
  pending: boolean;
}) {
  const t = useT();
  if (!m.can_manage || (m.status !== "planned" && m.status !== "convened") || mode !== "") return null;
  return (
    <div className="flex flex-wrap gap-2">
      {m.status === "planned" && (
        <button className="btn btn-primary" disabled={pending} onClick={convene}>
          {t("lavoro.governance.convene")}
        </button>
      )}
      <button className={`btn ${m.status === "convened" ? "btn-primary" : ""}`} onClick={() => setMode("start")}>
        {t("comitati.seduta.inizia")}
      </button>
      <button className="btn" onClick={() => setMode("edit")}>
        {t("comitati.seduta.modifica")}
      </button>
      <button className="btn" onClick={() => setMode("cancel")}>
        {t("comitati.seduta.annulla")}
      </button>
    </div>
  );
}

/** Il modulo aperto da SedutaAzioni: modifica, conferma dell'inizio o annullamento con il perché. */
export function SedutaPannello({
  m,
  mode,
  setMode,
  onDone,
}: {
  m: MeetingMore;
  mode: Mode;
  setMode: (m: Mode) => void;
  onDone: (m: MeetingMore) => void;
}) {
  const comitatiApi = useMeetingApi();
  const t = useT();
  const [title, setTitle] = useState(m.title);
  const [when, setWhen] = useState(localInput(m.scheduled_at));
  const [location, setLocation] = useState(m.location);
  const [link, setLink] = useState(m.link);
  const [reason, setReason] = useState("");
  const meId = useMe().data?.active_tenant?.member_id;
  const done = (d: MeetingMore) => {
    setMode("");
    setReason("");
    onDone(d);
  };
  const save = useMutation({
    mutationFn: () =>
      comitatiApi.update(m.id, {
        body_id: m.body_id,
        title,
        scheduled_at: new Date(when).toISOString(),
        location,
        link,
      }),
    onSuccess: done,
  });
  const start = useMutation({ mutationFn: () => comitatiApi.start(m.id), onSuccess: done });
  const cancel = useMutation({ mutationFn: () => comitatiApi.cancel(m.id, reason), onSuccess: done });
  if (mode === "edit")
    return (
      <form
        className="grid max-w-3xl grid-cols-1 gap-3 border-l-2 border-accent pl-3 md:grid-cols-2"
        aria-label={t("comitati.seduta.modificaTitolo")}
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted md:col-span-2">{t("comitati.seduta.modificaAiuto")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.form.when")}</span>
          <input
            className="field"
            type="datetime-local"
            required
            value={when}
            onChange={(e) => setWhen(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.form.title")}</span>
          <input className="field" value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.form.location")}</span>
          <input className="field" value={location} maxLength={200} onChange={(e) => setLocation(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("lavoro.governance.form.link")}</span>
          <input
            className="field"
            type="url"
            placeholder="https://"
            value={link}
            onChange={(e) => setLink(e.target.value)}
          />
        </label>
        <div className="flex flex-wrap gap-2 md:col-span-2">
          <button className="btn btn-primary" disabled={save.isPending || !when}>
            {t("comitati.seduta.salva")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("comitati.seduta.lascia")}
          </button>
        </div>
        <div className="md:col-span-2">
          <ErrorNote error={save.error} />
        </div>
      </form>
    );
  if (mode === "start") {
    // Fuori data (verifica per compiti, ondata 2): la seduta di un altro giorno si inizia solo sapendolo.
    const offDay = localInput(m.scheduled_at).slice(0, 10) !== localInput(new Date().toISOString()).slice(0, 10);
    const sits = !!meId && m.attendance.some((a) => a.member_id === meId && !a.present);
    return (
      <div
        className={`flex max-w-2xl flex-col gap-2 border-l-2 pl-3 ${offDay ? "border-flag" : "border-accent"}`}
        role="group"
        aria-label={t("comitati.seduta.inizia")}
      >
        <p className="m-0">{t("comitati.seduta.iniziaDomanda")}</p>
        {offDay && (
          <p className="m-0 font-semibold" data-testid="seduta-fuori-data">
            {t("ondata2.a.seduta.fuoriData", {
              date: fmtDate(m.scheduled_at, { weekday: "long", day: "numeric", month: "long" }),
            })}
          </p>
        )}
        {sits && <p className="m-0 text-[12.5px] text-muted">{t("ondata2.a.seduta.presente")}</p>}
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={start.isPending} onClick={() => start.mutate()}>
            {offDay ? t("ondata2.a.seduta.iniziaComunque") : t("comitati.seduta.iniziaConferma")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("comitati.seduta.nonOra")}
          </button>
        </div>
        <ErrorNote error={start.error} />
      </div>
    );
  }
  if (mode === "cancel")
    return (
      <form
        className="flex max-w-2xl flex-col gap-2 border-l-2 border-danger pl-3"
        aria-label={t("comitati.seduta.annullaConferma")}
        onSubmit={(e) => {
          e.preventDefault();
          cancel.mutate();
        }}
      >
        <p className="m-0">{t("comitati.seduta.annullaDomanda")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("comitati.seduta.annullaPerche")}</span>
          <textarea
            className="field min-h-14"
            required
            maxLength={2000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          <span className="text-[12px] text-muted">{t("comitati.seduta.annullaAiuto")}</span>
        </label>
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-danger" disabled={cancel.isPending || reason.trim() === ""}>
            {t("comitati.seduta.annullaConferma")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("comitati.seduta.nonAnnullare")}
          </button>
        </div>
        <ErrorNote error={cancel.error} />
      </form>
    );
  return null;
}

/** Perché, chi e quando: sotto «Seduta annullata». */
export function SedutaAnnullata({ m }: { m: MeetingMore }) {
  const t = useT();
  if (!m.cancel_reason) return null;
  return (
    <p className="m-0 max-w-2xl text-[13px] break-words">
      {t("comitati.seduta.annullata", {
        when: m.cancelled_at ? fmtDate(m.cancelled_at) : "—",
        by: m.cancelled_by ?? "—",
        reason: m.cancel_reason,
      })}
    </p>
  );
}
