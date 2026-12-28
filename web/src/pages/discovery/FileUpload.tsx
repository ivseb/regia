import { useState } from "react";
import type { SourceKind } from "../../api/discoveryNotebookApi";
import { ErrorNote } from "../../components/ui";
import type { Desk } from "./model";
import { useN, useUpload } from "./notebook";

/** I tipi di file da cui Regia sa ricavare il testo. */
export const fileTypes = ".docx,.pdf,.txt,.md,.vtt";

/** Carica uno o più file, uno alla volta: se uno non si legge, gli altri restano caricati. */
export function FileUpload({
  d,
  kind,
  shared,
  meeting,
  done,
}: {
  d: Desk;
  kind: SourceKind;
  shared: boolean;
  meeting?: string;
  done?: (ids: string[]) => void;
}) {
  const t = useN();
  const upload = useUpload(d);
  const [rows, set] = useState<{ name: string; state: "busy" | "done" | "duplicate" | "error"; error?: unknown }[]>([]);
  async function send(files: File[]) {
    const ids: string[] = [];
    set([]);
    for (const file of files) {
      const name = file.name;
      const mark = (state: "done" | "duplicate" | "error", error?: unknown) =>
        set((old) => [...old.filter((r) => r.state !== "busy"), { name, state, error }]);
      set((old) => [...old, { name, state: "busy" }]);
      try {
        const r = await upload.mutateAsync({ file, kind, private: !shared, meeting });
        ids.push(r.id);
        mark(r.duplicate ? "duplicate" : "done");
      } catch (error) {
        mark("error", error);
      }
    }
    if (ids.length === files.length) done?.(ids);
  }
  return (
    <div className="ds-stack">
      <label>
        {t("file.choose")}
        <input
          type="file"
          multiple
          accept={fileTypes}
          disabled={upload.isPending}
          onChange={(ev) => {
            const files = [...(ev.target.files ?? [])];
            ev.target.value = "";
            if (files.length) void send(files);
          }}
        />
      </label>
      <small>{t("file.formats")}</small>
      {rows.map((r, i) => (
        <div key={i} role={r.state === "error" ? "alert" : "status"}>
          {r.state === "error" ? (
            <>
              <strong>{r.name}</strong>
              <ErrorNote error={r.error} />
            </>
          ) : (
            t(`file.${r.state}`, { name: r.name })
          )}
        </div>
      ))}
    </div>
  );
}
