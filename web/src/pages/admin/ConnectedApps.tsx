// Collegamento delle app con OAuth al server MCP (docs/ai-mcp.md «Collegare con OAuth»):
//   - ConsentPage: la pagina del consenso (/authorize), con la sessione web di Regia;
//   - ConnectedApps: «App collegate» nel profilo, accanto ai token personali;
//   - TenantOAuthSection: interruttore e app collegate dell'organizzazione (Configurazione → AI);
//   - PlatformOAuthSection: interruttori dell'istanza e client registrati (Organizzazioni).
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { oauthApi, type OAuthClient, type OAuthGrant, type OAuthOrg } from "../../api/oauthApi";
import { ErrorNote, Loading, SectionTitle, ago, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Logo } from "../../components/brand";
import type { Key } from "../../i18n/core";

function Frame({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col">
      <header className="flex items-center gap-2.5 border-b border-rule px-4 py-3 md:px-7">
        <Logo />
        <span className="font-mono text-[12px]">Regia</span>
      </header>
      <main className="mx-auto flex w-full max-w-[560px] flex-col gap-5 px-4 py-10">
        <h1 className="m-0 border-b-2 border-rule pb-2 text-[26px] leading-tight font-bold [overflow-wrap:anywhere]">
          {title}
        </h1>
        {children}
      </main>
    </div>
  );
}

const PAGE_ERRORS: Record<string, Key> = {
  client: "oauth.consent.error.client",
  redirect: "oauth.consent.error.redirect",
  disabled: "oauth.consent.error.off",
  too_many: "oauth.consent.error.tooMany",
  invalid_request: "oauth.consent.error.request",
};

// Motivo di una richiesta non valida (error=invalid_request&reason=…).
const REQUEST_REASONS: Record<string, Key> = {
  pkce: "oauth.consent.motivo.pkce",
  invalid_scope: "oauth.consent.motivo.scope",
  invalid_target: "oauth.consent.motivo.target",
  unsupported_response_type: "oauth.consent.motivo.responseType",
  invalid_request: "oauth.consent.motivo.other",
};

const REASONS: Record<string, Key> = {
  suspended: "oauth.consent.reason.suspended",
  mcp_off: "oauth.consent.reason.mcpOff",
  oauth_off: "oauth.consent.reason.oauthOff",
};

/** Pagina del consenso: /authorize?request=<id> (oppure ?error=<codice> se la richiesta non è valida). */
export function ConsentPage({ request, error, reason }: { request?: string; error?: string; reason?: string }) {
  const t = useT();
  const info = useQuery({
    queryKey: ["oauth-request", request],
    queryFn: () => oauthApi.request(request!),
    enabled: !!request && !error,
    retry: false,
  });
  const v = info.data;
  const available = v?.organizations.filter((o) => o.available) ?? [];
  const [tenant, setTenant] = useState("");
  const [readOnly, setReadOnly] = useState<boolean | null>(null);
  // Dopo la scelta si torna all'app: true con il consenso, false con il rifiuto.
  const [going, setGoing] = useState<boolean | null>(null);
  useEffect(() => {
    if (!v || tenant) return;
    const first = available.find((o) => o.tenant_id === v.active_tenant_id) ?? available[0];
    if (first) setTenant(first.tenant_id);
  }, [v, tenant, available]);
  const org: OAuthOrg | undefined = available.find((o) => o.tenant_id === tenant);
  const writeAllowed = !!org?.can_write && !v?.read_only_requested;
  // Si propone quello che chiede l'app: lettura e proposte solo se le chiede e la persona può scrivere.
  const ro = readOnly ?? !(v?.write_requested && writeAllowed);
  const decide = useMutation({
    mutationFn: (approve: boolean) =>
      oauthApi.decide(request!, { csrf: v!.csrf, approve, tenant_id: tenant, read_only: !writeAllowed || ro }),
    onSuccess: (r, approve) => {
      setGoing(approve);
      window.location.assign(r.redirect);
    },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    decide.mutate(true);
  }

  if (error || !request) {
    return (
      <Frame title={t("oauth.consent.errorTitle")}>
        <p role="alert" className="m-0 border-l-2 border-danger pl-3">
          {t(PAGE_ERRORS[error ?? ""] ?? "oauth.consent.error.missing")}
          {error === "invalid_request" && (
            <span className="mt-1 block">{t(REQUEST_REASONS[reason ?? ""] ?? "oauth.consent.motivo.other")}</span>
          )}
        </p>
        <a href="/" className="btn justify-center py-2.5 no-underline">
          {t("oauth.consent.backHome")}
        </a>
      </Frame>
    );
  }
  if (info.isPending) {
    return (
      <Frame title={t("oauth.consent.loadingTitle")}>
        <Loading />
      </Frame>
    );
  }
  if (!v) {
    return (
      <Frame title={t("oauth.consent.errorTitle")}>
        <ErrorNote error={info.error} />
        <a href="/" className="btn justify-center py-2.5 no-underline">
          {t("oauth.consent.backHome")}
        </a>
      </Frame>
    );
  }
  if (going !== null) {
    return (
      <Frame title={going ? t("oauth.consent.goingTitle", { name: v.client.name }) : t("oauth.consent.deniedTitle")}>
        <p role="status" className="m-0 border-l-2 border-ok pl-3">
          {going ? t("oauth.consent.going") : t("oauth.consent.denied")}
        </p>
      </Frame>
    );
  }
  return (
    <Frame title={t("oauth.consent.title", { name: v.client.name })}>
      <form onSubmit={submit} className="flex flex-col gap-5" data-testid="consenso">
        <p className="m-0">{t("oauth.consent.intro", { email: v.account_email })}</p>
        <dl className="m-0 border-t border-hair">
          <div className="grid grid-cols-1 gap-0.5 border-b border-hair py-2 sm:grid-cols-[160px_minmax(0,1fr)] sm:gap-4">
            <dt className="text-muted">{t("oauth.consent.app")}</dt>
            <dd className="m-0 min-w-0 [overflow-wrap:anywhere]">
              <span className="font-semibold">{v.client.name}</span>
              <span className="block text-[12.5px] text-muted">{t("oauth.consent.appUnverified")}</span>
            </dd>
          </div>
          <div className="grid grid-cols-1 gap-0.5 border-b border-hair py-2 sm:grid-cols-[160px_minmax(0,1fr)] sm:gap-4">
            <dt className="text-muted">{t("oauth.consent.returnTo")}</dt>
            <dd className="m-0 min-w-0 font-mono text-[13px] [overflow-wrap:anywhere]">
              {v.redirect_host}
              <span className="block font-sans text-[12.5px] text-muted">
                {v.redirect_loopback ? t("oauth.consent.loopback") : t("oauth.consent.remote")}
              </span>
            </dd>
          </div>
          <div className="grid grid-cols-1 gap-0.5 border-b border-hair py-2 sm:grid-cols-[160px_minmax(0,1fr)] sm:gap-4">
            <dt className="text-muted">{t("oauth.consent.registered")}</dt>
            <dd className="m-0">{date(v.client.registered_at)}</dd>
          </div>
        </dl>

        {available.length === 0 ? (
          <p role="alert" className="m-0 border-l-2 border-danger pl-3">
            {t("oauth.consent.noOrg")}
          </p>
        ) : (
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="label mb-1.5 p-0">{t("oauth.consent.organization")}</legend>
            {v.organizations.map((o) => (
              <label key={o.tenant_id} className={`flex items-start gap-3 ${o.available ? "" : "text-muted"}`}>
                <input
                  type="radio"
                  name="org"
                  className="mt-1"
                  disabled={!o.available}
                  checked={tenant === o.tenant_id}
                  onChange={() => setTenant(o.tenant_id)}
                />
                <span className="flex flex-col">
                  <span className="font-semibold">{o.name}</span>
                  {!o.available && o.reason && <span className="text-[12.5px]">{t(REASONS[o.reason])}</span>}
                </span>
              </label>
            ))}
          </fieldset>
        )}

        {org && (
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="label mb-1.5 p-0">{t("oauth.consent.permissions")}</legend>
            <label className="flex items-start gap-3">
              <input
                type="radio"
                name="perm"
                className="mt-1"
                checked={ro || !writeAllowed}
                onChange={() => setReadOnly(true)}
              />
              <span className="flex flex-col">
                <span className="font-semibold">{t("oauth.consent.readOnly")}</span>
                <span className="text-[12.5px] text-muted">{t("oauth.consent.readOnlyHelp")}</span>
              </span>
            </label>
            <label className={`flex items-start gap-3 ${writeAllowed ? "" : "text-muted"}`}>
              <input
                type="radio"
                name="perm"
                className="mt-1"
                disabled={!writeAllowed}
                checked={!ro && writeAllowed}
                onChange={() => setReadOnly(false)}
              />
              <span className="flex flex-col">
                <span className="font-semibold">{t("oauth.consent.write")}</span>
                <span className="text-[12.5px] text-muted">
                  {v.read_only_requested
                    ? t("oauth.consent.writeNotRequested")
                    : org.can_write
                      ? t("oauth.consent.writeHelp")
                      : t("oauth.consent.writeNoPermission")}
                </span>
              </span>
            </label>
          </fieldset>
        )}

        <p className="m-0 text-[13px] text-muted">{t("oauth.consent.note")}</p>
        <ErrorNote error={decide.error} />
        <div className="flex flex-wrap gap-2">
          {org && (
            <button className="btn btn-primary" type="submit" disabled={decide.isPending}>
              {t("oauth.consent.allow")}
            </button>
          )}
          <button className="btn" type="button" disabled={decide.isPending} onClick={() => decide.mutate(false)}>
            {t("oauth.consent.deny")}
          </button>
        </div>
      </form>
    </Frame>
  );
}

function GrantRow({
  g,
  showMember,
  onRevoke,
  pending,
  error,
}: {
  g: OAuthGrant;
  showMember: boolean;
  onRevoke: () => void;
  pending: boolean;
  error: unknown;
}) {
  const t = useT();
  const [confirm, setConfirm] = useState(false);
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-hair py-3" data-testid="app-collegata">
      <div className="flex min-w-0 flex-1 basis-[260px] flex-col gap-0.5">
        <span className="font-semibold [overflow-wrap:anywhere]">{g.client_name}</span>
        <span className="text-[12px] text-muted">
          {g.read_only ? t("oauth.apps.readOnly") : t("oauth.apps.write")}
          {showMember && g.member_name ? ` · ${g.member_name}` : ""}
          {g.redirect_host ? ` · ${t("oauth.apps.returnTo", { host: g.redirect_host })}` : ""}
        </span>
        {g.client_revoked && (
          <span className="text-[12px] font-semibold text-danger">{t("oauth.apps.clientRevoked")}</span>
        )}
      </div>
      <div className="flex flex-col text-[12px] tabular sm:items-end">
        <span>{t("oauth.apps.connected", { date: date(g.created_at) })}</span>
        <span className="text-muted">
          {g.last_used_at ? t("oauth.apps.lastUsed", { when: ago(g.last_used_at) }) : t("oauth.apps.neverUsed")}
        </span>
      </div>
      <div className="flex gap-2">
        {confirm ? (
          <>
            <button className="btn btn-danger py-1" disabled={pending} onClick={onRevoke}>
              {t("oauth.apps.confirmRevoke")}
            </button>
            <button className="btn py-1" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </>
        ) : (
          <button
            className="btn py-1"
            onClick={() => setConfirm(true)}
            aria-label={t("oauth.apps.revokeLabel", { name: g.client_name })}
          >
            {t("oauth.apps.revoke")}
          </button>
        )}
      </div>
      {error ? (
        <div className="basis-full">
          <ErrorNote error={error} />
        </div>
      ) : null}
    </li>
  );
}

/** «App collegate» nel profilo: le app collegate con il consenso dalla persona nell'organizzazione attiva. */
export function ConnectedApps({ tenantName }: { tenantName: string }) {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["oauth-grants"], queryFn: oauthApi.myGrants });
  const revoke = useMutation({
    mutationFn: oauthApi.revokeMine,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["oauth-grants"] }),
  });
  const items = list.data?.items ?? [];
  return (
    <section className="flex flex-col gap-3" aria-labelledby="app-collegate" data-testid="app-collegate">
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
        <span id="app-collegate">{t("oauth.apps.title")}</span>
      </SectionTitle>
      <p className="m-0 max-w-[640px] text-muted">{t("oauth.apps.text", { org: tenantName })}</p>
      {list.data && !list.data.available && (
        <p className="m-0 max-w-[640px] text-[13px]">{t("oauth.apps.unavailable")}</p>
      )}
      <ErrorNote error={list.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((g) => (
          <GrantRow
            key={g.id}
            g={g}
            showMember={false}
            onRevoke={() => revoke.mutate(g.id)}
            pending={revoke.isPending}
            error={revoke.variables === g.id ? revoke.error : null}
          />
        ))}
        {list.data && items.length === 0 && (
          <li className="py-4 text-muted">
            {list.data.available ? t("oauth.apps.empty") : t("oauth.apps.emptyOff")}
            {list.data.available && (
              <code className="mt-1 block font-mono text-[12.5px] text-fg [overflow-wrap:anywhere]">
                {list.data.mcp_url}
              </code>
            )}
          </li>
        )}
      </ul>
    </section>
  );
}

/** Configurazione → AI: collegamento con OAuth dell'organizzazione e app collegate di tutte le persone. */
export function TenantOAuthSection() {
  const t = useT();
  const qc = useQueryClient();
  const view = useQuery({ queryKey: ["oauth-tenant"], queryFn: oauthApi.tenant });
  const set = useMutation({ mutationFn: oauthApi.setTenant, onSuccess: (v) => qc.setQueryData(["oauth-tenant"], v) });
  const revoke = useMutation({
    mutationFn: oauthApi.revokeTenant,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["oauth-tenant"] }),
  });
  const v = view.data;
  return (
    <section aria-labelledby="ai-mcp-oauth" className="flex flex-col gap-3" data-testid="mcp-oauth">
      <SectionTitle>
        <span id="ai-mcp-oauth">{t("oauth.tenant.title")}</span>
      </SectionTitle>
      <p className="m-0 text-[13px] text-muted">{t("oauth.tenant.intro")}</p>
      {view.isPending && <Loading rows={2} />}
      <ErrorNote error={view.error} />
      {v && (
        <>
          {!v.instance.enabled && (
            <p className="m-0 border-l-2 border-danger pl-3 text-[13px]">{t("oauth.tenant.instanceOff")}</p>
          )}
          {v.instance.enabled && !v.instance.registration_enabled && (
            <p className="m-0 text-[13px]">{t("oauth.tenant.registrationOff")}</p>
          )}
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              className="mt-1"
              checked={v.enabled}
              disabled={set.isPending}
              onChange={(e) => set.mutate(e.target.checked)}
            />
            <span className="flex flex-col gap-1">
              <span className="font-semibold">{t("oauth.tenant.enable")}</span>
              <span className="text-[13px] text-muted">
                {v.mcp_enabled ? t("oauth.tenant.enableHelp") : t("oauth.tenant.mcpOff")}
              </span>
            </span>
          </label>
          <ErrorNote error={set.error} />
          <h4 className="label m-0 mt-2">{t("oauth.tenant.grants", { count: v.grants.length })}</h4>
          <ul className="m-0 flex list-none flex-col p-0">
            {v.grants.map((g) => (
              <GrantRow
                key={g.id}
                g={g}
                showMember
                onRevoke={() => revoke.mutate(g.id)}
                pending={revoke.isPending}
                error={revoke.variables === g.id ? revoke.error : null}
              />
            ))}
            {v.grants.length === 0 && <li className="py-3 text-muted">{t("oauth.tenant.noGrants")}</li>}
          </ul>
        </>
      )}
    </section>
  );
}

function ClientRow({ c }: { c: OAuthClient }) {
  const t = useT();
  const qc = useQueryClient();
  const [confirm, setConfirm] = useState(false);
  const revoke = useMutation({
    mutationFn: () => oauthApi.revokeClient(c.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["oauth-platform"] }),
  });
  const hosts = [
    ...new Set(
      c.redirect_uris.map((u) => {
        try {
          return new URL(u).host;
        } catch {
          return u;
        }
      }),
    ),
  ];
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-hair py-3" data-testid="client-oauth">
      <div className="flex min-w-0 flex-1 basis-[260px] flex-col gap-0.5">
        <span className="font-semibold [overflow-wrap:anywhere]">{c.name}</span>
        <span className="font-mono text-[12px] text-muted [overflow-wrap:anywhere]">{hosts.join(", ")}</span>
        <span className="text-[12px] text-muted">
          {t("oauth.platform.registered", { date: date(c.created_at) })} ·{" "}
          {c.last_used_at ? t("oauth.apps.lastUsed", { when: ago(c.last_used_at) }) : t("oauth.apps.neverUsed")} ·{" "}
          {t("oauth.platform.grants", { count: c.grants })}
        </span>
      </div>
      <div className="flex gap-2">
        {c.revoked_at ? (
          <span className="text-[12px] font-semibold text-danger">
            {t("oauth.platform.revoked", { date: date(c.revoked_at) })}
          </span>
        ) : confirm ? (
          <>
            <button className="btn btn-danger py-1" disabled={revoke.isPending} onClick={() => revoke.mutate()}>
              {t("oauth.platform.confirmRevoke")}
            </button>
            <button className="btn py-1" onClick={() => setConfirm(false)}>
              {t("common.cancel")}
            </button>
          </>
        ) : (
          <button
            className="btn py-1"
            onClick={() => setConfirm(true)}
            aria-label={t("oauth.platform.revokeLabel", { name: c.name })}
          >
            {t("oauth.platform.revoke")}
          </button>
        )}
      </div>
      {revoke.error ? (
        <div className="basis-full">
          <ErrorNote error={revoke.error} />
        </div>
      ) : null}
    </li>
  );
}

/** Organizzazioni (superamministratore): OAuth del server MCP nell'istanza e client registrati. */
export function PlatformOAuthSection() {
  const t = useT();
  const qc = useQueryClient();
  const view = useQuery({ queryKey: ["oauth-platform"], queryFn: oauthApi.platform });
  const set = useMutation({
    mutationFn: oauthApi.setPlatform,
    onSuccess: (v) => qc.setQueryData(["oauth-platform"], v),
  });
  const v = view.data;
  return (
    <section className="flex flex-col gap-3" aria-labelledby="oauth-istanza" data-testid="oauth-istanza">
      <SectionTitle>
        <span id="oauth-istanza">{t("oauth.platform.title")}</span>
      </SectionTitle>
      <p className="m-0 max-w-3xl text-muted">{t("oauth.platform.intro")}</p>
      {view.isPending && <Loading rows={2} />}
      <ErrorNote error={view.error} />
      {v && (
        <>
          <p className="m-0 text-[13px]">
            {t("oauth.platform.issuer")} <code className="font-mono [overflow-wrap:anywhere]">{v.issuer}</code>
          </p>
          {!v.base_url_set && (
            <p className="m-0 border-l-2 border-danger pl-3 text-[13px]">{t("oauth.platform.noBaseURL")}</p>
          )}
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              className="mt-1"
              checked={v.settings.enabled}
              disabled={set.isPending}
              onChange={(e) =>
                set.mutate({ enabled: e.target.checked, registration_enabled: v.settings.registration_enabled })
              }
            />
            <span className="flex flex-col gap-1">
              <span className="font-semibold">{t("oauth.platform.enable")}</span>
              <span className="text-[13px] text-muted">{t("oauth.platform.enableHelp")}</span>
            </span>
          </label>
          <label className="flex items-start gap-3">
            <input
              type="checkbox"
              className="mt-1"
              checked={v.settings.registration_enabled}
              disabled={set.isPending || !v.settings.enabled}
              onChange={(e) => set.mutate({ enabled: v.settings.enabled, registration_enabled: e.target.checked })}
            />
            <span className="flex flex-col gap-1">
              <span className="font-semibold">{t("oauth.platform.registration")}</span>
              <span className="text-[13px] text-muted">
                {t("oauth.platform.registrationHelp", { max: v.max_clients })}
              </span>
            </span>
          </label>
          <ErrorNote error={set.error} />
          <h4 className="label m-0 mt-2">{t("oauth.platform.clients", { count: v.clients.length })}</h4>
          <ul className="m-0 flex list-none flex-col p-0">
            {v.clients.map((c) => (
              <ClientRow key={c.id} c={c} />
            ))}
            {v.clients.length === 0 && <li className="py-3 text-muted">{t("oauth.platform.noClients")}</li>}
          </ul>
        </>
      )}
    </section>
  );
}
