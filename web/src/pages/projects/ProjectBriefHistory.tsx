import { useQuery } from "@tanstack/react-query";
import { projectBriefApi, type ProjectDoc, type Passage } from "../../api/projectBriefApi";
import { useT } from "../../i18n/react";
import { ErrorNote, date } from "../../components/ui";
import { BriefEntry } from "../brief/BriefEntry";

export function Excerpts({ lines }: { lines: Passage[] }) {
  const t = useT();
  return (
    <details className="my-2">
      <summary className="cursor-pointer font-semibold text-accent">
        {t("work.br.p.sources", { n: lines.length })}
      </summary>
      {lines.map((l) => (
        <p key={l.id}>
          <strong>{t("work.br.source", { id: l.id })}</strong> · {l.text}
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
              <strong>{[t("work.br.requirements"), t("work.br.note"), t("work.br.questions")][i]}</strong>
              <ul>
                {rows.map((r, j) => (
                  <li key={j} className="mb-1">
                    {r.text} {r.test} · {t("work.br.source", { id: r.ref })}{" "}
                    {r.key && t("work.br.p.created", { key: r.key })}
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
    queryFn: () => projectBriefApi.history(refKey),
  });
  return (
    <>
      {history.data?.edit && <BriefEntry project={{ ref: refKey }} />}
      <ErrorNote error={history.error} />
      {!!history.data?.items?.length && (
        <div className="rounded-xl border border-hair p-4 [overflow-wrap:anywhere]">
          <h3 className="mt-0 text-[16px]">{t("work.br.p.history")}</h3>
          {history.data.items.map((row) => (
            <details key={row.revision} className="border-t border-hair py-2">
              <summary className="cursor-pointer">
                {t("work.br.p.version", { n: row.revision })} · {t(`work.br.p.${row.document.kind}`)} · {row.who} ·{" "}
                {date(row.when.slice(0, 10))}
              </summary>
              <PriorDoc doc={row.document} />
            </details>
          ))}
          {history.data.items.length === 25 && <p className="text-muted">{t("work.br.p.more")}</p>}
        </div>
      )}
    </>
  );
}
