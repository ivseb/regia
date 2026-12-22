// Correggere un incarico di audit aperto: titolo, periodo, controlli, applicazioni, nota.
// I controlli con campioni, esami, richieste o rilievi non si tolgono (il server risponde con il perché).
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { auditApi, type EngagementDetail } from "../../api/auditApi";
import { useRefreshAudit } from "./AuditPanels";
import { tr } from "../../i18n/core";

export function EditAssignment({ eng, onClose }: { eng: EngagementDetail; onClose: () => void }) {
  const refresh = useRefreshAudit();
  const [title, setTitle] = useState(eng.title);
  const [from, setFrom] = useState(eng.period_from);
  const [to, setTo] = useState(eng.period_to);
  const [note, setNote] = useState(eng.note);
  const [changeControls, setChangeControls] = useState(false);
  const [controls, setControls] = useState<string[]>(eng.control_list.map((c) => c.id));
  const [apps, setApps] = useState<string[]>(eng.apps.map((a) => a.id));
  const [appsTouched, setAppsTouched] = useState(false);
  const hints = Object.fromEntries([...eng.control_list, ...eng.apps].map((x) => [x.id, `${x.key} ${x.title}`]));
  const m = useMutation({
    mutationFn: () =>
      auditApi.update(eng.id, {
        title: title.trim(),
        period_from: from,
        period_to: to,
        note,
        ...(changeControls ? { controls } : {}),
        ...(appsTouched ? { apps } : {}),
      }),
    onSuccess: () => {
      refresh();
      onClose();
    },
  });
  return (
    <form
      className="flex max-w-[640px] flex-col gap-3 border-y border-hair py-3"
      aria-label={tr("manageable.audit.modifica")}
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
      data-testid="modifica-incarico"
    >
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.auditor.new_name")}</span>
        <input className="field" required maxLength={200} value={title} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label text-muted">{tr("governance.auditor.new_from")}</span>
          <input className="field" type="date" required value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label text-muted">{tr("governance.auditor.new_to")}</span>
          <input className="field" type="date" required value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
      </div>
      <div className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.auditor.new_controls")}</span>
        {changeControls ? (
          <>
            <EntitySelect
              kind="element"
              types={["control"]}
              multiple
              className="field"
              value={controls}
              onChange={setControls}
              hints={hints}
              aria-label={tr("governance.auditor.new_controls")}
            />
            <span className="text-[12px] text-muted">{tr("manageable.audit.controls_help")}</span>
          </>
        ) : (
          <button
            type="button"
            className="touch-44 self-start text-[12.5px] text-accent underline"
            onClick={() => setChangeControls(true)}
          >
            {tr("manageable.audit.change_controls", { count: eng.controls })}
          </button>
        )}
      </div>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.auditor.new_apps")}</span>
        <EntitySelect
          kind="application"
          multiple
          className="field"
          value={apps}
          hints={hints}
          onChange={(v) => {
            setApps(v);
            setAppsTouched(true);
          }}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.auditor.new_note")}</span>
        <textarea className="field" rows={2} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <ErrorNote error={m.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={m.isPending || !title.trim()}>
          {tr("manageable.salva")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {tr("governance.auditor.cancel")}
        </button>
      </div>
    </form>
  );
}
