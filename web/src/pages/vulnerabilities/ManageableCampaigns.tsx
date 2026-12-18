// Campagne e ricette che si cambiano dove si leggono: modifica di titolo, scadenza e
// responsabile di una campagna aperta; elenco delle ricette con «Modifica» e «Togli».
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { ErrorNote } from "../../ui";
import { Dialog } from "../work-ui";
import { vulnApi } from "../../vulnApi";
import { campaignApi, type CampaignDetail, type Recipe } from "../../vulnCampaignApi";
import { STRADE, dataOraLocale } from "../../vulnCampaign";
import { STRADA } from "./VulnCampaigns";

function useRicarica() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-campaigns"] });
  };
}

/** «Modifica» di una campagna aperta: titolo, scadenza, responsabile. CVE e pacchetto restano (vedi il testo). */
export function ModificaCampagna({
  d,
  onClose,
  onDone,
}: {
  d: CampaignDetail;
  onClose: () => void;
  onDone: (m: string) => void;
}) {
  const ricarica = useRicarica();
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config, staleTime: 60_000 });
  const [title, setTitle] = useState(d.title);
  const due0 = dataOraLocale(d.due_at);
  const [due, setDue] = useState(due0);
  const [owner, setOwner] = useState(d.owner_id ?? "");
  const m = useMutation({
    mutationFn: () => {
      const b: { title?: string; due_at?: string; owner?: string } = {};
      if (title.trim() !== d.title) b.title = title.trim();
      if (due !== due0) b.due_at = new Date(due).toISOString();
      if (owner && owner !== (d.owner_id ?? "")) b.owner = owner;
      return campaignApi.update(d.id, b);
    },
    onSuccess: (r) => {
      ricarica();
      onDone(tr("manageable.cmp.fatto", { code: r.code }));
    },
  });
  return (
    <Dialog title={tr("manageable.cmp.titolo", { code: d.code })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (title.trim() && due) m.mutate();
        }}
        data-testid="modifica-campagna"
      >
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.cmp.apri.nome")}</span>
          <input className="field" required maxLength={200} value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.scadenza")}</span>
            <input
              className="field"
              type="datetime-local"
              required
              value={due}
              onChange={(e) => setDue(e.target.value)}
            />
            {d.reference_due_at && Date.parse(due) > Date.parse(d.reference_due_at) && (
              <span className="text-flag">{tr("cveOps.later")}</span>
            )}
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.responsabile")}</span>
            <Select className="field" value={owner} onChange={(e) => setOwner(e.target.value)}>
              {!d.owner_id && <option value="">—</option>}
              {(cfg.data?.members ?? []).map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <p className="m-0 text-[12.5px] text-muted">{tr("manageable.cmp.soggetto")}</p>
        <ErrorNote error={m.error} />
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary touch-44" disabled={m.isPending || !title.trim() || !due}>
            {tr("manageable.salva")}
          </button>
          <button type="button" className="btn touch-44" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function ModificaRicetta({ r, onClose, onDone }: { r: Recipe; onClose: () => void; onDone: (m: string) => void }) {
  const ricarica = useRicarica();
  const [pkg, setPkg] = useState(r.package);
  const [safe, setSafe] = useState(r.safe_version);
  const [strategy, setStrategy] = useState(r.strategy);
  const [parent, setParent] = useState(r.parent);
  const [notes, setNotes] = useState(r.notes);
  const needsParent = strategy === "parent" || strategy === "override";
  const missing = !pkg.trim() || (needsParent && !parent.trim());
  const m = useMutation({
    mutationFn: () =>
      campaignApi.saveRecipe(r.id, {
        package: pkg.trim(),
        safe_version: safe.trim(),
        strategy,
        parent: parent.trim(),
        notes: notes.trim(),
      }),
    onSuccess: () => {
      ricarica();
      onDone(tr("manageable.ricette.fatto", { code: r.code }));
    },
  });
  return (
    <Dialog title={tr("manageable.ricette.titolo", { code: r.code })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!missing) m.mutate();
        }}
        data-testid="modifica-ricetta"
      >
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cve.col_pacchetto")}</span>
            <input
              className="field font-mono"
              required
              maxLength={300}
              value={pkg}
              onChange={(e) => setPkg(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.ricetta.versione")}</span>
            <input className="field font-mono" maxLength={120} value={safe} onChange={(e) => setSafe(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.ricetta.strada")}</span>
            <Select className="field" value={strategy} onChange={(e) => setStrategy(e.target.value)}>
              {STRADE.map((s) => (
                <option key={s} value={s}>
                  {STRADA[s] ?? s}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.ricetta.padre")}</span>
            <input
              className="field font-mono"
              maxLength={300}
              required={needsParent}
              value={parent}
              onChange={(e) => setParent(e.target.value)}
            />
          </label>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.cmp.ricetta.note")}</span>
          <textarea
            className="field min-h-16"
            maxLength={4000}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
          />
        </label>
        {r.campaigns > 0 && (
          <p className="m-0 text-[12.5px] text-muted">
            {tr("manageable.ricette.usata_modifica", { count: r.campaigns })}
          </p>
        )}
        <ErrorNote error={m.error} />
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary touch-44" disabled={m.isPending || missing}>
            {tr("manageable.salva")}
          </button>
          <button type="button" className="btn touch-44" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function TogliRicetta({ r, onNo, onDone }: { r: Recipe; onNo: () => void; onDone: (m: string) => void }) {
  const ricarica = useRicarica();
  const m = useMutation({
    mutationFn: () => campaignApi.deleteRecipe(r.id),
    onSuccess: () => {
      ricarica();
      onDone(tr("manageable.ricette.tolta", { code: r.code }));
    },
  });
  return (
    <div
      role="alertdialog"
      aria-labelledby={`togli-${r.id}`}
      className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
      data-testid="conferma-togli-ricetta"
    >
      <p id={`togli-${r.id}`} className="m-0 font-semibold">
        {tr("manageable.ricette.togli_titolo", { code: r.code, pkg: r.package })}
      </p>
      <p className="m-0 text-[13px] text-muted">
        {r.campaigns > 0
          ? tr("manageable.ricette.togli_usata", { count: r.campaigns })
          : tr("manageable.ricette.togli_libera")}
      </p>
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary touch-44" disabled={m.isPending} onClick={() => m.mutate()}>
          {tr("manageable.ricette.togli_si")}
        </button>
        <button type="button" className="btn touch-44" onClick={onNo}>
          {tr("manageable.ricette.togli_no")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </div>
  );
}

/** Una riga «Ricette (n)» per chi può gestirle; si apre sull'elenco. Senza ricette o senza permesso non c'è nulla. */
export function RicetteElenco({ onDone }: { onDone: (m: string) => void }) {
  const q = useQuery({ queryKey: ["vuln-campaigns", "recipes", ""], queryFn: () => campaignApi.recipes() });
  const [open, setOpen] = useState(false);
  const [edit, setEdit] = useState<Recipe | null>(null);
  const [del, setDel] = useState<string>("");
  const items = q.data?.items ?? [];
  if (!q.data?.can_manage || items.length === 0) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-1"
      aria-label={tr("manageable.ricette.sezione")}
      data-testid="ricette"
    >
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="touch-44 cursor-pointer self-start border-0 bg-transparent p-0 text-[12.5px] font-semibold text-accent underline"
      >
        {tr("manageable.ricette.riga", { count: items.length })}
      </button>
      {open && (
        <ul className="m-0 flex list-none flex-col border-t border-hair p-0">
          {items.map((r) => (
            <li key={r.id} className="flex flex-col gap-1 border-b border-hair py-2" data-testid="riga-ricetta">
              <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[13px]">
                <span className="font-mono font-semibold text-accent">{r.code}</span>
                <span className="font-medium">
                  {r.package}
                  {r.safe_version ? ` ≥ ${r.safe_version}` : ""}
                </span>
                <span className="text-muted">
                  {STRADA[r.strategy] ?? r.strategy}
                  {r.parent ? ` · ${r.parent}` : ""}
                </span>
                <span className="text-muted">
                  {r.campaigns > 0
                    ? tr("manageable.ricette.usata", { count: r.campaigns })
                    : tr("manageable.ricette.libera")}
                </span>
                <span className="ml-auto flex gap-3">
                  <button
                    type="button"
                    className="touch-44 text-[12.5px] text-accent underline"
                    onClick={() => setEdit(r)}
                  >
                    {tr("manageable.modifica")}
                  </button>
                  <button
                    type="button"
                    className="touch-44 text-[12.5px] text-muted underline hover:text-danger"
                    onClick={() => setDel(r.id)}
                  >
                    {tr("manageable.ricette.togli")}
                  </button>
                </span>
              </div>
              {del === r.id && (
                <TogliRicetta
                  r={r}
                  onNo={() => setDel("")}
                  onDone={(m) => {
                    setDel("");
                    onDone(m);
                  }}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      {edit && (
        <ModificaRicetta
          r={edit}
          onClose={() => setEdit(null)}
          onDone={(m) => {
            setEdit(null);
            onDone(m);
          }}
        />
      )}
    </section>
  );
}
