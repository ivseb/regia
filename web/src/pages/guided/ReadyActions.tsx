// Azioni pronte (docs/development/ready-actions.md): poche domande scritte per chi non è tecnico, poi
// un'anteprima in frasi (il server esegue le modifiche e le annulla) e la conferma. Una pagina sola
// per tutte: /settings/actions/<nome>. Come «Coinvolgi un team», in colonna anche a 375 px.
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, processEditorApi } from "../../api";
import { reviewsApi } from "../../api/reviewsApi";
import { grcApi } from "../../api/grcApi";
import { CRITICALITIES, CRIT_NAME, SEVERITIES, SEV_NAME, vulnApi } from "../../api/vulnApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import {
  actionsApi,
  type ActionInput,
  type ActionLink,
  type ActionName,
  type ActionResult,
  type ActionSearch,
} from "../../api/readyActionsApi";

const STEPS = ["domande", "conferma"] as const;
type Step = (typeof STEPS)[number];

type FormProps = { search: ActionSearch; onBody: (b: ActionInput | null) => void };

export function ActionPage({ nome, search }: { nome: ActionName; search: ActionSearch }) {
  const t = useT();
  const [step, setStep] = useState<Step>("domande");
  const [body, setBody] = useState<ActionInput | null>(null);
  const [done, setDone] = useState<ActionResult | null>(null);
  const preview = useMutation({ mutationFn: () => actionsApi.preview(nome, body!) });
  const apply = useMutation({ mutationFn: () => actionsApi.apply(nome, body!), onSuccess: setDone });
  const goto = (s: Step) => {
    preview.reset();
    apply.reset();
    setStep(s);
    if (s === "conferma") preview.mutate();
  };
  const Form = FORMS[nome];
  const idx = STEPS.indexOf(step);
  return (
    <>
      <PageHeader path={t("settings.azioniPronte.path")} title={t(`settings.azioniPronte.${nome}.title`)} />
      <div className="flex max-w-[760px] flex-col gap-5 px-4 pb-12 md:px-7">
        {done ? (
          <Done r={done} nome={nome} />
        ) : (
          <>
            <p className="m-0 text-muted">{t(`settings.azioniPronte.${nome}.intro`)}</p>
            <ol
              aria-label={t("settings.azioniPronte.passi")}
              className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1 p-0 text-[13px]"
            >
              {STEPS.map((s, i) => (
                <li
                  key={s}
                  aria-current={s === step ? "step" : undefined}
                  className={s === step ? "font-semibold text-fg" : "text-muted"}
                >
                  {t("settings.azioniPronte.passo", {
                    n: i + 1,
                    name: t(`settings.azioniPronte.passo.${s}`),
                  })}
                </li>
              ))}
            </ol>
            {/* Il modulo resta montato nel passo «Conferma»: tornando indietro le scelte ci sono ancora. */}
            <div className={step === "domande" ? "flex flex-col gap-4" : "hidden"}>
              <Form search={search} onBody={setBody} />
            </div>
            {step === "conferma" && (
              <div className="flex flex-col gap-3">
                <h2 className="m-0 text-[17px] font-bold">{t("settings.azioniPronte.anteprima.titolo")}</h2>
                {preview.isPending && <Loading className="m-0 text-muted" />}
                {preview.data && <Sentences r={preview.data} />}
                <ErrorNote error={preview.error ?? apply.error} />
              </div>
            )}
            <div className="flex flex-wrap gap-2 pt-1">
              {idx > 0 && (
                <button type="button" className="btn min-h-11 md:min-h-0" onClick={() => goto("domande")}>
                  {t("settings.azioniPronte.torna")}
                </button>
              )}
              {step === "domande" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!body}
                  onClick={() => goto("conferma")}
                >
                  {t("settings.azioniPronte.avanti")}
                </button>
              )}
              {step === "conferma" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!preview.data || apply.isPending}
                  onClick={() => apply.mutate()}
                >
                  {t(preview.data?.needs_approval ? "settings.azioniPronte.propose" : "settings.azioniPronte.conferma")}
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </>
  );
}

/** Le frasi dell'anteprima (o del risultato): una riga per ogni cosa che succede. */
function Sentences({ r }: { r: ActionResult }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0">{t(r.applied ? "settings.azioniPronte.result" : "settings.azioniPronte.anteprima.intro")}</p>
      <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5" data-testid="azione-frasi">
        {r.sentences.map((s, i) => (
          <li key={i}>{s}</li>
        ))}
      </ul>
    </div>
  );
}

function Done({ r, nome }: { r: ActionResult; nome: ActionName }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" role="status">
      <h2 className="m-0 text-[17px] font-bold">
        {t(r.needs_approval ? "settings.azioniPronte.fatto.proposta" : "settings.azioniPronte.fatto.titolo")}
      </h2>
      <Sentences r={r} />
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        {r.links.map((l, i) => (
          <LinkTo key={i} l={l} />
        ))}
        <Link
          to="/settings/actions/$name"
          params={{ name: nome }}
          search={{}}
          className="text-accent underline"
          reloadDocument
        >
          {t("settings.azioniPronte.fatto.altra")}
        </Link>
      </div>
    </div>
  );
}

function LinkTo({ l }: { l: ActionLink }) {
  const t = useT();
  const cls = "inline-flex min-h-11 items-center text-accent underline md:min-h-0";
  const text = t(`settings.azioniPronte.link.${l.kind}`);
  switch (l.kind) {
    case "process":
      return (
        <Link to="/processes/$key" params={{ key: l.key ?? "" }} className={cls}>
          {text}
        </Link>
      );
    case "template":
      return (
        <Link to="/settings/assessments" search={{ tab: "models", model: l.key }} className={cls}>
          {text}
        </Link>
      );
    case "proposal":
      return (
        <Link to="/settings/proposals/$id" params={{ id: l.key ?? "" }} className={cls}>
          {text}
        </Link>
      );
    case "vulns":
      return (
        <Link to="/settings/vulnerabilities" className={cls}>
          {text}
        </Link>
      );
    case "requirement":
      return (
        <Link to="/compliance" search={{ tab: "regulations", regulation: l.extra, requirement: l.key }} className={cls}>
          {text}
        </Link>
      );
  }
}

// ---------------------------------------------------------------------
// Pezzi comuni dei moduli

function Row({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex max-w-[460px] flex-col gap-1">
      <span className="label">{label}</span>
      {hint && <span className="text-[13px] text-muted">{hint}</span>}
      {children}
    </div>
  );
}

/** Il modulo dice al contenitore quando ha tutto (corpo) o no (null). */
function useBody(onBody: FormProps["onBody"], body: ActionInput, valid: boolean) {
  const sig = JSON.stringify(body) + String(valid);
  useEffect(() => {
    onBody(valid ? body : null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig]);
}

// ---------------------------------------------------------------------
// 1. Domanda nel questionario

function DemandForm({ search, onBody }: FormProps) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["review-config"], queryFn: reviewsApi.config });
  const templates = (cfg.data?.templates ?? []).filter((x) => x.can_edit && x.current);
  const [tpl, setTpl] = useState(search.object ?? "");
  const [mode, setMode] = useState<"add" | "remove">("add");
  const [label, setLabel] = useState("");
  const [type, setType] = useState("yes_no");
  const [required, setRequired] = useState(false);
  const [options, setOptions] = useState("");
  const [section, setSection] = useState("");
  const [question, setQuestion] = useState("");
  const detail = useQuery({
    queryKey: ["review-template", tpl],
    queryFn: () => reviewsApi.template(tpl),
    enabled: !!tpl,
  });
  const sections = detail.data?.current?.definition?.sections ?? [];
  const draft = !!detail.data?.draft;
  const choices = options
    .split("\n")
    .map((x) => x.trim())
    .filter(Boolean);
  const body = { template: tpl, mode, label: label.trim(), type, required, options: choices, section, question };
  const valid =
    !!tpl && !draft && (mode === "add" ? !!label.trim() && (type !== "single" || choices.length >= 2) : !!question);
  useBody(onBody, body, valid);
  if (cfg.error) return <ErrorNote error={cfg.error} />;
  if (cfg.isPending) return <Loading className="m-0 text-muted" />;
  // Senza un questionario le altre domande non portano a niente: si dice da dove si comincia.
  if (templates.length === 0)
    return (
      <div className="flex flex-col gap-2" data-testid="domanda-senza-questionari">
        <p className="m-0">{t("settings.azioniPronte.question.nessuno")}</p>
        <Link to="/settings/assessments" search={{ tab: "models" }} className="text-accent underline">
          {t("settings.azioniPronte.question.goToModels")}
        </Link>
      </div>
    );
  return (
    <>
      <Row label={t("settings.azioniPronte.question.questionario")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.question.questionario")}
          value={tpl}
          onChange={(v) => {
            setTpl(v);
            setSection("");
            setQuestion("");
          }}
          options={templates.map((x) => ({ value: x.key, label: x.name }))}
        />
      </Row>
      {draft && (
        <p className="m-0 text-danger" role="alert">
          {t("settings.azioniPronte.question.bozza")}
        </p>
      )}
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label mb-1">{t("settings.azioniPronte.question.cosa")}</legend>
        <label className="flex items-center gap-2">
          <input type="radio" name="domanda-mode" checked={mode === "add"} onChange={() => setMode("add")} />
          {t("settings.azioniPronte.question.add")}
        </label>
        <label className="flex items-center gap-2">
          <input type="radio" name="domanda-mode" checked={mode === "remove"} onChange={() => setMode("remove")} />
          {t("settings.azioniPronte.question.drop")}
        </label>
      </fieldset>
      {mode === "add" ? (
        <>
          <Row label={t("settings.azioniPronte.question.testo")}>
            <input
              className="field"
              aria-label={t("settings.azioniPronte.question.testo")}
              value={label}
              maxLength={300}
              onChange={(e) => setLabel(e.target.value)}
            />
          </Row>
          <Row label={t("settings.azioniPronte.question.tipo")}>
            <OptionSelect
              aria-label={t("settings.azioniPronte.question.tipo")}
              value={type}
              onChange={setType}
              options={[
                { value: "yes_no", label: t("settings.azioniPronte.question.tipo.yes_no") },
                { value: "text", label: t("settings.azioniPronte.question.tipo.text") },
                { value: "single", label: t("settings.azioniPronte.question.tipo.single") },
              ]}
            />
          </Row>
          {type === "single" && (
            <Row
              label={t("settings.azioniPronte.question.choices")}
              hint={t("settings.azioniPronte.question.choicesHelp")}
            >
              <textarea
                className="field"
                rows={4}
                aria-label={t("settings.azioniPronte.question.choices")}
                value={options}
                onChange={(e) => setOptions(e.target.value)}
              />
            </Row>
          )}
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={required} onChange={(e) => setRequired(e.target.checked)} />
            {t("settings.azioniPronte.question.obbligatoria")}
          </label>
          {sections.length > 1 && (
            <Row label={t("settings.azioniPronte.question.sezione")}>
              <OptionSelect
                aria-label={t("settings.azioniPronte.question.sezione")}
                value={section}
                onChange={setSection}
                noneLabel={t("settings.azioniPronte.question.lastSection")}
                options={sections.map((s) => ({ value: s.key, label: s.title }))}
              />
            </Row>
          )}
        </>
      ) : (
        <Row label={t("settings.azioniPronte.question.quale")}>
          <OptionSelect
            aria-label={t("settings.azioniPronte.question.quale")}
            value={question}
            onChange={setQuestion}
            options={sections.flatMap((s) =>
              s.questions.map((q) => ({ value: q.key, label: q.label, detail: s.title })),
            )}
          />
        </Row>
      )}
    </>
  );
}

// ---------------------------------------------------------------------
// Scelta del processo (per «campo» e «indietro»): solo quelli che la persona può configurare

function useProcesses(initial?: string) {
  const list = useQuery({ queryKey: ["processes"], queryFn: api.processes, staleTime: 30_000 });
  const items = (list.data?.items ?? []).filter(
    (p) => p.can_edit !== false && !p.archived && p.versions.some((v) => v.status === "published"),
  );
  const [key, setKey] = useState(initial ?? "");
  const detail = useQuery({ queryKey: ["process", key], queryFn: () => api.process(key), enabled: !!key });
  const meta = useQuery({
    queryKey: ["processMeta", key],
    queryFn: () => processEditorApi.meta(key),
    enabled: !!key,
    staleTime: 60_000,
  });
  const phases = useMemo(() => detail.data?.current?.phases ?? [], [detail.data]);
  return { list, items, key, setKey, detail, meta, phases };
}

function ProcessRow({ p }: { p: ReturnType<typeof useProcesses> }) {
  const t = useT();
  return (
    <Row label={t("settings.azioniPronte.processo")}>
      {p.items.length === 0 && !p.list.isPending ? (
        <p className="m-0 text-muted">{t("settings.azioniPronte.noProcess")}</p>
      ) : (
        <OptionSelect
          aria-label={t("settings.azioniPronte.processo")}
          value={p.key}
          onChange={p.setKey}
          options={p.items.map((x) => ({ value: x.key, label: x.name, detail: x.type_name }))}
        />
      )}
      {p.detail.data?.draft && (
        <span className="text-danger" role="alert">
          {t("settings.azioniPronte.draftOpen")}
        </span>
      )}
    </Row>
  );
}

// 2. Campo obbligatorio

function CampoForm({ search, onBody }: FormProps) {
  const t = useT();
  const p = useProcesses(search.object);
  const [phase, setPhase] = useState(search.stage ?? "");
  const [field, setField] = useState("");
  const fields = (p.meta.data?.fields ?? []).filter((f) => f.key);
  const body = { process: p.key, phase, field };
  useBody(onBody, body, !!p.key && !!phase && !!field && !p.detail.data?.draft);
  return (
    <>
      <ProcessRow p={p} />
      <Row label={t("settings.azioniPronte.field.fase")} hint={t("settings.azioniPronte.field.stageHelp")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.field.fase")}
          value={phase}
          onChange={setPhase}
          options={p.phases.map((x) => ({ value: x.name, label: x.name }))}
        />
      </Row>
      <Row label={t("settings.azioniPronte.field.campo")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.field.campo")}
          value={field}
          onChange={setField}
          options={fields.map((f) => ({ value: f.key, label: f.name }))}
        />
      </Row>
    </>
  );
}

// 5. Passaggio per tornare indietro

function BackForm({ search, onBody }: FormProps) {
  const t = useT();
  const p = useProcesses(search.object);
  const [from, setFrom] = useState(search.stage ?? "");
  const [to, setTo] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const body = { process: p.key, from, to, roles };
  useBody(onBody, body, !!p.key && !!from && !!to && from !== to && !p.detail.data?.draft);
  const phaseOpts = p.phases.map((x) => ({ value: x.name, label: x.name }));
  return (
    <>
      <ProcessRow p={p} />
      <Row label={t("settings.azioniPronte.back.da")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.back.da")}
          value={from}
          onChange={setFrom}
          options={phaseOpts}
        />
      </Row>
      <Row label={t("settings.azioniPronte.back.a")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.back.a")}
          value={to}
          onChange={setTo}
          options={phaseOpts.filter((o) => o.value !== from)}
        />
      </Row>
      <fieldset className="m-0 flex max-w-[460px] flex-col gap-2 border-0 p-0">
        <legend className="label mb-1">{t("settings.azioniPronte.back.chi")}</legend>
        <span className="text-[13px] text-muted">
          {t(roles.length === 0 ? "settings.azioniPronte.back.anyone" : "settings.azioniPronte.back.onlyRoles")}
        </span>
        {(p.meta.data?.roles ?? []).map((r) => (
          <label key={r.key} className="flex min-h-11 items-center gap-2 md:min-h-0">
            <input
              type="checkbox"
              checked={roles.includes(r.key)}
              onChange={(e) => setRoles(e.target.checked ? [...roles, r.key] : roles.filter((x) => x !== r.key))}
            />
            {r.name}
          </label>
        ))}
      </fieldset>
    </>
  );
}

// 3. Giorni di SLA

function SlaForm({ onBody }: FormProps) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config });
  const [severity, setSeverity] = useState("");
  const [criticality, setCriticality] = useState("");
  const [days, setDays] = useState("");
  const n = Math.round(Number(days));
  const body = { severity, days: n, criticality };
  useBody(onBody, body, !!severity && Number.isFinite(n) && n >= 1 && n <= 3650);
  const row = severity ? cfg.data?.policy.matrix[severity as keyof typeof cfg.data.policy.matrix] : undefined;
  const today = row
    ? (criticality ? [row[criticality as keyof typeof row]] : CRITICALITIES.map((c) => row[c])).map((v) =>
        v == null ? "–" : String(v),
      )
    : [];
  return (
    <>
      <Row label={t("settings.azioniPronte.sla.gravita")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.sla.gravita")}
          value={severity}
          onChange={setSeverity}
          options={SEVERITIES.map((s) => ({ value: s, label: SEV_NAME[s] }))}
        />
      </Row>
      <Row label={t("settings.azioniPronte.sla.criticita")}>
        <OptionSelect
          aria-label={t("settings.azioniPronte.sla.criticita")}
          value={criticality}
          onChange={setCriticality}
          noneLabel={t("settings.azioniPronte.sla.tutte")}
          options={CRITICALITIES.map((c) => ({ value: c, label: CRIT_NAME[c] }))}
        />
      </Row>
      <Row
        label={t("settings.azioniPronte.sla.giorni")}
        hint={today.length ? t("settings.azioniPronte.sla.oggi", { days: [...new Set(today)].join(", ") }) : undefined}
      >
        <input
          className="field max-w-[140px]"
          type="number"
          min={1}
          max={3650}
          inputMode="numeric"
          aria-label={t("settings.azioniPronte.sla.giorni")}
          value={days}
          onChange={(e) => setDays(e.target.value)}
        />
      </Row>
    </>
  );
}

// 4. Norma e applicazione

function NormaForm({ search, onBody }: FormProps) {
  const t = useT();
  const preset = search.object ?? "";
  const lib = useQuery({ queryKey: ["grc", "library"], queryFn: grcApi.library, enabled: !preset });
  const [fw, setFw] = useState("");
  const [req, setReq] = useState(preset);
  const [app, setApp] = useState("");
  const cov = useQuery({ queryKey: ["grc", "coverage", fw], queryFn: () => grcApi.coverage(fw), enabled: !!fw });
  const one = useQuery({
    queryKey: ["grc", "requirement", preset],
    queryFn: () => grcApi.requirement(preset),
    enabled: !!preset,
  });
  const frameworks = (lib.data?.frameworks ?? []).filter((f) => f.current);
  useBody(onBody, { requirement: req, application: app }, !!req && !!app);
  return (
    <>
      {preset ? (
        <Row label={t("settings.azioniPronte.regulation.norma")}>
          {one.isPending ? (
            <Loading className="m-0 text-muted" />
          ) : (
            <p className="m-0 font-semibold">
              {one.data ? `${one.data.framework.name} ${one.data.ref}: ${one.data.title}` : ""}
            </p>
          )}
          <ErrorNote error={one.error} />
        </Row>
      ) : (
        <>
          <Row label={t("settings.azioniPronte.regulation.normativa")}>
            <OptionSelect
              aria-label={t("settings.azioniPronte.regulation.normativa")}
              value={fw}
              onChange={(v) => {
                setFw(v);
                setReq("");
              }}
              options={frameworks.map((f) => ({ value: f.key, label: f.name }))}
            />
          </Row>
          <Row label={t("settings.azioniPronte.regulation.requisito")}>
            <OptionSelect
              aria-label={t("settings.azioniPronte.regulation.requisito")}
              value={req}
              onChange={setReq}
              options={(cov.data?.items ?? [])
                .filter((i) => i.assessable)
                .map((i) => ({ value: i.id, label: `${i.ref} ${i.title}` }))}
            />
          </Row>
        </>
      )}
      <Row label={t("settings.azioniPronte.regulation.applicazione")}>
        <EntitySelect
          kind="application"
          aria-label={t("settings.azioniPronte.regulation.applicazione")}
          value={app}
          onChange={setApp}
        />
      </Row>
    </>
  );
}

const FORMS: Record<ActionName, (p: FormProps) => ReactNode> = {
  question: DemandForm,
  field: CampoForm,
  back: BackForm,
  sla: SlaForm,
  regulation: NormaForm,
};
