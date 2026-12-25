import { useMeetingApi } from "../../api/cabSessionApi";
// Le azioni sulla seduta: «Modifica» per data, ora, luogo e collegamento
// finché è pianificata o convocata; «Inizia la seduta» e «Annulla la seduta…» chiedono conferma, e
// l'annullamento la motivazione. Ordine del giorno e presenze restano quando la seduta si sposta.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { type MeetingMore } from "../../api/committeesApi";
import { useMe } from "../../shell";

type Mode = "" | "edit" | "start" | "cancel";

const pad = (n: number) => String(n).padStart(2, "0");
/** Data e ora locali per il campo datetime-local. */
const localInput = (iso: string) => {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

/** I pulsanti nell'intestazione della seduta; il modulo aperto compare sotto (SedutaPannello). */
export function MeetingActions({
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
  if (!(m.can_manage || m.can_schedule) || (m.status !== "planned" && m.status !== "convened") || mode !== "")
    return null;
  return (
    <div className="flex flex-wrap gap-2">
      {m.can_manage && m.status === "planned" && (
        <button className="btn btn-primary" disabled={pending} onClick={convene}>
          {t("work.governance.convene")}
        </button>
      )}
      {m.can_manage && (
        <button className={`btn ${m.status === "convened" ? "btn-primary" : ""}`} onClick={() => setMode("start")}>
          {t("committees.seduta.start")}
        </button>
      )}
      <button className="btn" onClick={() => setMode("edit")}>
        {t("committees.seduta.modifica")}
      </button>
      <button className="btn" onClick={() => setMode("cancel")}>
        {t("committees.seduta.annulla")}
      </button>
    </div>
  );
}

/** Il modulo aperto da SedutaAzioni: modifica, conferma dell'inizio o annullamento con il perché. */
export function MeetingPanel({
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
  const [minutes, setMinutes] = useState(m.duration_minutes ? String(m.duration_minutes) : "");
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
        ...(minutes ? { duration_minutes: Number(minutes) } : {}),
      }),
    onSuccess: done,
  });
  const start = useMutation({ mutationFn: () => comitatiApi.start(m.id), onSuccess: done });
  const cancel = useMutation({ mutationFn: () => comitatiApi.cancel(m.id, reason), onSuccess: done });
  if (mode === "edit")
    return (
      <form
        className="grid max-w-3xl grid-cols-1 gap-3 border-l-2 border-accent pl-3 md:grid-cols-2"
        aria-label={t("committees.seduta.editTitle")}
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted md:col-span-2">{t("committees.seduta.editHelp")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.form.when")}</span>
          <input
            className="field"
            type="datetime-local"
            required
            value={when}
            onChange={(e) => setWhen(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.cal.minutes")}</span>
          <input
            className="field font-mono"
            type="number"
            min={5}
            max={720}
            value={minutes}
            onChange={(e) => setMinutes(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.form.title")}</span>
          <input className="field" value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.form.location")}</span>
          <input className="field" value={location} maxLength={200} onChange={(e) => setLocation(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.form.link")}</span>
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
            {t("committees.seduta.salva")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("committees.seduta.leave")}
          </button>
        </div>
        <div className="md:col-span-2">
          <ErrorNote error={save.error} />
        </div>
      </form>
    );
  if (mode === "start") {
    // Fuori data: la seduta di un altro giorno si inizia solo sapendolo.
    const offDay = localInput(m.scheduled_at).slice(0, 10) !== localInput(new Date().toISOString()).slice(0, 10);
    const sits = !!meId && m.attendance.some((a) => a.member_id === meId && !a.present);
    return (
      <div
        className={`flex max-w-2xl flex-col gap-2 border-l-2 pl-3 ${offDay ? "border-flag" : "border-accent"}`}
        role="group"
        aria-label={t("committees.seduta.start")}
      >
        <p className="m-0">{t("committees.seduta.startQuestion")}</p>
        {offDay && (
          <p className="m-0 font-semibold" data-testid="seduta-fuori-data">
            {t("committees.meetingActions.outOfDate", {
              date: fmtDate(m.scheduled_at, { weekday: "long", day: "numeric", month: "long" }),
            })}
          </p>
        )}
        {sits && <p className="m-0 text-[12.5px] text-muted">{t("committees.meetingActions.presente")}</p>}
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={start.isPending} onClick={() => start.mutate()}>
            {offDay ? t("committees.meetingActions.startAnyway") : t("committees.seduta.startConfirm")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("committees.seduta.nonOra")}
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
        aria-label={t("committees.seduta.cancelConfirm")}
        onSubmit={(e) => {
          e.preventDefault();
          cancel.mutate();
        }}
      >
        <p className="m-0">{t("committees.seduta.cancelQuestion")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("committees.seduta.cancelWhy")}</span>
          <textarea
            className="field min-h-14"
            required
            maxLength={2000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          <span className="text-[12px] text-muted">{t("committees.seduta.cancelHelp")}</span>
        </label>
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-danger" disabled={cancel.isPending || reason.trim() === ""}>
            {t("committees.seduta.cancelConfirm")}
          </button>
          <button type="button" className="btn" onClick={() => setMode("")}>
            {t("committees.seduta.doNotCancel")}
          </button>
        </div>
        <ErrorNote error={cancel.error} />
      </form>
    );
  return null;
}

/** Perché, chi e quando: sotto «Seduta annullata». */
export function MeetingCancelled({ m }: { m: MeetingMore }) {
  const t = useT();
  if (!m.cancel_reason) return null;
  return (
    <p className="m-0 max-w-2xl text-[13px] break-words">
      {t("committees.seduta.annullata", {
        when: m.cancelled_at ? fmtDate(m.cancelled_at) : "—",
        by: m.cancelled_by ?? "—",
        reason: m.cancel_reason,
      })}
    </p>
  );
}
