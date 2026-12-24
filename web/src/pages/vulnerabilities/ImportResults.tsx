// Importare i fogli Excel di Checkmarx: si scelgono i file, si vede che cosa c'è dentro e dove va, si conferma.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { resultsImportApi, type ResultPart, type ResultsPreview } from "../../api/resultsImportApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";
import { kindName } from "./FindingKind";

const KIND = { sca: "library", containers: "image", config: "config", secrets: "secret", code: "code" } as const;

const keyOf = (p: ResultPart) => `${p.project}\n${p.branch}`;

/** Il pulsante e il suo dialogo; `onDone` riceve la frase che dice che cosa è entrato. */
export function ImportResults({ onDone }: { onDone: (message: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn" data-testid="importa-risultati" onClick={() => setOpen(true)}>
        {t("findings.import.open")}
      </button>
      {open && (
        <ImportDialog
          onClose={() => setOpen(false)}
          onDone={(m) => {
            setOpen(false);
            onDone(m);
          }}
        />
      )}
    </>
  );
}

function ImportDialog({ onClose, onDone }: { onClose: () => void; onDone: (message: string) => void }) {
  const t = useT();
  const [files, setFiles] = useState<File[]>([]);
  const preview = useMutation({ mutationFn: resultsImportApi.preview });
  const pick = (list: FileList | null) => {
    const chosen = Array.from(list ?? []);
    setFiles(chosen);
    preview.reset();
    if (chosen.length > 0) preview.mutate(chosen);
  };
  return (
    <Dialog title={t("findings.import.title")} onClose={onClose} wide>
      <div className="flex min-w-0 flex-col gap-4">
        <label className="flex flex-col gap-1">
          <span>{t("findings.import.files")}</span>
          <input
            type="file"
            multiple
            accept=".xlsx"
            className="field"
            data-testid="importa-file"
            onChange={(e) => pick(e.target.files)}
          />
          <span className="text-[13px] text-muted">{t("findings.import.filesHint")}</span>
        </label>
        {preview.isPending && <Loading rows={3} />}
        <ErrorNote error={preview.error} />
        {preview.data && (
          <Parts key={files.map((f) => f.name).join("|")} files={files} data={preview.data} onDone={onDone} />
        )}
      </div>
    </Dialog>
  );
}

function Parts({ files, data, onDone }: { files: File[]; data: ResultsPreview; onDone: (message: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  // Le parti che Regia non conosce si propongono solo a chi può crearle.
  const [chosen, setChosen] = useState(
    () => new Set(data.parts.filter((p) => p.latest && (belongs(p) || data.can_create)).map(keyOf)),
  );
  const [names, setNames] = useState<Record<string, string>>({});
  const [application, setApplication] = useState("");
  const nameOf = (p: ResultPart) => names[keyOf(p)] ?? p.service;
  const picked = data.parts.filter((p) => chosen.has(keyOf(p)));
  const fresh = picked.some((p) => !belongs(p));
  const toggle = (p: ResultPart) =>
    setChosen((old) => {
      const next = new Set(old);
      if (next.delete(keyOf(p))) return next;
      // Di un progetto si importa un ramo solo: due finirebbero nella stessa parte.
      for (const other of data.parts) if (other.project === p.project) next.delete(keyOf(other));
      return next.add(keyOf(p));
    });
  const save = useMutation({
    mutationFn: () =>
      resultsImportApi.save(
        files,
        picked.map((p) => ({
          project: p.project,
          branch: p.branch,
          service: nameOf(p).trim(),
          application: belongs(p) ? "" : application,
        })),
      ),
    onSuccess: (r) => {
      void qc.invalidateQueries(); // cambiano elenco, azioni, mappa e grafici
      onDone(
        r.problems === 0 && r.unchanged > 0
          ? t("findings.import.already")
          : t("findings.import.done", { count: r.problems }),
      );
    },
  });
  const ready = picked.length > 0 && (!fresh || application !== "") && picked.every((p) => nameOf(p).trim() !== "");
  return (
    <form
      className="flex min-w-0 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) save.mutate();
      }}
    >
      {data.problems.map((p) => (
        <p key={p.sheet + p.code} role="note" className="m-0 border-l-2 border-flag pl-3">
          {t(`findings.import.problem.${p.code}`, { sheet: p.sheet, count: p.rows })}
        </p>
      ))}
      <ul className="m-0 flex list-none flex-col p-0" data-testid="importa-parti">
        {data.parts.map((p) => (
          <Part
            key={keyOf(p)}
            p={p}
            checked={chosen.has(keyOf(p))}
            disabled={!belongs(p) && !data.can_create}
            name={nameOf(p)}
            onToggle={() => toggle(p)}
            onName={(v) => setNames((old) => ({ ...old, [keyOf(p)]: v }))}
          />
        ))}
      </ul>
      {fresh && (
        <div className="flex flex-col gap-1">
          <span>{t("findings.import.application")}</span>
          <EntitySelect
            kind="application"
            aria-label={t("findings.import.application")}
            className="field max-w-xl"
            value={application}
            onChange={setApplication}
            noneLabel={t("findings.choose")}
          />
        </div>
      )}
      <p className="m-0 text-[13px] text-muted">{t("findings.import.replaces")}</p>
      <ErrorNote error={save.error} />
      <div>
        <button className="btn btn-primary" disabled={!ready || save.isPending}>
          {t("findings.import.save", { count: picked.length })}
        </button>
      </div>
    </form>
  );
}

const belongs = (p: ResultPart) => p.known && p.application_id !== "";

function Part(props: {
  p: ResultPart;
  checked: boolean;
  disabled: boolean;
  name: string;
  onToggle: () => void;
  onName: (v: string) => void;
}) {
  const t = useT();
  const { p, checked, disabled, name } = props;
  const sum = (k: "critical" | "high") => p.counts.reduce((n, c) => n + c[k], 0);
  return (
    <li className="flex min-w-0 flex-col gap-1.5 border-b border-hair py-3" data-testid="importa-parte">
      <label className="flex min-w-0 items-start gap-2.5">
        <input type="checkbox" className="mt-1" checked={checked} disabled={disabled} onChange={props.onToggle} />
        <span className="flex min-w-0 flex-col gap-0.5">
          <strong className="[overflow-wrap:anywhere]">{p.project}</strong>
          <span className="text-[13px] text-muted">
            {p.branch && t("findings.import.branch", { branch: p.branch }) + " · "}
            {t("findings.import.scanned", { date: giorno(p.scanned_at) })}
            {p.version && " · " + t("findings.import.version", { version: p.version })}
          </span>
          <span>
            {p.counts.map((c) => `${kindName(KIND[c.kind])}: ${c.total}`).join(" · ")}
            {sum("critical") > 0 && (
              <strong className="text-danger"> · {t("findings.import.critical", { count: sum("critical") })}</strong>
            )}
            {sum("high") > 0 && <span> · {t("findings.import.high", { count: sum("high") })}</span>}
          </span>
        </span>
      </label>
      <div className="pl-[34px]">
        {belongs(p) && <span>{t("findings.import.goesTo", { application: p.application, service: p.service })}</span>}
        {!belongs(p) && disabled && <span className="text-muted">{t("findings.import.cannotCreate")}</span>}
        {!belongs(p) && !disabled && checked && (
          <label className="flex max-w-md flex-col gap-1">
            <span className="text-[13px]">{t("findings.import.newPart")}</span>
            <input
              className="field"
              value={name}
              maxLength={200}
              autoComplete="off"
              onChange={(e) => props.onName(e.target.value)}
            />
          </label>
        )}
      </div>
    </li>
  );
}
