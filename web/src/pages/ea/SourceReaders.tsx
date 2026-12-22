import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { applicationSourcesApi, type SourceReader } from "../../api/applicationSourcesApi";
import { tr } from "../../i18n/core";
import { useDebounced } from "../../lib/useDebounced";
import { ErrorNote } from "../../components/ui";

export function SourceReaders({
  readers,
  change,
}: {
  readers: SourceReader[];
  change: (list: SourceReader[]) => void;
}) {
  const [text, set] = useState("");
  const value = useDebounced(text.trim());
  const ready = value.length >= 2 && value === text.trim();
  const query = useQuery({
    queryKey: ["source-readers", value],
    queryFn: () => applicationSourcesApi.readers(value),
    enabled: ready,
    gcTime: 0,
    retry: false,
  });
  const choices = query.data?.items?.filter((p) => !readers.some((r) => r.id === p.id && r.kind === p.kind)) ?? [];
  const label = (r: SourceReader) =>
    tr(r.kind === "group" ? "context.source.group" : "context.source.member") + " · " + r.name;
  return (
    <section className="grid min-w-0 gap-2" data-testid="source-readers">
      <small>{tr("context.source.readerHelp")}</small>
      {readers.map((r) => (
        <div key={r.kind + r.id} className="flex flex-wrap items-center gap-2">
          <span className="break-words">{label(r)}</span>
          <button
            type="button"
            className="btn"
            aria-label={tr("context.source.removeReader", { name: r.name })}
            onClick={() => change(readers.filter((x) => x !== r))}
          >
            ×
          </button>
        </div>
      ))}
      {readers.length >= 100 ? (
        <small>{tr("context.source.readerLimit")}</small>
      ) : (
        <>
          <label>
            {tr("context.source.readerSearch")}
            <input
              type="search"
              autoComplete="off"
              className="field"
              value={text}
              onChange={(e) => set(e.target.value)}
            />
          </label>
          {ready && query.isError && <ErrorNote error={query.error} />}
          {ready && query.isSuccess && (
            <div className="flex flex-wrap gap-2">
              {choices.map((r) => (
                <button
                  type="button"
                  key={r.kind + r.id}
                  className="btn"
                  onClick={() => {
                    change([...readers, r]);
                    set("");
                  }}
                >
                  + {label(r)}
                </button>
              ))}
              {!choices.length && <small>{tr("context.source.noReader")}</small>}
              {query.data.more && <small>{tr("context.source.moreReaders")}</small>}
            </div>
          )}
        </>
      )}
    </section>
  );
}
