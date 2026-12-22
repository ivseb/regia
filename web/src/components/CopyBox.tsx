import { useState, type ReactNode } from "react";
import { useT } from "../i18n/react";

/** Valore da copiare una volta sola (link monouso, segreto, codici di recupero). */
export function CopyBox({
  title,
  value,
  note,
  onDone,
}: {
  title: string;
  value: string;
  note?: ReactNode;
  onDone?: () => void;
}) {
  const t = useT();
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  }
  return (
    <div role="status" className="flex flex-col gap-2 border-l-2 border-accent bg-sel px-4 py-3">
      <span className="font-semibold">{title}</span>
      <code className="block select-all break-all whitespace-pre-wrap font-mono text-[12.5px]">{value}</code>
      {note && <span className="text-[12.5px] text-muted">{note}</span>}
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary py-1.5" onClick={copy}>
          {copied ? t("common.copied") : t("common.copy")}
        </button>
        {onDone && (
          <button type="button" className="btn py-1.5" onClick={onDone}>
            {t("common.done")}
          </button>
        )}
      </div>
    </div>
  );
}
