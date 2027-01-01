import { Link } from "@tanstack/react-router";
import type { Outcome, ProjectDoc } from "../../api/projectBriefApi";
import { useT } from "../../i18n/react";
import { PriorDoc } from "./ProjectBriefHistory";

function Delta({ before, after }: { before: ProjectDoc; after: ProjectDoc }) {
  const t = useT();
  const diff = (a: ProjectDoc, b: ProjectDoc) => a.sources.filter((x) => !b.sources.some((y) => x.text === y.text));
  const added = diff(after, before),
    missing = diff(before, after);
  return (
    <div className="mt-3 border-t border-rule pt-3">
      <strong>{t("work.br.p.diff")}</strong>
      <p>{t(added.length + missing.length ? "work.br.p.diffHelp" : "work.br.p.unchanged")}</p>
      {[added, missing].map((rows, i) => (
        <details key={i} className="mb-1">
          <summary className="cursor-pointer font-semibold">
            {t(i ? "work.br.p.missing" : "work.br.p.added", { n: rows.length })}
          </summary>
          {rows.map((x) => (
            <p key={x.id}>
              {t("work.br.source", { id: x.id })} · {x.text}
            </p>
          ))}
        </details>
      ))}
      <details>
        <summary className="cursor-pointer">{t("work.br.p.previous")}</summary>
        <PriorDoc doc={before} />
      </details>
    </div>
  );
}

type Props = { out: Outcome; doc: ProjectDoc; different: boolean };

export function ProjectImportMatch({ out, doc, different }: Props) {
  const t = useT();
  const saved = out.status === "saved";
  const review = out.status === "review";
  return (
    <div className="rounded-lg border border-rule bg-sel p-4" data-testid="project-match">
      <strong className="block text-[17px]">{t(`work.br.p.${out.status}`)}</strong>
      {out.key && (
        <Link
          className="my-2 block font-semibold text-accent underline"
          to="/e/$key"
          params={{ key: out.key }}
          search={{ tab: "documents" }}
        >
          {t("work.br.p.openP")} · {out.key} · {out.title}
        </Link>
      )}
      {out.status === "new" && <p>{t("work.br.p.newHelp")}</p>}
      {out.status === "duplicate" && <p>{t(out.match === "extract" ? "work.br.p.sameExtract" : "work.br.p.same")}</p>}
      {review && (
        <>
          {out.match && (
            <p>
              {t(
                out.match === "origin"
                  ? "work.br.p.originMatch"
                  : out.match === "title"
                    ? "work.br.p.titleMatch"
                    : "work.br.p.near",
              )}
            </p>
          )}
          <p>{t(different ? "work.br.p.different" : !out.can_update ? "work.br.p.noEdit" : "work.br.p.preserve")}</p>
          {out.previous && <Delta before={out.previous} after={doc} />}
        </>
      )}
      {saved && <p>{t("work.br.p.version", { n: out.revision })}</p>}
    </div>
  );
}
