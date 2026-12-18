// Azioni pronte (docs/sviluppo/azioni-pronte.md): poche domande scritte per chi non è tecnico, poi
// un'anteprima in frasi (il server esegue le modifiche e le annulla) e la conferma. Una pagina sola
// per tutte: /configurazione/azioni/<nome>. Come «Coinvolgi un team», in colonna anche a 375 px.
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, processEditorApi } from "../api";
import { reviewsApi } from "../reviewsApi";
import { grcApi } from "../grcApi";
import { CRITICALITIES, CRIT_NAME, SEVERITIES, SEV_NAME, vulnApi } from "../vulnApi";
import { EntitySelect, OptionSelect } from "../select";
import { PageHeader } from "../shell";
import { ErrorNote, Loading } from "../ui";
import { useT } from "../i18n/react";
import {
  azioniApi,
  type AzioneInput,
  type AzioneLink,
  type AzioneNome,
  type AzioneResult,
  type AzioneSearch,
} from "../azioniProntaApi";

const STEPS = ["domande", "conferma"] as const;
type Step = (typeof STEPS)[number];

type FormProps = { search: AzioneSearch; onBody: (b: AzioneInput | null) => void };

export function AzionePage({ nome, search }: { nome: AzioneNome; search: AzioneSearch }) {
  const t = useT();
  const [step, setStep] = useState<Step>("domande");
  const [body, setBody] = useState<AzioneInput | null>(null);
  const [done, setDone] = useState<AzioneResult | null>(null);
  const preview = useMutation({ mutationFn: () => azioniApi.preview(nome, body!) });
  const apply = useMutation({ mutationFn: () => azioniApi.apply(nome, body!), onSuccess: setDone });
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
      <PageHeader path={t("configurazione.azioniPronte.path")} title={t(`configurazione.azioniPronte.${nome}.title`)} />
      <div className="flex max-w-[760px] flex-col gap-5 px-4 pb-12 md:px-7">
        {done ? (
          <Done r={done} nome={nome} />
        ) : (
          <>
            <p className="m-0 text-muted">{t(`configurazione.azioniPronte.${nome}.intro`)}</p>
            <ol
              aria-label={t("configurazione.azioniPronte.passi")}
              className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1 p-0 text-[13px]"
            >
              {STEPS.map((s, i) => (
                <li
                  key={s}
                  aria-current={s === step ? "step" : undefined}
                  className={s === step ? "font-semibold text-fg" : "text-muted"}
                >
                  {t("configurazione.azioniPronte.passo", {
                    n: i + 1,
                    name: t(`configurazione.azioniPronte.passo.${s}`),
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
                <h2 className="m-0 text-[17px] font-bold">{t("configurazione.azioniPronte.anteprima.titolo")}</h2>
                {preview.isPending && <Loading className="m-0 text-muted" />}
                {preview.data && <Sentences r={preview.data} />}
                <ErrorNote error={preview.error ?? apply.error} />
              </div>
            )}
            <div className="flex flex-wrap gap-2 pt-1">
              {idx > 0 && (
                <button type="button" className="btn min-h-11 md:min-h-0" onClick={() => goto("domande")}>
                  {t("configurazione.azioniPronte.torna")}
                </button>
              )}
              {step === "domande" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!body}
                  onClick={() => goto("conferma")}
                >
                  {t("configurazione.azioniPronte.avanti")}
                </button>
              )}
              {step === "conferma" && (
                <button
                  type="button"
                  className="btn btn-primary min-h-11 md:min-h-0"
                  disabled={!preview.data || apply.isPending}
                  onClick={() => apply.mutate()}
                >
                  {t(
                    preview.data?.needs_approval
                      ? "configurazione.azioniPronte.proponi"
                      : "configurazione.azioniPronte.conferma",
                  )}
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
function Sentences({ r }: { r: AzioneResult }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3">
      <p className="m-0">
        {t(r.applied ? "configurazione.azioniPronte.risultato" : "configurazione.azioniPronte.anteprima.intro")}
      </p>
      <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5" data-testid="azione-frasi">
        {r.sentences.map((s, i) => (
          <li key={i}>{s}</li>
        ))}
      </ul>
    </div>
  );
}

function Done({ r, nome }: { r: AzioneResult; nome: AzioneNome }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3" role="status">
      <h2 className="m-0 text-[17px] font-bold">
        {t(
          r.needs_approval ? "configurazione.azioniPronte.fatto.proposta" : "configurazione.azioniPronte.fatto.titolo",
        )}
      </h2>
      <Sentences r={r} />
      <div className="flex flex-wrap gap-x-5 gap-y-2">
        {r.links.map((l, i) => (
          <LinkTo key={i} l={l} />
        ))}
        <Link
          to="/configurazione/azioni/$nome"
          params={{ nome }}
          search={{}}
          className="text-accent underline"
          reloadDocument
        >
          {t("configurazione.azioniPronte.fatto.altra")}
        </Link>
      </div>
    </div>
  );
}

function LinkTo({ l }: { l: AzioneLink }) {
  const t = useT();
  const cls = "inline-flex min-h-11 items-center text-accent underline md:min-h-0";
  const text = t(`configurazione.azioniPronte.link.${l.kind}`);
  switch (l.kind) {
    case "process":
      return (
        <Link to="/processi/$key" params={{ key: l.key ?? "" }} className={cls}>
          {text}
        </Link>
      );
    case "template":
      return (
        <Link to="/configurazione/valutazioni" search={{ tab: "modelli", modello: l.key }} className={cls}>
          {text}
        </Link>
      );
    case "proposal":
      return (
        <Link to="/configurazione/modifiche/$id" params={{ id: l.key ?? "" }} className={cls}>
          {text}
        </Link>
      );
    case "vulns":
      return (
        <Link to="/configurazione/vulnerabilita" className={cls}>
          {text}
        </Link>
      );
    case "requirement":
      return (
        <Link to="/conformita" search={{ tab: "normative", normativa: l.extra, requisito: l.key }} className={cls}>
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
function useBody(onBody: FormProps["onBody"], body: AzioneInput, valid: boolean) {
  const sig = JSON.stringify(body) + String(valid);
  useEffect(() => {
    onBody(valid ? body : null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig]);
}

// ---------------------------------------------------------------------
// 1. Domanda nel questionario

function DomandaForm({ search, onBody }: FormProps) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["review-config"], queryFn: reviewsApi.config });
  const templates = (cfg.data?.templates ?? []).filter((x) => x.can_edit && x.current);
  const [tpl, setTpl] = useState(search.oggetto ?? "");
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
  return (
    <>
      <Row label={t("configurazione.azioniPronte.domanda.questionario")}>
        {templates.length === 0 && !cfg.isPending ? (
          <p className="m-0 text-muted">{t("configurazione.azioniPronte.domanda.nessuno")}</p>
        ) : (
          <OptionSelect
            aria-label={t("configurazione.azioniPronte.domanda.questionario")}
            value={tpl}
            onChange={(v) => {
              setTpl(v);
              setSection("");
              setQuestion("");
            }}
            options={templates.map((x) => ({ value: x.key, label: x.name }))}
          />
        )}
      </Row>
      {draft && (
        <p className="m-0 text-danger" role="alert">
          {t("configurazione.azioniPronte.domanda.bozza")}
        </p>
      )}
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label mb-1">{t("configurazione.azioniPronte.domanda.cosa")}</legend>
        <label className="flex items-center gap-2">
          <input type="radio" name="domanda-mode" checked={mode === "add"} onChange={() => setMode("add")} />
          {t("configurazione.azioniPronte.domanda.aggiungi")}
        </label>
        <label className="flex items-center gap-2">
          <input type="radio" name="domanda-mode" checked={mode === "remove"} onChange={() => setMode("remove")} />
          {t("configurazione.azioniPronte.domanda.togli")}
        </label>
      </fieldset>
      {mode === "add" ? (
        <>
          <Row label={t("configurazione.azioniPronte.domanda.testo")}>
            <input
              className="field"
              aria-label={t("configurazione.azioniPronte.domanda.testo")}
              value={label}
              maxLength={300}
              onChange={(e) => setLabel(e.target.value)}
            />
          </Row>
          <Row label={t("configurazione.azioniPronte.domanda.tipo")}>
            <OptionSelect
              aria-label={t("configurazione.azioniPronte.domanda.tipo")}
              value={type}
              onChange={setType}
              options={[
                { value: "yes_no", label: t("configurazione.azioniPronte.domanda.tipo.yes_no") },
                { value: "text", label: t("configurazione.azioniPronte.domanda.tipo.text") },
                { value: "single", label: t("configurazione.azioniPronte.domanda.tipo.single") },
              ]}
            />
          </Row>
          {type === "single" && (
            <Row
              label={t("configurazione.azioniPronte.domanda.scelte")}
              hint={t("configurazione.azioniPronte.domanda.scelteAiuto")}
            >
              <textarea
                className="field"
                rows={4}
                aria-label={t("configurazione.azioniPronte.domanda.scelte")}
                value={options}
                onChange={(e) => setOptions(e.target.value)}
              />
            </Row>
          )}
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={required} onChange={(e) => setRequired(e.target.checked)} />
            {t("configurazione.azioniPronte.domanda.obbligatoria")}
          </label>
          {sections.length > 1 && (
            <Row label={t("configurazione.azioniPronte.domanda.sezione")}>
              <OptionSelect
                aria-label={t("configurazione.azioniPronte.domanda.sezione")}
                value={section}
                onChange={setSection}
                noneLabel={t("configurazione.azioniPronte.domanda.ultimaSezione")}
                options={sections.map((s) => ({ value: s.key, label: s.title }))}
              />
            </Row>
          )}
        </>
      ) : (
        <Row label={t("configurazione.azioniPronte.domanda.quale")}>
          <OptionSelect
            aria-label={t("configurazione.azioniPronte.domanda.quale")}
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

function useProcessi(initial?: string) {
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

function ProcessoRow({ p }: { p: ReturnType<typeof useProcessi> }) {
  const t = useT();
  return (
    <Row label={t("configurazione.azioniPronte.processo")}>
      {p.items.length === 0 && !p.list.isPending ? (
        <p className="m-0 text-muted">{t("configurazione.azioniPronte.nessunProcesso")}</p>
      ) : (
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.processo")}
          value={p.key}
          onChange={p.setKey}
          options={p.items.map((x) => ({ value: x.key, label: x.name, detail: x.type_name }))}
        />
      )}
      {p.detail.data?.draft && (
        <span className="text-danger" role="alert">
          {t("configurazione.azioniPronte.bozzaAperta")}
        </span>
      )}
    </Row>
  );
}

// 2. Campo obbligatorio

function CampoForm({ search, onBody }: FormProps) {
  const t = useT();
  const p = useProcessi(search.oggetto);
  const [phase, setPhase] = useState(search.fase ?? "");
  const [field, setField] = useState("");
  const fields = (p.meta.data?.fields ?? []).filter((f) => f.key);
  const body = { process: p.key, phase, field };
  useBody(onBody, body, !!p.key && !!phase && !!field && !p.detail.data?.draft);
  return (
    <>
      <ProcessoRow p={p} />
      <Row label={t("configurazione.azioniPronte.campo.fase")} hint={t("configurazione.azioniPronte.campo.faseAiuto")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.campo.fase")}
          value={phase}
          onChange={setPhase}
          options={p.phases.map((x) => ({ value: x.name, label: x.name }))}
        />
      </Row>
      <Row label={t("configurazione.azioniPronte.campo.campo")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.campo.campo")}
          value={field}
          onChange={setField}
          options={fields.map((f) => ({ value: f.key, label: f.name }))}
        />
      </Row>
    </>
  );
}

// 5. Passaggio per tornare indietro

function IndietroForm({ search, onBody }: FormProps) {
  const t = useT();
  const p = useProcessi(search.oggetto);
  const [from, setFrom] = useState(search.fase ?? "");
  const [to, setTo] = useState("");
  const [roles, setRoles] = useState<string[]>([]);
  const body = { process: p.key, from, to, roles };
  useBody(onBody, body, !!p.key && !!from && !!to && from !== to && !p.detail.data?.draft);
  const phaseOpts = p.phases.map((x) => ({ value: x.name, label: x.name }));
  return (
    <>
      <ProcessoRow p={p} />
      <Row label={t("configurazione.azioniPronte.indietro.da")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.indietro.da")}
          value={from}
          onChange={setFrom}
          options={phaseOpts}
        />
      </Row>
      <Row label={t("configurazione.azioniPronte.indietro.a")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.indietro.a")}
          value={to}
          onChange={setTo}
          options={phaseOpts.filter((o) => o.value !== from)}
        />
      </Row>
      <fieldset className="m-0 flex max-w-[460px] flex-col gap-2 border-0 p-0">
        <legend className="label mb-1">{t("configurazione.azioniPronte.indietro.chi")}</legend>
        <span className="text-[13px] text-muted">
          {t(
            roles.length === 0
              ? "configurazione.azioniPronte.indietro.chiunque"
              : "configurazione.azioniPronte.indietro.soloRuoli",
          )}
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
      <Row label={t("configurazione.azioniPronte.sla.gravita")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.sla.gravita")}
          value={severity}
          onChange={setSeverity}
          options={SEVERITIES.map((s) => ({ value: s, label: SEV_NAME[s] }))}
        />
      </Row>
      <Row label={t("configurazione.azioniPronte.sla.criticita")}>
        <OptionSelect
          aria-label={t("configurazione.azioniPronte.sla.criticita")}
          value={criticality}
          onChange={setCriticality}
          noneLabel={t("configurazione.azioniPronte.sla.tutte")}
          options={CRITICALITIES.map((c) => ({ value: c, label: CRIT_NAME[c] }))}
        />
      </Row>
      <Row
        label={t("configurazione.azioniPronte.sla.giorni")}
        hint={
          today.length ? t("configurazione.azioniPronte.sla.oggi", { days: [...new Set(today)].join(", ") }) : undefined
        }
      >
        <input
          className="field max-w-[140px]"
          type="number"
          min={1}
          max={3650}
          inputMode="numeric"
          aria-label={t("configurazione.azioniPronte.sla.giorni")}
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
  const preset = search.oggetto ?? "";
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
        <Row label={t("configurazione.azioniPronte.norma.norma")}>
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
          <Row label={t("configurazione.azioniPronte.norma.normativa")}>
            <OptionSelect
              aria-label={t("configurazione.azioniPronte.norma.normativa")}
              value={fw}
              onChange={(v) => {
                setFw(v);
                setReq("");
              }}
              options={frameworks.map((f) => ({ value: f.key, label: f.name }))}
            />
          </Row>
          <Row label={t("configurazione.azioniPronte.norma.requisito")}>
            <OptionSelect
              aria-label={t("configurazione.azioniPronte.norma.requisito")}
              value={req}
              onChange={setReq}
              options={(cov.data?.items ?? [])
                .filter((i) => i.assessable)
                .map((i) => ({ value: i.id, label: `${i.ref} ${i.title}` }))}
            />
          </Row>
        </>
      )}
      <Row label={t("configurazione.azioniPronte.norma.applicazione")}>
        <EntitySelect
          kind="application"
          aria-label={t("configurazione.azioniPronte.norma.applicazione")}
          value={app}
          onChange={setApp}
        />
      </Row>
    </>
  );
}

const FORMS: Record<AzioneNome, (p: FormProps) => ReactNode> = {
  domanda: DomandaForm,
  campo: CampoForm,
  indietro: IndietroForm,
  sla: SlaForm,
  norma: NormaForm,
};
