// «Cosa si chiede»: la richiesta del business letta come un documento. La descrizione e i campi di testo con resa
// Markdown (obiettivi, requisiti…) sono sezioni impaginate come le pagine della Knowledge; sotto, una riga con i dati
// principali che il dettaglio già porta. Chi può modificare la richiesta cambia ogni sezione dove la legge.
// Lo stesso contenuto, in sola lettura, sta nella Panoramica del progetto («La richiesta del business»).
import { useEffect, useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../api";
import type { FieldView } from "../../api/fieldsApi";
import { canCorrectNow, isEmpty, useCanEditData, useSaveField } from "../../components/fields";
import { PageMarkdown } from "../../components/kbMarkdown";
import { plandocApi } from "../../api/docplanApi";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date, euroRange } from "../../components/ui";
import { periodLabel } from "./quarters";
import { useDrivers } from "../../components/drivers";
import { REMEDY_EVENT, type RemedyEvent } from "../../components/Remedy";

/** I campi che la scheda mostra qui, in forma di documento: testo con resa Markdown, a valore singolo, non archiviati. */
export function fieldsInBox(detail: ElementDetail): FieldView[] {
  return (detail.custom_fields ?? []).filter(
    (f) => f.visible && f.data_type === "text" && !!f.settings.markdown && !f.multi && !f.archived,
  );
}

/** Il dettaglio senza i campi che stanno già in «Cosa si chiede»: il pannello «Campi» non li ripete. */
export function withoutAsk(detail: ElementDetail): ElementDetail {
  if (detail.element.type !== "business_request") return detail;
  const inside = new Set(fieldsInBox(detail).map((f) => f.key));
  if (inside.size === 0) return detail;
  return { ...detail, custom_fields: (detail.custom_fields ?? []).filter((f) => !inside.has(f.key)) };
}

type Heading = "h4" | "h5";
type Section = { id: string; title: string; text: string; can: boolean; missing: boolean; field?: FieldView };
type Fact = { id: string; label: string; value: string };

/** skipBody: testo già mostrato altrove nella pagina (la descrizione del progetto nato dalla richiesta): non si ripete. */
function useModel(detail: ElementDetail, editable: boolean, skipBody = "") {
  const t = useT();
  const drivers = useDrivers();
  const mayEdit = useCanEditData(detail);
  const can = editable && mayEdit;
  const own = detail.element.body_text ?? "";
  const body = skipBody.trim() && own.trim() === skipBody.trim() ? "" : own;
  const sections: Section[] = [
    { id: "descrizione", title: t("whatIsAsked.description"), text: body.trim() ? body : "", can, missing: false },
    ...fieldsInBox(detail).map((f) => {
      const v = typeof f.value === "string" ? f.value : "";
      // Bloccato dalla fase: si legge soltanto (chi può correggerlo sì, e il server gli chiede il motivo).
      return {
        id: `campo-${f.key}`,
        title: f.name,
        text: v.trim() ? v : "",
        can: f.locked ? editable && canCorrectNow(detail, f.locked) : can,
        missing: f.required_now && isEmpty(f.value),
        field: f,
      };
    }),
  ].filter((s) => s.text || s.can);
  const names = (...roles: string[]) =>
    [...new Set(detail.stakeholders.filter((s) => roles.includes(s.role) && s.name).map((s) => s.name))].join(", ");
  const d = detail.demand;
  const raw: [string, string, string][] = [
    ["requester", t("whatIsAsked.f.requester"), names("requester", "business_owner")],
    ["sponsor", t("whatIsAsked.f.sponsor"), names("sponsor")],
    ["unit", t("whatIsAsked.f.unit"), d?.requesting_unit ?? ""],
    ["driver", t("whatIsAsked.f.driver"), d?.driver ? drivers.name(d.driver) : ""],
    ["desired", t("whatIsAsked.f.desired"), d?.desired_date ? date(d.desired_date) : ""],
    ["period", t("whatIsAsked.f.period"), periodLabel(d?.period_from, d?.period_to, t)],
    ["deadline", t("whatIsAsked.f.deadline"), d?.regulatory_deadline ? date(d.regulatory_deadline) : ""],
    [
      "estimate",
      t("whatIsAsked.f.estimate"),
      d && (d.estimate_low_cents != null || d.estimate_high_cents != null)
        ? euroRange(d.estimate_low_cents, d.estimate_high_cents)
        : "",
    ],
  ];
  const facts: Fact[] = raw.filter(([, , v]) => v).map(([id, label, value]) => ({ id, label, value }));
  return { sections, facts, can };
}

function Documento({
  detail,
  model,
  clamp,
  heading,
}: {
  detail: ElementDetail;
  model: ReturnType<typeof useModel>;
  clamp: boolean;
  heading: Heading;
}) {
  const t = useT();
  const { sections, facts, can } = model;
  const save = useSaveField(detail);
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const [expanded, setExpanded] = useState<string[]>([]);
  const ctl = useId();
  const H = heading;
  const open = (s: Section) => {
    setDraft(s.text);
    save.reset();
    setEditing(s.id);
  };
  // «Compila il campo» dal controllo dei requisiti: se il campo sta qui apre il suo editor.
  useEffect(() => {
    if (!can) return;
    const on = (e: Event) => {
      const r = (e as RemedyEvent).detail;
      const s = r?.kind === "field" && r.target ? sections.find((x) => x.field?.key === r.target && x.can) : undefined;
      if (!s) return;
      setDraft(s.text);
      setEditing(s.id);
    };
    window.addEventListener(REMEDY_EVENT, on);
    return () => window.removeEventListener(REMEDY_EVENT, on);
  }, [can, sections]);
  // Un capitolo lungo mostra l'inizio e si apre da sé: gli altri restano a portata d'occhio.
  const long = (x: Section) => x.text.length > 600 || x.text.split("\n").filter((r) => r.trim()).length > 10;
  // I capitoli vuoti stanno in una riga sola: un invito, non una fila di titoli senza testo.
  const written = sections.filter((s) => s.text || s.missing || editing === s.id);
  const blank = sections.filter((s) => !written.includes(s));
  const submit = (s: Section) => {
    const patch = s.field ? { fields: { [s.field.key]: draft.trim() ? draft : null } } : { body_text: draft };
    save.mutate(patch, { onSuccess: () => setEditing(null) });
  };
  return (
    <div className="flex min-w-0 flex-col gap-3">
      {sections.length > 0 && (
        <>
          <div className="flex min-w-0 flex-col gap-5" data-testid="cosa-testo">
            {written.map((s) => (
              <section
                key={s.id}
                id={s.id === "descrizione" ? "descrizione-scheda" : undefined}
                className="flex scroll-mt-24 flex-col gap-1.5"
                aria-labelledby={`${ctl}-${s.id}`}
                data-rimedio={s.field ? `field:${s.field.key}` : undefined}
              >
                <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                  <H id={`${ctl}-${s.id}`} className="m-0 text-[15px] font-bold">
                    {s.title}
                    {s.missing && (
                      <span className="ml-2 text-[11.5px] font-normal text-muted">{t("fields.toFill")}</span>
                    )}
                  </H>
                  {s.can && s.text && editing !== s.id && (
                    <button
                      type="button"
                      className="min-h-6 text-[12px] text-accent underline"
                      aria-label={t("whatIsAsked.editName", { name: s.title })}
                      onClick={() => open(s)}
                    >
                      {t("whatIsAsked.edit")}
                    </button>
                  )}
                </div>
                {editing === s.id ? (
                  <form
                    className="flex flex-col gap-2"
                    onSubmit={(e) => {
                      e.preventDefault();
                      submit(s);
                    }}
                  >
                    <label className="sr-only" htmlFor={`${ctl}-t-${s.id}`}>
                      {s.title}
                    </label>
                    <textarea
                      id={`${ctl}-t-${s.id}`}
                      className="field min-h-40 leading-relaxed"
                      autoFocus
                      value={draft}
                      onChange={(e) => setDraft(e.target.value)}
                      onKeyDown={(e) => e.key === "Escape" && setEditing(null)}
                    />
                    <span className="flex flex-wrap items-center gap-2">
                      <button className="btn btn-primary" disabled={save.isPending}>
                        {t("work.elementpage.save")}
                      </button>
                      <button type="button" className="btn" onClick={() => setEditing(null)}>
                        {t("work.elementpage.cancel")}
                      </button>
                    </span>
                    <ErrorNote error={save.error} />
                  </form>
                ) : s.text ? (
                  <>
                    <div
                      id={`${ctl}-x-${s.id}`}
                      className={`min-w-0 max-w-full break-words leading-relaxed ${clamp && long(s) && !expanded.includes(s.id) ? "max-h-60 overflow-hidden" : "overflow-x-auto"}`}
                      data-testid="cosa-sezione-testo"
                    >
                      <PageMarkdown text={s.text} compact />
                    </div>
                    {clamp && long(s) && (
                      <button
                        type="button"
                        className="min-h-6 self-start text-[12.5px] text-accent underline"
                        aria-expanded={expanded.includes(s.id)}
                        aria-controls={`${ctl}-x-${s.id}`}
                        aria-label={`${t(expanded.includes(s.id) ? "whatIsAsked.less" : "whatIsAsked.more")}: ${s.title}`}
                        onClick={() =>
                          setExpanded((v) => (v.includes(s.id) ? v.filter((k) => k !== s.id) : [...v, s.id]))
                        }
                        data-testid="cosa-mostra-tutto"
                      >
                        {t(expanded.includes(s.id) ? "whatIsAsked.less" : "whatIsAsked.more")}
                      </button>
                    )}
                  </>
                ) : (
                  <button
                    type="button"
                    className="min-h-6 self-start text-left text-accent underline"
                    onClick={() => open(s)}
                  >
                    {s.field ? t("whatIsAsked.addField", { name: s.title }) : t("whatIsAsked.addDescription")}
                  </button>
                )}
              </section>
            ))}
          </div>
          {blank.length > 0 && (
            <p className="m-0 flex flex-wrap items-baseline gap-x-4 gap-y-1 text-[13px]" data-testid="cosa-vuoti">
              <span className="text-muted">{t("requestPage.empty")}</span>
              {blank.map((s) => (
                <button
                  key={s.id}
                  type="button"
                  className="min-h-6 text-left text-accent underline"
                  aria-label={s.field ? t("whatIsAsked.addField", { name: s.title }) : t("whatIsAsked.addDescription")}
                  onClick={() => open(s)}
                >
                  {s.title}
                </button>
              ))}
            </p>
          )}
        </>
      )}
      {facts.length > 0 && (
        <dl
          className={`m-0 flex flex-wrap gap-x-6 gap-y-2 text-[13px] ${sections.length > 0 ? "border-t border-hair pt-3" : ""}`}
          aria-label={t("whatIsAsked.facts")}
          data-testid="cosa-fatti"
        >
          {facts.map((f) => (
            <div key={f.id} className="flex min-w-0 flex-col" data-fact={f.id}>
              <dt className="label text-muted">{f.label}</dt>
              <dd className="m-0 break-words">{f.value}</dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  );
}

/** Scheda della richiesta: il riquadro «Cosa si chiede», al posto della descrizione nuda. */
export function WhatIsAsked({ detail }: { detail: ElementDetail }) {
  const t = useT();
  // I dati principali stanno di lato (RequestSide): qui c'è solo il testo. Senza testo né azioni il riquadro non esiste.
  const model = { ...useModel(detail, true), facts: [] };
  if (model.sections.length === 0) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("whatIsAsked.title")} data-testid="cosa-si-chiede">
      <SectionTitle>{t("whatIsAsked.title")}</SectionTitle>
      <div className="max-w-3xl min-w-0">
        <Documento detail={detail} model={model} clamp heading="h4" />
      </div>
    </section>
  );
}

type Req = { id: string; key: string; title: string; state: string; restricted?: boolean };

function RequestRead({ r, skipBody }: { r: Req; skipBody: string }) {
  const t = useT();
  // Stessa chiave della scheda della richiesta: se è già stata aperta non si rilegge. Senza diritto di lettura (403, 404)
  // restano il titolo e la fase, senza errore.
  const q = useQuery({
    queryKey: ["element", r.key],
    queryFn: () => api.element(r.key),
    enabled: !r.restricted,
    retry: false,
  });
  return (
    <li
      className="flex min-w-0 flex-col gap-3 border-b border-hair pb-4"
      data-testid="richiesta-del-business"
      data-request={r.key}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        {r.restricted ? (
          <h4 className="m-0 text-[15px] font-bold text-muted">{t("projects.restricted")}</h4>
        ) : (
          <h4 className="m-0 min-w-0 text-[15px] font-bold">
            <Link
              to="/e/$key"
              params={{ key: r.key }}
              className="inline-flex min-h-[44px] flex-wrap items-center gap-x-2 text-accent no-underline hover:underline md:min-h-0"
            >
              <span className="font-mono text-[12px] font-medium">{r.key}</span>
              <span className="text-fg">{r.title}</span>
            </Link>
          </h4>
        )}
        {!r.restricted && (
          <span className="text-[12.5px] text-muted">{t("whatIsAsked.project.phase", { phase: r.state })}</span>
        )}
      </div>
      {q.data && <ReadBody detail={q.data} skipBody={skipBody} />}
    </li>
  );
}

function ReadBody({ detail, skipBody }: { detail: ElementDetail; skipBody: string }) {
  const model = useModel(detail, false, skipBody);
  if (model.sections.length === 0 && model.facts.length === 0) return null;
  return <Documento detail={detail} model={model} clamp heading="h5" />;
}

/** Il documento dei requisiti di business (BR) del progetto, se il piano documentale lo prevede: stato e link alla pagina. */
function BRRow({ projectKey }: { projectKey: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["docplan", "project", projectKey],
    queryFn: () => plandocApi.forProject(projectKey),
    retry: false,
  });
  // Il documento si riconosce dalla chiave della riga del piano, non dal nome.
  const br = q.data?.items.find((x) => x.row_key === "requisiti_business" && x.status !== "cancelled" && !!x.page_key);
  if (!br) return null;
  const stato =
    br.status === "accepted"
      ? t("whatIsAsked.brief.approvato")
      : br.status === "delivered"
        ? t("whatIsAsked.brief.revisione")
        : t("whatIsAsked.brief.bozza");
  return (
    <div
      className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair pb-3 text-[13px]"
      data-testid="riga-br"
    >
      <h4 className="m-0 text-[15px] font-bold">{t("whatIsAsked.brief.titolo")}</h4>
      <span className="font-mono text-[12px]" data-testid="riga-br-stato">
        {stato}
      </span>
      <Link to="/documents/$key" params={{ key: br.page_key! }} className="text-accent underline">
        {t("whatIsAsked.brief.open")}
      </Link>
    </div>
  );
}

/** Panoramica del progetto: «La richiesta del business», una voce per ogni richiesta da cui nasce. Senza richieste, niente. */
export function BusinessRequest({ requests, projectKey }: { requests: Req[]; projectKey?: string }) {
  const t = useT();
  // La descrizione del progetto nato dalla richiesta è la stessa della richiesta: sta già in testa alla scheda.
  const prj = useQuery({
    queryKey: ["element", projectKey],
    queryFn: () => api.element(projectKey ?? ""),
    enabled: !!projectKey && requests.length > 0,
    retry: false,
  });
  if (requests.length === 0) return null;
  const skipBody = prj.data?.element.body_text ?? "";
  return (
    <section
      className="flex max-w-3xl flex-col gap-2"
      aria-label={t("whatIsAsked.project.title")}
      data-testid="richiesta-del-business-riquadro"
    >
      <SectionTitle>{t("whatIsAsked.project.title")}</SectionTitle>
      {projectKey && <BRRow projectKey={projectKey} />}
      <ul className="m-0 flex list-none flex-col gap-4 p-0">
        {requests.map((r) => (
          <RequestRead key={r.id} r={r} skipBody={skipBody} />
        ))}
      </ul>
    </section>
  );
}
