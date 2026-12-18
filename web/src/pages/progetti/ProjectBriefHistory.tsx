import { useQuery } from "@tanstack/react-query";
import { call } from "../../api";
import type { Passage } from "../../brief";
import { useT } from "../../i18n/react";
import { ErrorNote, date } from "../../ui";
import { BriefEntry } from "../BriefEntry";

export const kinds = ["br", "analysis", "minutes", "test", "other"] as const;
export type Row = { ref: number; text: string; test?: string; application?: string; create?: boolean; key?: string };
export type ProjectDoc = {
  verifier?: string;
  title: string;
  summary: string;
  kind: (typeof kinds)[number];
  phase: string;
  origin: string;
  sources: Passage[];
  requirements: Row[];
  systems: Row[];
  questions: Row[];
};
type Version = { revision: number; when: string; who: string; document: ProjectDoc };

export function Excerpts({ lines }: { lines: Passage[] }) {
  const t = useT();
  return (
    <details className="my-2">
      <summary className="cursor-pointer font-semibold text-accent">
        {t("lavoro.br.p.sources", { n: lines.length })}
      </summary>
      {lines.map((l) => (
        <p key={l.id}>
          <strong>{t("lavoro.br.source", { id: l.id })}</strong> · {l.text}
        </p>
      ))}
    </details>
  );
}

export function PriorDoc({ doc }: { doc: ProjectDoc }) {
  const t = useT();
  return (
    <div className="my-2 text-[14px]">
      <strong>{doc.title}</strong>
      <p>{[doc.phase, doc.origin].filter(Boolean).join(" · ")}</p>
      <p className="whitespace-pre-line">{doc.summary}</p>
      {[doc.requirements, doc.systems, doc.questions].map(
        (rows, i) =>
          rows.length > 0 && (
            <div key={i}>
              <strong>{[t("lavoro.br.requirements"), t("lavoro.br.note"), t("lavoro.br.questions")][i]}</strong>
              <ul>
                {rows.map((r, j) => (
                  <li key={j} className="mb-1">
                    {r.text} {r.test} · {t("lavoro.br.source", { id: r.ref })}{" "}
                    {r.key && t("lavoro.br.p.created", { key: r.key })}
                  </li>
                ))}
              </ul>
            </div>
          ),
      )}
      <Excerpts lines={doc.sources} />
    </div>
  );
}

export function ProjectBriefHistory({ refKey }: { refKey: string }) {
  const t = useT();
  const history = useQuery({
    queryKey: ["brief-history", refKey],
    queryFn: () =>
      call<{ items: Version[] | null; edit: boolean }>("GET", "/projects/" + encodeURIComponent(refKey) + "/briefs"),
  });
  return (
    <>
      {history.data?.edit && <BriefEntry project={{ ref: refKey }} />}
      <ErrorNote error={history.error} />
      {!!history.data?.items?.length && (
        <div className="rounded-xl border border-hair p-4 [overflow-wrap:anywhere]">
          <h3 className="mt-0 text-[16px]">{t("lavoro.br.p.history")}</h3>
          {history.data.items.map((row) => (
            <details key={row.revision} className="border-t border-hair py-2">
              <summary className="cursor-pointer">
                {t("lavoro.br.p.version", { n: row.revision })} · {t(`lavoro.br.p.${row.document.kind}`)} · {row.who} ·{" "}
                {date(row.when.slice(0, 10))}
              </summary>
              <PriorDoc doc={row.document} />
            </details>
          ))}
          {history.data.items.length === 25 && <p className="text-muted">{t("lavoro.br.p.more")}</p>}
        </div>
      )}
    </>
  );
}
