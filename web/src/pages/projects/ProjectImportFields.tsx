import type { UseQueryResult } from "@tanstack/react-query";
import { type ProjectDoc, kinds } from "../../api/projectBriefApi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Excerpts } from "./ProjectBriefHistory";

export type Metadata = {
  phase: string;
  source: "" | "demand" | "external";
  requestID: string;
  origin: string;
  kind?: ProjectDoc["kind"];
};

type Props = {
  doc: ProjectDoc;
  meta: Metadata;
  change: (patch: Partial<ProjectDoc>) => void;
  metadata: (patch: Partial<Metadata>) => void;
  phases: Pick<UseQueryResult<string[]>, "data" | "isPending" | "error">;
  busy: boolean;
  demand: boolean;
  result?: unknown;
};

export function ProjectImportFields({ doc, meta, change, metadata, phases, busy, demand, result }: Props) {
  const t = useT();
  const field = "field mt-1 w-full";
  return (
    <>
      <p className="m-0 font-semibold">{t(result ? "work.br.p.reviewedP" : "work.br.p.localP")}</p>
      <fieldset className="m-0 grid min-w-0 gap-3 border-0 p-0 md:grid-cols-2" disabled={busy}>
        <label>
          {t("work.br.p.docKind")}
          <Select
            className={field}
            disabled={busy}
            value={doc.kind}
            onChange={(e) => change({ kind: e.target.value as ProjectDoc["kind"] })}
          >
            {kinds.map((k) => (
              <option key={k} value={k}>
                {t(`work.br.p.${k}`)}
              </option>
            ))}
          </Select>
        </label>
        <label>
          {t("work.br.p.phase")}
          <Select
            className={field}
            aria-label={t("work.br.p.phase")}
            disabled={busy || !phases.data?.length}
            value={meta.phase}
            onChange={(e) => metadata({ phase: e.target.value })}
          >
            <option value="">{t(phases.isPending ? "work.br.p.loadingPhases" : "work.br.p.unknownPhase")}</option>
            {phases.data?.map((name) => (
              <option value={name} key={name}>
                {name}
              </option>
            ))}
          </Select>
          <ErrorNote error={phases.error} />
        </label>
        <label className="md:col-span-2">
          {t("work.br.p.pTitle")}
          <input
            className={field}
            value={doc.title}
            maxLength={240}
            onChange={(e) => change({ title: e.target.value })}
          />
        </label>
        <label>
          {t("work.br.p.origin")}
          <Select
            className={field}
            aria-label={t("work.br.p.origin")}
            value={meta.source}
            disabled={busy}
            onChange={(e) => metadata({ source: e.target.value as Metadata["source"], requestID: "", origin: "" })}
          >
            <option value="">{t("work.br.p.noOrigin")}</option>
            {demand && <option value="demand">{t("work.br.p.inRegia")}</option>}
            <option value="external">{t("work.br.p.external")}</option>
          </Select>
        </label>
        {demand && meta.source === "demand" && (
          <label>
            {t("work.br.p.pickDemand")}
            <EntitySelect
              kind="element"
              types={["business_request"]}
              memory="project-brief-demand"
              className={field}
              aria-label={t("work.br.p.pickDemand")}
              disabled={busy}
              placeholder={t("work.br.p.findDemand")}
              value={meta.requestID}
              onChange={(requestID) => metadata({ requestID })}
            />
          </label>
        )}
        {meta.source === "external" && (
          <label>
            {t("work.br.p.externalRef")}
            <input
              className={field}
              maxLength={140}
              value={meta.origin}
              onChange={(e) => metadata({ origin: e.target.value })}
            />
          </label>
        )}
        <p className="m-0 text-muted md:col-span-2">{t("work.br.p.t0")}</p>
        <label className="md:col-span-2">
          {t("work.br.p.summaryP")}
          <textarea
            className={field + " min-h-24"}
            value={doc.summary}
            onChange={(e) => change({ summary: e.target.value })}
          />
        </label>
      </fieldset>
      <Excerpts lines={doc.sources} />
      <p className="m-0 text-muted">{t("work.br.p.consentP")}</p>
    </>
  );
}
