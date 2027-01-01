import type { UseQueryResult } from "@tanstack/react-query";
import type { Outcome, ProjectDoc, Row } from "../../api/projectBriefApi";
import type { RequirementConfig } from "../../api/requirementsApi";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Draft, Packet } from "../brief/brief";

type Props = {
  doc: ProjectDoc;
  change: (patch: Partial<ProjectDoc>) => void;
  cfg: Pick<UseQueryResult<RequirementConfig>, "data" | "error">;
  reqSelected: boolean;
  busy: boolean;
  out?: Outcome;
  draft: Draft;
  data: Packet;
};

export function ProjectImportRows({ doc, change, cfg, reqSelected, busy, out, draft, data }: Props) {
  const t = useT();
  const patchRow = (field: "requirements" | "systems", i: number, value: Partial<Row>) =>
    change({ [field]: doc[field].map((r, j) => (i === j ? { ...r, ...value } : r)) });
  const field = "field mt-1 w-full";
  const chooser = (list: "requirements" | "systems") =>
    doc[list].map((r, i) => {
      const wp = list === "systems";
      const known = out?.previous?.[list]?.some(
        (x) => x.key && (wp ? x.application === r.application : x.text === r.text),
      );
      const canCreate = !known && (!wp || draft.impacts[i].kind !== "none");
      return (
        <div key={i} className="border-t border-hair py-2">
          <label className="flex items-start gap-2">
            {canCreate && (
              <input
                type="checkbox"
                className="mt-1 size-4 shrink-0"
                checked={!!r.create}
                onChange={(e) => patchRow(list, i, { create: e.target.checked })}
              />
            )}
            <span>
              {canCreate && <strong>{t(wp ? "work.br.p.work" : "work.br.p.req")} · </strong>}
              {r.text}
              {known && <span className="block text-muted">{t("work.br.p.known")}</span>}
            </span>
          </label>
          {r.create && !wp && (
            <>
              <textarea
                className={field}
                aria-label={t("work.br.requirements")}
                value={r.text}
                onChange={(e) => patchRow(list, i, { text: e.target.value })}
              />
              <label>
                {t("work.br.test")}
                <textarea
                  className={field}
                  value={r.test || ""}
                  onChange={(e) => patchRow(list, i, { test: e.target.value })}
                />
              </label>
            </>
          )}
          <details open={r.create} className="mt-1 text-muted">
            <summary className="cursor-pointer text-accent">{t("work.br.source", { id: r.ref })}</summary>
            <p>{data.sources.find((x) => x.id === r.ref)?.text}</p>
          </details>
        </div>
      );
    });
  return (
    <fieldset disabled={busy} className="m-0 min-w-0 border-0 p-0">
      <legend className="font-bold">{t("work.br.p.rows")}</legend>
      <p className="text-muted">{t("work.br.p.rowsHint")}</p>
      {(["requirements", "systems"] as const).map(
        (f) =>
          !!doc[f].length && (
            <details key={f} className="my-2 rounded-lg border border-hair p-3">
              <summary className="cursor-pointer font-semibold">
                {f === "systems"
                  ? t("work.br.impacts", { count: doc.systems.length })
                  : t("work.br.requirements") + " · " + doc.requirements.length}
              </summary>
              {chooser(f)}
            </details>
          ),
      )}
      {reqSelected && (
        <div className="mb-3">
          <strong>{t("work.br.p.verifier")}</strong>
          <Select
            aria-label={t("work.br.p.verifier")}
            className={field}
            value={doc.verifier || ""}
            onChange={(e) => change({ verifier: e.target.value })}
          >
            <option value="">{t("work.br.p.select")}</option>
            <optgroup label={t("work.br.p.teams")}>
              {cfg.data?.teams
                .filter((x) => !x.archived)
                .map((x) => (
                  <option key={x.key} value={"team:" + x.key}>
                    {x.name}
                  </option>
                ))}
            </optgroup>
            <optgroup label={t("work.br.p.roles")}>
              {cfg.data?.roles.map((x) => (
                <option key={x.key} value={"role:" + x.key}>
                  {x.name}
                </option>
              ))}
            </optgroup>
          </Select>
          <ErrorNote error={cfg.error} />
        </div>
      )}
      {!!doc.questions.length && (
        <details className="my-2 rounded-lg border border-hair p-3">
          <summary className="cursor-pointer font-semibold">
            {t("work.br.questions")} · {doc.questions.length}
          </summary>
          {doc.questions.map((q, i) => (
            <p key={i}>
              {q.text} · {t("work.br.source", { id: q.ref })}
            </p>
          ))}
        </details>
      )}
    </fieldset>
  );
}
