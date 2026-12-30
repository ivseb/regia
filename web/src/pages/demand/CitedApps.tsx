// Le applicazioni citate dal documento da cui la richiesta è nata e che non sono ancora un impatto. Quelle da cambiare già
// in Architettura stanno fra gli impatti proposti: qui le vede solo chi non decide gli impatti.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { citedAppsApi, type CitedApp } from "../../api/citedAppsApi";
import { canWriteEA } from "../../api/eaApi";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";

type Action = "register" | "known" | "check";
type Common = { request: string; onChanged: () => void };

const toChange = (a: CitedApp) => a.effect === "new" || a.effect === "change";

/** Un modulo breve sotto la riga: un'azione per volta. */
function InlineForm({
  children,
  action,
  busy,
  disabled,
  error,
  onSubmit,
  close,
}: {
  children: ReactNode;
  action: string;
  busy: boolean;
  disabled?: boolean;
  error: unknown;
  onSubmit: () => void;
  close: () => void;
}) {
  const t = useT();
  return (
    <form
      className="mt-1 flex max-w-xl flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      {children}
      <ErrorNote error={error} />
      <div className="flex gap-2">
        <button className="btn btn-primary py-1.5" disabled={busy || disabled}>
          {action}
        </button>
        <button type="button" className="btn py-1.5" onClick={close}>
          {t("citedApps.cancel")}
        </button>
      </div>
    </form>
  );
}

function RegisterForm({ app, onChanged, close }: Common & { app: CitedApp; close: () => void }) {
  const t = useT();
  const unit = useOwnerUnit();
  const [name, setName] = useState(app.name);
  // Se il collegamento non riesce, riprovando non se ne registra una seconda.
  const [created, setCreated] = useState("");
  const save = useMutation({
    mutationFn: async () => {
      const id =
        created ||
        (await api.createApplication({ name: name.trim(), description: app.note || undefined, unit_id: unit.unitId }))
          .id;
      setCreated(id);
      await citedAppsApi.link(app.id, id);
    },
    onSuccess: onChanged,
  });
  return (
    <InlineForm
      action={t("citedApps.registerDo")}
      busy={save.isPending}
      disabled={!name.trim() || unit.missing}
      error={save.error}
      onSubmit={() => save.mutate()}
      close={close}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("citedApps.registerName")}</span>
        <input
          className="field"
          value={name}
          maxLength={200}
          disabled={!!created}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <OwnerUnitField unit={unit} />
      <p className="m-0 text-[12.5px] text-muted">{t("citedApps.registerHint")}</p>
    </InlineForm>
  );
}

function KnownForm({ app, onChanged, close }: Common & { app: CitedApp; close: () => void }) {
  const t = useT();
  const [id, setId] = useState("");
  const save = useMutation({ mutationFn: () => citedAppsApi.link(app.id, id), onSuccess: onChanged });
  return (
    <InlineForm
      action={t("citedApps.knownDo")}
      busy={save.isPending}
      disabled={!id}
      error={save.error}
      onSubmit={() => save.mutate()}
      close={close}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("citedApps.knownPick")}</span>
        <EntitySelect
          kind="application"
          aria-label={t("citedApps.knownPick")}
          className="field"
          required
          value={id}
          onChange={(v: string) => setId(v)}
        />
      </label>
    </InlineForm>
  );
}

function CheckForm({ app, request, onChanged, close }: Common & { app: CitedApp; close: () => void }) {
  const t = useT();
  // Di un'applicazione da capire il documento dice già che cosa non si sa; di una che resta com'è no.
  const [what, setWhat] = useState(app.effect === "unsure" ? app.note : "");
  const save = useMutation({
    mutationFn: () =>
      api.createImpact(request, {
        application_id: app.application_id!,
        change_kind: "verify",
        technical_note: what.trim(),
      }),
    onSuccess: onChanged,
  });
  return (
    <InlineForm
      action={t("citedApps.checkDo")}
      busy={save.isPending}
      disabled={!what.trim()}
      error={save.error}
      onSubmit={() => save.mutate()}
      close={close}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("citedApps.checkWhat")}</span>
        <textarea className="field min-h-16" value={what} onChange={(e) => setWhat(e.target.value)} />
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("citedApps.checkHint")}</p>
    </InlineForm>
  );
}

const forms = { register: RegisterForm, known: KnownForm, check: CheckForm };

function Row({ app, request, canEdit, onChanged }: Common & { app: CitedApp; canEdit: boolean }) {
  const t = useT();
  const [open, setOpen] = useState<Action | null>(null);
  const permissions = useMe().data?.active_tenant?.permissions ?? [];
  const drop = useMutation({ mutationFn: () => citedAppsApi.drop(app.id), onSuccess: onChanged });
  const actions: Action[] = app.registered
    ? app.application_id && !toChange(app)
      ? ["check"]
      : []
    : app.effect === "same"
      ? []
      : canWriteEA(permissions)
        ? ["register", "known"]
        : ["known"];
  const Form = open && forms[open];
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-2" data-testid="cited-app">
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        {app.application_key ? (
          <Link to="/e/$key" params={{ key: app.application_key }} className="font-medium text-accent">
            {app.name}
          </Link>
        ) : (
          <span className="font-medium">{app.name}</span>
        )}
        {app.effect !== "same" && <span className="ux-tag">{t(`citedApps.effect.${app.effect}`)}</span>}
        {(app.application_key || !app.registered) && (
          <span className="text-[12.5px] text-muted">
            {app.registered ? (app.team ?? t("citedApps.noTeam")) : t("citedApps.missing")}
          </span>
        )}
      </div>
      {app.note && <p className="m-0 text-[13px]">{app.note}</p>}
      {canEdit && !Form && (
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-[13px]">
          {actions.map((a) => (
            <button
              key={a}
              type="button"
              className="text-accent underline"
              aria-label={t(`citedApps.${a}Named`, { name: app.name })}
              onClick={() => setOpen(a)}
            >
              {t(`citedApps.${a}`)}
            </button>
          ))}
          <button
            type="button"
            className="text-muted underline"
            aria-label={t("citedApps.dropNamed", { name: app.name })}
            disabled={drop.isPending}
            onClick={() => drop.mutate()}
          >
            {t("citedApps.drop")}
          </button>
        </div>
      )}
      <ErrorNote error={drop.error} />
      {canEdit && Form && <Form app={app} request={request} onChanged={onChanged} close={() => setOpen(null)} />}
    </li>
  );
}

export function CitedApps({
  request,
  apps,
  canEdit,
  onChanged,
}: {
  request: string;
  apps: CitedApp[];
  canEdit: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const permissions = useMe().data?.active_tenant?.permissions ?? [];
  const shown = apps.filter((a) => !canEdit || !toChange(a) || !a.registered);
  if (!shown.length) return null;
  const changed = () => {
    qc.invalidateQueries({ queryKey: ["ai-impacts", request] });
    onChanged();
  };
  const row = (a: CitedApp) => <Row key={a.id} app={a} request={request} canEdit={canEdit} onChanged={changed} />;
  const same = shown.filter((a) => a.effect === "same");
  const title = t(canEdit ? "citedApps.title" : "citedApps.titleAll");
  return (
    <section className="flex flex-col gap-1" aria-label={title} data-testid="cited-apps">
      <h3 className="m-0 text-[14px] font-semibold">{title}</h3>
      <ul className="m-0 list-none p-0">{shown.filter((a) => a.effect !== "same").map(row)}</ul>
      {canEdit && !canWriteEA(permissions) && shown.some((a) => !a.registered && a.effect !== "same") && (
        <p className="m-0 text-[12.5px] text-muted">{t("citedApps.registerWho")}</p>
      )}
      {same.length > 0 && (
        <>
          <h4 className="m-0 mt-2 text-[13px] font-semibold text-muted">{t("citedApps.same")}</h4>
          <ul className="m-0 list-none p-0">{same.map(row)}</ul>
        </>
      )}
    </section>
  );
}
