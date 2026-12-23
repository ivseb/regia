// «Il pezzo da incollare nella tua pipeline»: per il sistema di CI scelto, il minimo che lancia
// `regia-ci scan` (SBOM e vulnerabilità), coerente con gli esempi di ci/ nel repository. L'indirizzo
// di Regia è già quello della pagina; il token non compare mai: solo il riferimento al segreto.
import { useEffect, useRef, useState } from "react";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import {
  firstSystem,
  piece,
  PIPELINE_DOCS,
  rememberSystem,
  SYSTEMS,
  TRIED,
  type System,
} from "../../lib/pipelinePieces";

/** La scelta del sistema, il pezzo e il pulsante «Copia». */
export function PipelineSnippet({ kind, servizio }: { kind: string; servizio: string }) {
  const [k, setK] = useState<System>(() => firstSystem(kind));
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const url = window.location.origin;
  const codice = piece(k, url, servizio);
  const nome = (s: { k: System; name: string | null }) =>
    s.name ?? tr(s.k === "altro" ? "prepare.piece.sistema.altro" : "prepare.piece.sistema.curl");
  const chosen = SYSTEMS.find((s) => s.k === k)!;
  const cambia = (v: System) => {
    setK(v);
    rememberSystem(v);
  };
  const duplicate = () => {
    void navigator.clipboard?.writeText(codice).then(() => {
      setCopied(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 2000);
    });
  };
  return (
    <div className="flex flex-col gap-2" data-testid="pezzo-pipeline">
      <p className="m-0 font-semibold">{tr("prepare.piece.titolo")}</p>
      <p className="m-0 text-muted">{tr("prepare.piece.intro")}</p>
      <div className="flex flex-wrap items-end gap-x-3 gap-y-2">
        <label className="flex min-w-[220px] flex-col gap-1">
          <span className="label text-muted">{tr("prepare.piece.sistema")}</span>
          <Select
            className="field min-h-11 py-1.5"
            value={k}
            onChange={(e) => cambia(e.target.value as System)}
            data-testid="pezzo-sistema"
          >
            {SYSTEMS.map((s) => (
              <option key={s.k} value={s.k}>
                {nome(s)}
              </option>
            ))}
          </Select>
        </label>
        <button type="button" className="btn min-h-11" onClick={duplicate} data-testid="pezzo-copia">
          {tr("prepare.piece.copy")}
        </button>
        <span role="status" aria-live="polite" className="text-[12.5px] text-muted">
          {copied ? tr("prepare.piece.copiato") : ""}
        </span>
      </div>
      <pre
        className="m-0 max-w-full overflow-x-auto border border-hair px-2 py-1.5 font-mono text-[11.5px]"
        tabIndex={0}
        data-testid="pezzo-codice"
      >
        {codice}
      </pre>
      {!TRIED.includes(k) && k !== "curl" && (
        <p className="m-0 text-muted">{tr("prepare.piece.not_tested", { sistema: nome(chosen) })}</p>
      )}
      <p className="m-0 text-muted">{tr("prepare.piece.token")}</p>
      <p className="m-0">
        <a href={PIPELINE_DOCS} target="_blank" rel="noreferrer noopener" className="text-accent underline">
          {tr("prepare.piece.guida")}
        </a>
      </p>
    </div>
  );
}
