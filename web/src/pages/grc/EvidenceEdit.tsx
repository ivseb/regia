// Correggere un'evidenza: titolo, «vale per», validità, controlli e collegamento, finché è una
// bozza o è scaduta. Una già approvata e firmata non si tocca: la pagina lo dice e indica come si rimedia.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { tr, type Key } from "../../i18n/core";
import { ErrorNote } from "../../components/ui";
import { grcApi, type EvidenceView } from "../../api/grcApi";
import { ScopeTargetSelect } from "./ComplianceSections";

const day = (iso: string | null | undefined) => (iso ? iso.slice(0, 10) : "");

export function EditEvidence({ e, refKey, onClose }: { e: EvidenceView; refKey: string; onClose: () => void }) {
  const qc = useQueryClient();
  const expired = e.status === "expired";
  const [title, setTitle] = useState(e.title);
  const [note, setNote] = useState(e.note);
  const [url, setUrl] = useState(e.url);
  const [page, setPage] = useState(e.page?.id ?? "");
  const [scope, setScope] = useState<string>(e.scope.kind);
  const [target, setTarget] = useState(e.scope.id ?? "");
  const [from, setFrom] = useState(day(e.valid_from));
  const [until, setUntil] = useState(expired ? "" : day(e.valid_until));
  const [controls, setControls] = useState<string[]>(e.linked_controls.map((c) => c.id));
  const m = useMutation({
    mutationFn: () =>
      grcApi.updateEvidence(refKey, {
        title: title.trim(),
        note,
        ...(e.kind === "link" ? { url: url.trim() } : {}),
        ...(e.kind === "knowledge_page" && page ? { page } : {}),
        scope,
        target: scope === "tenant" ? "" : target,
        valid_from: from,
        valid_until: until,
        controls,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["grc"] });
      void qc.invalidateQueries({ queryKey: ["element"] });
      onClose();
    },
  });
  const missing =
    !title.trim() ||
    controls.length === 0 ||
    (scope !== "tenant" && !target) ||
    (e.kind === "link" && !url.trim()) ||
    (e.kind === "knowledge_page" && !page && !e.page_restricted);
  return (
    <form
      className="grid grid-cols-1 gap-2 border-y border-hair py-3 md:grid-cols-2"
      data-testid="modifica-evidenza"
      onSubmit={(ev) => {
        ev.preventDefault();
        if (!missing) m.mutate();
      }}
    >
      {expired && (
        <p className="m-0 text-[12.5px] text-muted md:col-span-2">{tr("manageable.evidenza.overdue_text")}</p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.compliance.titolo")}</span>
        <input className="field" required value={title} onChange={(ev) => setTitle(ev.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.compliance.controlli")}</span>
        <EntitySelect
          kind="element"
          types={["control"]}
          multiple
          className="field"
          value={controls}
          onChange={setControls}
          aria-label={tr("governance.compliance.controlli")}
        />
      </label>
      {e.kind === "link" && (
        <label className="flex flex-col gap-1 md:col-span-2">
          <span className="label text-muted">{tr("governance.compliancesections.indirizzo")}</span>
          <input
            className="field"
            type="url"
            required
            value={url}
            onChange={(ev) => setUrl(ev.target.value)}
            placeholder="https://"
          />
        </label>
      )}
      {e.kind === "knowledge_page" && (
        <label className="flex flex-col gap-1 md:col-span-2">
          <span className="label text-muted">{tr("selectors.evidenza.pagina")}</span>
          <EntitySelect
            kind="element"
            types={["page"]}
            memory="pagina-evidenza"
            required={!e.page_restricted}
            value={page}
            onChange={setPage}
            hints={e.page ? { [e.page.id]: `${e.page.key} ${e.page.title}` } : undefined}
            placeholder={e.page_restricted ? tr("projects.restricted") : tr("selectors.evidenza.searchPage")}
          />
        </label>
      )}
      <label className="flex flex-col gap-1 md:col-span-2">
        <span className="label text-muted">{tr("governance.compliancesections.nota")}</span>
        <textarea
          className="field min-h-[56px]"
          required={e.kind === "note"}
          value={note}
          onChange={(ev) => setNote(ev.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.compliancesections.vale_per")}</span>
        <Select
          className="field"
          value={scope}
          onChange={(ev) => {
            setScope(ev.target.value);
            setTarget("");
          }}
        >
          <option value="tenant">{tr("governance.compliancesections.whole_organization")}</option>
          <option value="application">{tr("governance.compliancesections.an_application")}</option>
          <option value="process">{tr("governance.compliancesections.a_process")}</option>
          <option value="legal_entity">{tr("governance.compliancesections.a_legal_entity")}</option>
        </Select>
      </label>
      {scope !== "tenant" ? (
        <label className="flex flex-col gap-1">
          <span className="label text-muted">{tr(`selectors.evidenza.perimetro.${scope}` as Key)}</span>
          <ScopeTargetSelect scope={scope} value={target} onChange={setTarget} />
        </label>
      ) : (
        <span />
      )}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("manageable.evidenza.valid_from")}</span>
        <input className="field" type="date" value={from} onChange={(ev) => setFrom(ev.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{tr("governance.compliancesections.valid_until_empty_the")}</span>
        <input className="field" type="date" value={until} onChange={(ev) => setUntil(ev.target.value)} />
      </label>
      <ErrorNote error={m.error} />
      <div className="flex flex-wrap gap-2 md:col-span-2">
        <button className="btn btn-primary touch-44" disabled={m.isPending || missing}>
          {expired ? tr("manageable.evidenza.save_draft") : tr("manageable.salva")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
    </form>
  );
}
