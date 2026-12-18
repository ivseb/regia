import { GuidedEntry } from "./GuidedEntry";
import { BriefEntry, appendBrief, appendBriefText } from "./BriefEntry";
import { EntitySelect, Select } from "../select";
import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, collab, type NewRequest as NewRequestBody } from "../api";
import { PageHeader, useMe } from "../shell";
import { DRIVERS, ErrorNote, mainPath, useInvioUnico } from "../ui";
import { fieldsApi } from "../fieldsApi";
import { useTypeNames } from "../typesApi";
import { CustomFieldsForm, defaultsOf, formFacts, payloadOf } from "../fields";
import { useT } from "../i18n/react";
import { aiApi } from "../aiApi";
import { CreateAssistant } from "./CreateAssistant";

// Nomi dei driver nelle condizioni (come demand.driverNames sul server): valori da confrontare, non testi.
// i18n-ok: valori delle condizioni
const DRIVER_FACTS: Record<string, string> = {
  strategic: "strategico",
  regulatory: "normativo",
  operational: "operativo",
  efficiency: "efficienza",
  risk: "rischio",
};

function Field({ label, hint, children, wide }: { label: string; hint?: string; children: ReactNode; wide?: boolean }) {
  return (
    <label className={`flex flex-col gap-1.5 ${wide ? "md:col-span-2" : ""}`}>
      <span className="label">{label}</span>
      {children}
      {hint && <span className="text-[12px] text-muted">{hint}</span>}
    </label>
  );
}

export function NewRequest() {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const tn = useTypeNames();
  // Il server crea una richiesta solo con element.write o portal.submit: senza, una pagina che lo dice.
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions;
  const [quick, setQuick] = useState(false);
  const [file, setFile] = useState<File>();
  const [partial, setPartial] = useState<{ key: string; error: unknown }>();
  const canAttach = perms?.some((k) => ["*", "element.write", "comment.write"].includes(k));
  const canCreate = !perms || perms.includes("*") || perms.includes("element.write") || perms.includes("portal.submit");
  const [f, setF] = useState({
    title: "",
    description: "",
    sponsor_id: "",
    business_owner_id: "",
    requesting_unit_id: "",
    driver: "",
    is_mandatory: false,
    regulatory_deadline: "",
    desired_date: "",
  });
  // Campi personalizzati del tipo (Configurazione → Campi), con predefiniti e visibilità.
  const typeFields = useQuery({
    queryKey: ["type-fields", "business_request"],
    queryFn: () => fieldsApi.typeFields("business_request"),
  });
  const type = useQuery({
    queryKey: ["type", "business_request"],
    queryFn: () => api.type("business_request"),
    staleTime: 300_000,
  });
  const fields = useMemo(() => typeFields.data?.items ?? [], [typeFields.data]);
  const [custom, setCustom] = useState<Record<string, unknown>>({});
  // Asset logici proposti dall'assistente alla creazione e accettati: si citano dopo il salvataggio.
  const [links, setLinks] = useState<string[]>([]);
  useEffect(() => setCustom((c) => ({ ...defaultsOf(fields), ...c })), [fields]);
  const initial = type.data ? mainPath(type.data.states)[0]?.name : undefined;
  const facts = formFacts(fields, custom, {
    // i18n-ok: valore di confronto delle condizioni
    tipo: ["business_request", type.data?.name ?? "Richiesta"],
    ...(initial ? { fase: [initial], stato: [initial] } : {}),
    ...(f.driver ? { driver: [f.driver, DRIVER_FACTS[f.driver] ?? f.driver] } : {}),
    obbligatoria: [f.is_mandatory],
    ...(f.desired_date ? { data_desiderata: [f.desired_date] } : {}),
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });

  const create = useInvioUnico({
    mutationFn: () => {
      const body: NewRequestBody = { title: f.title, description: f.description, is_mandatory: f.is_mandatory };
      if (f.sponsor_id) body.sponsor_id = f.sponsor_id;
      if (f.business_owner_id) body.business_owner_id = f.business_owner_id;
      if (f.requesting_unit_id) body.requesting_unit_id = f.requesting_unit_id;
      if (f.driver) body.driver = f.driver;
      if (f.is_mandatory && f.regulatory_deadline) body.regulatory_deadline = f.regulatory_deadline;
      if (f.desired_date) body.desired_date = f.desired_date;
      const fields = payloadOf(typeFields.data?.items ?? [], custom, facts);
      if (Object.keys(fields).length) body.fields = fields;
      return api.createRequest(body);
    },
    onSuccess: async (el) => {
      qc.invalidateQueries({ queryKey: ["ai-status"] });
      // Un collegamento che non riesce non ferma la creazione: la richiesta esiste già.
      if (links.length) await aiApi.cardLinks(el.key, links).catch(() => null);
      qc.invalidateQueries({ queryKey: ["search"] });
      if (file && canAttach) {
        try {
          await collab.upload(el.key, file);
        } catch (error) {
          setPartial({ key: el.key, error });
          return;
        }
      }
      navigate({ to: "/e/$key", params: { key: el.key } });
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!partial && (!quick || (f.business_owner_id && f.description.trim()))) create.mutate();
  }

  if (partial)
    return (
      <section className="mx-5 my-6 flex max-w-xl flex-col gap-3">
        <p role="status">{t("percorsi.saved", { key: partial.key })}</p>
        <ErrorNote error={partial.error} />
        <Link to="/e/$key" params={{ key: partial.key }}>
          {t("percorsi.open", { key: partial.key })}
        </Link>
      </section>
    );
  if (!canCreate) {
    return (
      <>
        <PageHeader
          path={t("lavoro.newrequest.path")}
          title={tn.create("business_request", t("lavoro.newrequest.typeFallback"))}
        />
        <p role="status" className="m-0 max-w-[70ch] px-4 text-muted md:px-7">
          {t("shell.ritocchi.nonPuoiCreareRichieste")}
        </p>
      </>
    );
  }

  return (
    <>
      <PageHeader
        path={t("lavoro.newrequest.path")}
        title={tn.create("business_request", t("lavoro.newrequest.typeFallback"))}
      />
      <div className="mb-5 max-w-4xl px-4 md:px-7">
        <GuidedEntry />
        <label className="mb-2 flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            checked={quick}
            disabled={create.isPending}
            data-testid="request-minimal"
            onChange={(e) => {
              setQuick(e.target.checked);
              if (e.target.checked)
                setF((old) => ({
                  ...old,
                  business_owner_id: old.business_owner_id || me.data?.active_tenant?.member_id || "",
                }));
            }}
          />
          {t("percorsi.quick")}
        </label>
        {quick ? (
          <p className="m-0 text-muted">{t("percorsi.quickHelp")}</p>
        ) : (
          <BriefEntry
            targets={fields.filter((field) => !field.visible_when)}
            onApply={(value, extra) => {
              setF((x) => appendBrief(x, value));
              setCustom((x) => appendBriefText(x, extra));
            }}
          />
        )}
      </div>
      <form onSubmit={submit} className="grid max-w-4xl grid-cols-1 gap-x-8 gap-y-5 px-4 md:px-7 pb-10 md:grid-cols-2">
        <Field label={t("lavoro.newrequest.title")} wide>
          <input
            className="field text-[16px] font-semibold"
            required
            maxLength={500}
            value={f.title}
            onChange={set("title")}
            placeholder={t("lavoro.newrequest.titlePh")}
          />
        </Field>
        <Field label={t("lavoro.newrequest.need")} hint={t("lavoro.newrequest.needHint")} wide>
          <textarea required={quick} className="field min-h-32" value={f.description} onChange={set("description")} />
        </Field>
        {(!quick || !!f.sponsor_id || links.length > 0) && (
          <>
            <CreateAssistant
              type="business_request"
              title={f.title}
              description={f.description}
              links={links}
              onLinks={setLinks}
              onAccept={(p) => {
                if (p.key === "driver") setF((x) => ({ ...x, driver: String(p.value) }));
                else setCustom((c) => ({ ...c, [p.key]: p.value }));
              }}
            />
            <Field label={t("lavoro.newrequest.sponsor")} hint={t("lavoro.newrequest.sponsorHint")}>
              <EntitySelect
                kind="member"
                className="field"
                noneLabel={t("lavoro.newrequest.tbd")}
                value={f.sponsor_id}
                onChange={(v) => setF((x) => ({ ...x, sponsor_id: v }))}
              />
            </Field>
          </>
        )}
        <Field label={t("lavoro.newrequest.owner")}>
          <EntitySelect
            kind="member"
            className="field"
            noneLabel={t("lavoro.newrequest.tbd")}
            value={f.business_owner_id}
            onChange={(v) => setF((x) => ({ ...x, business_owner_id: v }))}
          />
        </Field>
        {canAttach && (
          <Field label={t("percorsi.file")}>
            <input
              type="file"
              className="field max-w-full"
              disabled={create.isPending}
              onChange={(e) => setFile(e.currentTarget.files?.[0])}
            />
          </Field>
        )}
        {(!quick || f.is_mandatory || !!f.driver || !!f.requesting_unit_id || !!f.desired_date) && (
          <>
            <Field label={t("lavoro.newrequest.unit")}>
              <EntitySelect
                kind="unit"
                className="field"
                noneLabel={t("lavoro.newrequest.noUnit")}
                value={f.requesting_unit_id}
                onChange={(v) => setF((x) => ({ ...x, requesting_unit_id: v }))}
              />
            </Field>
            <Field label={t("lavoro.newrequest.driver")}>
              <Select className="field" value={f.driver} onChange={set("driver")}>
                <option value="">{t("lavoro.newrequest.tbd")}</option>
                {Object.entries(DRIVERS).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t("lavoro.newrequest.desired")}>
              <input className="field" type="date" value={f.desired_date} onChange={set("desired_date")} />
            </Field>
            <div className="flex flex-col gap-3 border-t border-hair pt-4 md:col-span-2">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  className="size-4 accent-[var(--accent)]"
                  checked={f.is_mandatory}
                  onChange={(e) => setF({ ...f, is_mandatory: e.target.checked })}
                />
                <span className="font-semibold">{t("lavoro.newrequest.mandatory")}</span>
                <span className="text-muted">{t("lavoro.newrequest.mandatoryHint")}</span>
              </label>
              {f.is_mandatory && (
                <Field label={t("lavoro.newrequest.deadline")}>
                  <input
                    className="field max-w-xs"
                    type="date"
                    required
                    value={f.regulatory_deadline}
                    onChange={set("regulatory_deadline")}
                  />
                </Field>
              )}
            </div>
          </>
        )}
        <CustomFieldsForm
          fields={fields}
          values={custom}
          onChange={(k, v) => setCustom((c) => ({ ...c, [k]: v }))}
          facts={facts}
        />
        <div className="flex flex-col gap-3 md:col-span-2">
          <ErrorNote error={create.error} />
          <div className="flex gap-2">
            <button
              className="btn btn-primary"
              disabled={create.isPending || (quick && (!f.description.trim() || !f.business_owner_id))}
            >
              {create.isPending ? t("lavoro.newrequest.saving") : t("lavoro.newrequest.create")}
            </button>
            <button type="button" className="btn" onClick={() => navigate({ to: "/richieste" })}>
              {t("lavoro.newrequest.cancel")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("lavoro.newrequest.note")}</p>
        </div>
      </form>
    </>
  );
}
