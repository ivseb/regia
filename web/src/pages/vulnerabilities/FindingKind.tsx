// Ciò che cambia da un tipo di problema all'altro: un segreto si revoca, una configurazione si corregge in un punto, un
// pacchetto dell'immagine di base si aggiorna con l'immagine. Il filtro, la riga dell'elenco e il dettaglio.
import type { ReactNode } from "react";
import { Select } from "../../components/select";
import { lookup, tr } from "../../i18n/core";
import type { FindingKind, Item } from "../../api/vulnApi";

const KINDS: FindingKind[] = ["library", "image", "secret", "code", "config", "license", "manual"];
export const isKind = (v: unknown): v is FindingKind => KINDS.some((k) => k === v);
export const kindName = (k: string): string => lookup(`vulnerabilities.kind.${k}`) ?? k;

export function KindFilter({ value, onChange }: { value: FindingKind | ""; onChange: (k: FindingKind | "") => void }) {
  return (
    <label className="flex flex-col gap-1">
      <span className="label text-muted">{tr("vulnerabilities.kind.label")}</span>
      <Select
        className="field py-1.5"
        value={value}
        onChange={(e) => onChange(isKind(e.target.value) ? e.target.value : "")}
      >
        <option value="">{tr("vulnerabilities.kind.all")}</option>
        {KINDS.map((k) => (
          <option key={k} value={k}>
            {kindName(k)}
          </option>
        ))}
      </Select>
    </label>
  );
}

/** Un rilievo del codice: non ha una versione da aggiornare. */
export const inCode = (it: Pick<Item, "category">): boolean => !!it.category && it.category !== "vulnerability";
export const placeText = (p: { file?: string; line?: number }): string =>
  p.file ? (p.line ? `${p.file}:${p.line}` : p.file) : "";

export function Validity({ v }: { v: string }) {
  if (v !== "valid" && v !== "invalid" && v !== "unknown") return null;
  return (
    <span className={v === "valid" ? "font-semibold text-danger" : "text-muted"} data-testid="validita" data-v={v}>
      {tr(`vulnerabilities.validity.${v}`)}
    </span>
  );
}

/** Nella riga dell'elenco: di che cosa si parla e dove sta, al posto di pacchetto e versione. */
export function CodeFindingLine({ it }: { it: Item }) {
  return (
    <span className="block min-w-0 text-[12.5px]">
      <span className="block font-medium [overflow-wrap:anywhere]">{it.package}</span>
      <span className="block font-mono text-muted [overflow-wrap:anywhere]">{placeText(it)}</span>
      <span className="flex flex-wrap gap-x-2">
        <span className="text-muted">{kindName(it.category ?? "")}</span>
        {it.validity && <Validity v={it.validity} />}
      </span>
      {it.test && it.validity !== "valid" && (
        <span className="block text-muted">{tr("vulnerabilities.kind.test")}</span>
      )}
    </span>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col">
      <dt className="label text-muted">{label}</dt>
      <dd className="m-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

/** Nel dettaglio: che cosa c'è, che cosa serve e che cosa fare. */
export function FindingFacts({ it }: { it: Item }) {
  const tool = it.tool_state ? lookup(`vulnerabilities.kind.tool.${it.tool_state}`) : undefined;
  if (!inCode(it) && !it.base_image && !tool) return null;
  const v = it.validity === "valid" || it.validity === "invalid" ? it.validity : "unknown";
  return (
    <dl className="m-0 flex flex-col gap-2" data-testid="rilievo-tipo">
      {it.base_image && (
        <Fact label={tr("vulnerabilities.kind.base_image")}>
          <b className="font-mono">{it.base_image}</b>{" "}
          {!!it.image_files?.length &&
            tr("vulnerabilities.kind.base_image.files", { files: it.image_files.join(", ") })}
          <span className="block text-muted">{tr("vulnerabilities.kind.base_image.only")}</span>
        </Fact>
      )}
      {inCode(it) && it.file && (
        <Fact label={tr("vulnerabilities.kind.where")}>
          <span className="font-mono">{placeText(it)}</span>
        </Fact>
      )}
      {it.category === "secret" && (
        <Fact label={tr(`vulnerabilities.validity.${v}`)}>
          {tr(it.test && v !== "valid" ? "vulnerabilities.kind.test.do" : `vulnerabilities.validity.${v}.do`)}
        </Fact>
      )}
      {it.expected && <Fact label={tr("vulnerabilities.kind.expected")}>{it.expected}</Fact>}
      {it.actual && (
        <Fact label={tr("vulnerabilities.kind.actual")}>
          <span className="font-mono text-[12.5px]">{it.actual}</span>
        </Fact>
      )}
      {(it.platform || it.group) && (
        <Fact label={tr("vulnerabilities.kind.platform")}>{[it.platform, it.group].filter(Boolean).join(", ")}</Fact>
      )}
      {tool && <div className="text-muted">{tool}</div>}
    </dl>
  );
}
