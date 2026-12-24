// Le righe da copiare nella pipeline, già compilate: dopo la build e dopo il rilascio.
import { useEffect, useRef, useState } from "react";
import type { ExposureBlock } from "../../components/environments";
import { Select } from "../../components/select";
import {
  analyzePiece,
  deployPiece,
  piece,
  plainAddress,
  PIPELINE_DOCS,
  writtenService,
  type System,
  type Where,
} from "../../lib/pipelinePieces";
import { useT } from "../../i18n/react";
import { EXPOSURES, reachText } from "../reach/parts";

function Code({ title, note, code, testid }: { title: string; note: string; code: string; testid: string }) {
  const t = useT();
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const copy = () =>
    void navigator.clipboard?.writeText(code).then(() => {
      setCopied(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 2000);
    });
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <span className="min-w-0">
          <strong>{title}</strong> <span className="text-muted">{note}</span>
        </span>
        <button type="button" className="btn" onClick={copy} aria-label={`${t("common.copy")}: ${title}`}>
          <span aria-live="polite">{t(copied ? "common.copied" : "common.copy")}</span>
        </button>
      </div>
      <pre
        tabIndex={0}
        data-testid={testid}
        className="m-0 max-w-full overflow-x-auto border border-hair bg-side p-3 font-mono text-[12.5px]"
      >
        {code}
      </pre>
    </div>
  );
}

function WhereFields({ where, onWhere }: { where: Where; onWhere: (w: Where) => void }) {
  const t = useT();
  const set = (k: keyof Where) => (e: { target: { value: string } }) => onWhere({ ...where, [k]: e.target.value });
  const text = (k: "environment" | "platform" | "address", example: string) => (
    <label className="flex min-w-0 flex-col gap-1">
      <span>{t(`connections.where.${k}`)}</span>
      <input
        className="field"
        value={where[k]}
        placeholder={example}
        maxLength={200}
        autoComplete="off"
        onChange={set(k)}
      />
    </label>
  );
  return (
    <fieldset className="m-0 min-w-0 border-0 p-0">
      <legend className="mb-2 p-0">{t("connections.where.title")}</legend>
      <div className="grid min-w-0 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {text("environment", "prod")}
        {text("platform", "openshift-prod")}
        <label className="flex min-w-0 flex-col gap-1">
          <span>{t("connections.where.exposure")}</span>
          <Select className="field" value={where.exposure} onChange={set("exposure")}>
            <option value="">{t("connections.where.later")}</option>
            {EXPOSURES.map((e: Exclude<ExposureBlock, "">) => (
              <option key={e} value={e}>
                {reachText(e)}
              </option>
            ))}
          </Select>
        </label>
        {text("address", "https://")}
      </div>
      {where.address.trim() && !plainAddress(where.address) && (
        <p className="mt-2 mb-0 text-flag">{t("connections.where.badAddress")}</p>
      )}
    </fieldset>
  );
}

export function Lines({
  system,
  service,
  where,
  onWhere,
}: {
  system: System;
  service: string;
  where: Where;
  onWhere: (w: Where) => void;
}) {
  const t = useT();
  const url = window.location.origin;
  const name = writtenService(system, service);
  const analyze = analyzePiece(system, url, name);
  return (
    <>
      <Code
        title={t("connections.lines.scan")}
        note={t("connections.lines.scanNote")}
        code={piece(system, url, name)}
        testid="righe-analisi"
      />
      <WhereFields where={where} onWhere={onWhere} />
      <Code
        title={t("connections.lines.deploy")}
        note={t("connections.lines.deployNote")}
        code={deployPiece(system, url, name, where)}
        testid="righe-rilascio"
      />
      {analyze && (
        <details>
          <summary className="cursor-pointer">{t("connections.lines.more")}</summary>
          <div className="mt-3">
            <Code
              title={t("connections.lines.analyze")}
              note={t("connections.lines.analyzeNote")}
              code={analyze}
              testid="righe-codice"
            />
          </div>
        </details>
      )}
      <p className="m-0 text-[13px] text-muted">
        {t("connections.lines.safe")}{" "}
        <a href={PIPELINE_DOCS} target="_blank" rel="noreferrer noopener" className="text-accent underline">
          {t("prepare.piece.guida")}
        </a>
      </p>
    </>
  );
}
