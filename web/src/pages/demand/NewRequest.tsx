import { GuidedEntry } from "../guided/GuidedEntry";
import { useDrivers } from "../../components/drivers";
import { BriefEntry, appendBrief, appendBriefText } from "../brief/BriefEntry";
import { EntitySelect, Select } from "../../components/select";
import { useSponsor } from "../../components/sponsor";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { useEffect, useMemo, useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, collab, type NewRequest as NewRequestBody } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { opensRequestsAnywhere } from "../../lib/orgReach";
import { ErrorNote, mainPath, useSingleSubmission } from "../../components/ui";
import { fieldsApi } from "../../api/fieldsApi";
import { useTypeNames } from "../../api/typesApi";
import { CustomFieldsForm, defaultsOf, formFacts, payloadOf } from "../../components/fields";
import { useT } from "../../i18n/react";
import { aiApi } from "../../api/aiApi";
import { CreateAssistant } from "../ai/CreateAssistant";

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
  const drivers = useDrivers();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const tn = useTypeNames();
  // Il server crea una richiesta per chi le apre sull'organizzazione, con il portale, o nelle unità di
  // request_units (allora si sceglie l'unità responsabile): senza, una pagina che lo dice.
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions;
  const unitChoices = opensRequestsAnywhere(me.data) ? [] : (me.data?.active_tenant?.request_units ?? []);
  const [quick, setQuick] = useState(false);
  const [file, setFile] = useState<File>();
  const [partial, setPartial] = useState<{ key: string; error: unknown }>();
  const canAttach = perms?.some((k) => ["*", "element.write", "comment.write"].includes(k));
  const canCreate =
    !perms || opensRequestsAnywhere(me.data) || perms.includes("portal.submit") || unitChoices.length > 0;
  const [unitId, setUnitId] = useState("");
  // Chi apre richieste ovunque dice di quale unità è; gli altri scelgono tra le loro, partendo dal proprio reparto.
  const owner = useOwnerUnit();
  const asksOwner = opensRequestsAnywhere(me.data) && owner.asks;
  const home = me.data?.active_tenant?.owner_units?.mine ?? [];
  const inUnits = [unitId, ...home.map((u) => u.id), unitChoices[0]?.id].find((id) =>
    unitChoices.some((u) => u.id === id),
  );
  const ownerUnit = asksOwner ? owner.unitId : inUnits;
  const [f, setF] = useState({
    title: "",
    description: "",
    business_owner_id: "",
    requesting_unit_id: "",
    driver: "",
    is_mandatory: false,
    regulatory_deadline: "",
    desired_date: "",
  });
  const sponsor = useSponsor(f.requesting_unit_id || ownerUnit);
  // Nel modulo breve il campo non si vede: parte solo uno sponsor già scelto dalla persona.
  const sponsorId = quick ? sponsor.chosen : sponsor.value;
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
    ...(f.driver ? { driver: drivers.words(f.driver) } : {}),
    obbligatoria: [f.is_mandatory],
    ...(f.desired_date ? { data_desiderata: [f.desired_date] } : {}),
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });

  const create = useSingleSubmission({
    mutationFn: () => {
      const body: NewRequestBody = { title: f.title, description: f.description, is_mandatory: f.is_mandatory };
      if (ownerUnit) body.unit_id = ownerUnit;
      if (sponsorId) body.sponsor_id = sponsorId;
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
        <p role="status">{t("requestPaths.saved", { key: partial.key })}</p>
        <ErrorNote error={partial.error} />
        <Link to="/e/$key" params={{ key: partial.key }}>
          {t("requestPaths.open", { key: partial.key })}
        </Link>
      </section>
    );
  if (!canCreate) {
    return (
      <>
        <PageHeader
          path={t("work.newrequest.path")}
          title={tn.create("business_request", t("work.newrequest.typeFallback"))}
        />
        <p role="status" className="m-0 max-w-[70ch] px-4 text-muted md:px-7">
          {t("shell.tweaks.cannotCreateRequests")}
        </p>
      </>
    );
  }

  return (
    <>
      <PageHeader
        path={t("work.newrequest.path")}
        title={tn.create("business_request", t("work.newrequest.typeFallback"))}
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
          {t("requestPaths.quick")}
        </label>
        {quick ? (
          <p className="m-0 text-muted">{t("requestPaths.quickHelp")}</p>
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
        <Field label={t("work.newrequest.title")} wide>
          <input
            className="field text-[16px] font-semibold"
            required
            maxLength={500}
            value={f.title}
            onChange={set("title")}
            placeholder={t("work.newrequest.titlePh")}
          />
        </Field>
        <Field label={t("work.newrequest.need")} hint={t("work.newrequest.needHint")} wide>
          <textarea required={quick} className="field min-h-32" value={f.description} onChange={set("description")} />
        </Field>
        {asksOwner && <OwnerUnitField unit={owner} />}
        {unitChoices.length > 0 && (
          <Field label={t("work.newrequest.ownerUnit")} hint={t("work.newrequest.ownerUnitHint")}>
            <Select className="field" required value={ownerUnit} onChange={(e) => setUnitId(e.target.value)}>
              {unitChoices.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.name}
                </option>
              ))}
            </Select>
          </Field>
        )}
        {(!quick || !!sponsorId || links.length > 0) && (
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
            <Field
              label={t("work.newrequest.sponsor")}
              hint={
                sponsorId && sponsor.proposal
                  ? t("sponsorProposal.why", { unit: sponsor.proposal.unit })
                  : t("work.newrequest.sponsorHint")
              }
            >
              <EntitySelect
                kind="member"
                className="field"
                noneLabel={t("work.newrequest.tbd")}
                value={sponsorId}
                onChange={sponsor.set}
              />
            </Field>
          </>
        )}
        <Field label={t("work.newrequest.owner")}>
          <EntitySelect
            kind="member"
            className="field"
            noneLabel={t("work.newrequest.tbd")}
            value={f.business_owner_id}
            onChange={(v) => setF((x) => ({ ...x, business_owner_id: v }))}
          />
        </Field>
        {canAttach && (
          <Field label={t("requestPaths.file")}>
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
            <Field label={t("work.newrequest.unit")}>
              <EntitySelect
                kind="unit"
                className="field"
                noneLabel={t(ownerUnit ? "work.newrequest.sameUnit" : "work.newrequest.noUnit")}
                value={f.requesting_unit_id}
                onChange={(v) => setF((x) => ({ ...x, requesting_unit_id: v }))}
              />
            </Field>
            <Field label={t("work.newrequest.driver")}>
              <Select className="field" value={f.driver} onChange={set("driver")}>
                <option value="">{t("work.newrequest.tbd")}</option>
                {drivers.active.map(({ key: k, name: v }) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t("work.newrequest.desired")}>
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
                <span className="font-semibold">{t("work.newrequest.mandatory")}</span>
                <span className="text-muted">{t("work.newrequest.mandatoryHint")}</span>
              </label>
              {f.is_mandatory && (
                <Field label={t("work.newrequest.deadline")}>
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
              {create.isPending ? t("work.newrequest.saving") : t("work.newrequest.create")}
            </button>
            <button type="button" className="btn" onClick={() => navigate({ to: "/requests" })}>
              {t("work.newrequest.cancel")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("work.newrequest.note")}</p>
        </div>
      </form>
    </>
  );
}
