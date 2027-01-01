import { useState, useRef } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { requirementsApi } from "../../api/requirementsApi";
import { projectsApi, projectKeys } from "../../api/projectsApi";
import { projectBriefApi, type Outcome, type ProjectDoc, type Row } from "../../api/projectBriefApi";
import type { Draft, Packet } from "../brief/brief";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { plandocApi } from "../../api/docplanApi";
import { ErrorNote } from "../../components/ui";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { useT } from "../../i18n/react";
import { ProjectImportFields, type Metadata } from "./ProjectImportFields";
import { ProjectImportMatch } from "./ProjectImportMatch";
import { ProjectImportRows } from "./ProjectImportRows";

type Props = {
  draft: Draft;
  data: Packet;
  target?: string;
  fingerprint?: string;
  filename?: string;
  result?: unknown;
  busy: boolean;
  setBusy: (v: boolean) => void;
};
function suggestKind(s: string): ProjectDoc["kind"] {
  if (/\b(br|brd|business requirements?|requisiti di business)\b/i.test(s)) return "br";
  if (/\b(verbale|minutes|trascrizione)\b/i.test(s)) return "minutes";
  if (/\b(piano di test|test plan|test case)\b/i.test(s)) return "test";
  if (/\b(analisi|specifiche|analysis|specification)\b/i.test(s)) return "analysis";
  return "other";
}

// La bozza generata mantiene le scelte sulla provenienza del documento.
// Cambiano le righe proposte, quindi occorre controllare di nuovo i duplicati.
export function ProjectImport(props: Props) {
  const [meta, setMeta] = useState<Metadata>({ phase: "", source: "", requestID: "", origin: "" });
  return <ImportForm key={String(!!props.result)} {...props} meta={meta} setMeta={setMeta} />;
}

function ImportForm({
  data,
  draft,
  fingerprint,
  filename,
  target,
  result,
  busy,
  setBusy,
  meta,
  setMeta,
}: Props & {
  meta: Metadata;
  setMeta: (value: Metadata) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const demand = moduleOn(me.data, "demand");
  const phases = useQuery({
    queryKey: ["brief-phases", data.tenant, target || null],
    queryFn: async () => {
      if (target) return (await projectsApi.overview(target)).phases.map((p) => p.name);
      const [settings, templates] = await Promise.all([projectsApi.settings(), plandocApi.templates()]);
      const model = templates.items.find((m) => !m.archived && m.key === settings.default_template);
      return model?.phases.map((p) => p.name) ?? [];
    },
    retry: false,
  });
  const [out, setOut] = useState<Outcome>();
  const [confirmed, confirm] = useState(false);
  const [failure, fail] = useState<unknown>();
  const [trial, trialDone] = useState(false);
  const panel = useRef<HTMLDivElement>(null);
  const [doc, update] = useState<ProjectDoc>(() => {
    const base = filename
      ?.replace(/\.(?:docx|txt|md|pdf|png|jpe?g)$/i, "")
      .replace(/^(?:BRD?|Business Requirements?)\s*[-_–:]\s*/i, "")
      .replace(/_/g, " ");
    const excerpts = data.sources;
    const candidate = (re: RegExp, n: number) =>
      excerpts
        .filter((l) => l.text.length > 32 && re.test(l.text))
        .slice(0, n)
        .map((l) => ({ text: l.text, ref: l.id }));
    return {
      title: (draft.title || base || excerpts[0]?.text || "").slice(0, 200),
      summary: [
        draft.summary || excerpts.find((l) => l.text.length > 60)?.text || "",
        ...draft.fields.map((f) => f.text),
      ]
        .filter(Boolean)
        .join("\n\n"),
      phase: "",
      origin: "",
      kind: meta.kind ?? suggestKind([filename, ...excerpts.slice(0, 3).map((l) => l.text)].join(" ")),
      sources: excerpts,
      requirements: result
        ? draft.requirements
        : candidate(/\b(?:dovr\w*|deve|devono|must|shall|si richiede|occorre|è necessario)\b/i, 7),
      questions: result ? draft.questions : candidate(/\?|da (?:chiarire|confermare|verificare|definire)\b/i, 5),
      systems: draft.impacts.map((h) => {
        const app = data.apps.find((a) => a.key === h.key)!;
        return {
          application: h.key,
          ref: h.ref,
          text: [app.code, app.name, t(`work.br.${h.kind}`), h.why].filter(Boolean).join(" · "),
        };
      }),
    };
  });
  const reqSelected = doc.requirements.some((r) => r.create);
  const cfg = useQuery({
    queryKey: ["requirement-config", data.tenant],
    queryFn: requirementsApi.config,
    enabled: reqSelected,
    staleTime: 60000,
  });
  const needVerifier = (reqSelected && !doc.verifier) || doc.requirements.some((r) => r.create && !r.text.trim());
  const saved = out?.status === "saved";
  const review = out?.status === "review";
  const different = !!(review && target && target !== out?.key);
  const ready = out?.status === "new" || !!(review && out?.can_update && !different);
  const reset = () => {
    setOut(undefined);
    confirm(false);
    trialDone(false);
    fail(undefined);
  };
  const metadata = (patch: Partial<Metadata>) => {
    setMeta({ ...meta, ...patch });
    reset();
  };
  const change = (patch: Partial<ProjectDoc>) => {
    if (patch.kind) setMeta({ ...meta, kind: patch.kind });
    update({ ...doc, ...patch });
    trialDone(false);
    if ("title" in patch || "origin" in patch) reset();
  };
  const incomplete =
    (meta.source === "demand" && (!meta.requestID || !demand)) ||
    (meta.source === "external" && !meta.origin.trim()) ||
    (!!meta.phase && !phases.data?.includes(meta.phase));
  const unit = useOwnerUnit();
  // Un progetto nuovo dice di quale unità è; uno che c'è già la sua ce l'ha.
  const noUnit = unit.missing && !out?.key && !target;
  const execute = async (mode: "save" | "simulate" | "check") => {
    if (busy || incomplete) return;
    setBusy(true);
    fail(undefined);
    trialDone(false);
    try {
      const reply = await projectBriefApi.submit({
        tenant: data.tenant,
        unit_id: unit.unitId,
        mode,
        document: { ...doc, phase: meta.phase, origin: meta.source === "external" ? meta.origin.trim() : "" },
        request_id: meta.source === "demand" ? meta.requestID : undefined,
        fingerprint,
        target: mode === "check" ? target : out?.key || target,
        revision: mode === "check" ? 0 : out?.revision || 0,
      });
      if (reply.status === "simulated") trialDone(true);
      else {
        if (reply.previous) {
          const previous = reply.previous;
          const existing = (row: Row, list: "requirements" | "systems") =>
            previous[list]?.some(
              (x) => x.key && (list === "systems" ? x.application === row.application : x.text === row.text),
            );
          update({
            ...doc,
            requirements: doc.requirements.map((r) => (existing(r, "requirements") ? { ...r, create: false } : r)),
            systems: doc.systems.map((r) => (existing(r, "systems") ? { ...r, create: false } : r)),
          });
        }
        setOut(reply);
        confirm(false);
      }
      if (reply.status === "saved") {
        void qc.invalidateQueries({ queryKey: projectKeys.list });
        void qc.invalidateQueries({ queryKey: ["brief-history"] });
        if (target) void qc.invalidateQueries({ predicate: (q) => q.queryKey.includes(target) });
      }
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
      requestAnimationFrame(() => panel.current?.scrollIntoView({ block: "nearest" }));
    }
  };

  return (
    <div className="flex min-w-0 flex-col gap-3" data-testid="project-import">
      {!saved && (
        <>
          <ProjectImportFields
            doc={doc}
            meta={meta}
            change={change}
            metadata={metadata}
            phases={phases}
            busy={busy}
            demand={demand}
            result={result}
          />
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={!doc.title.trim() || busy || incomplete}
            onClick={() => execute("check")}
          >
            {t(out ? "work.br.p.again" : "work.br.p.check")}
          </button>
        </>
      )}
      <div ref={panel} aria-live="polite">
        {out && <ProjectImportMatch out={out} doc={doc} different={different} />}
      </div>
      {(!out || ready) && (
        <ProjectImportRows
          doc={doc}
          change={change}
          cfg={cfg}
          reqSelected={reqSelected}
          busy={busy}
          out={out}
          draft={draft}
          data={data}
        />
      )}
      {ready && (
        <>
          {!out?.key && !target && <OwnerUnitField unit={unit} className="mb-2 max-w-[640px]" />}
          {review && (
            <label className="flex items-center gap-2 font-semibold">
              <input type="checkbox" checked={confirmed} disabled={busy} onChange={(e) => confirm(e.target.checked)} />
              {t("work.br.p.confirm")}
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              className="btn"
              type="button"
              disabled={busy || incomplete || needVerifier || noUnit || (review && !confirmed)}
              onClick={() => execute("simulate")}
            >
              {t("work.br.p.simulate")}
            </button>
            <button
              className="btn btn-primary"
              type="button"
              disabled={busy || incomplete || needVerifier || noUnit || (review && !confirmed)}
              onClick={() => execute("save")}
            >
              {t(review ? "work.br.p.revision" : "work.br.p.createP")}
            </button>
          </div>
          {trial && (
            <p role="status" className="font-semibold">
              {t("work.br.p.simulated")}
            </p>
          )}
        </>
      )}
      <ErrorNote error={failure} />
    </div>
  );
}
