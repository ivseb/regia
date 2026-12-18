// Collegamento delle app con OAuth al server MCP (internal/api/oauth.go): pagina del consenso,
// «App collegate» della persona e dell'organizzazione, impostazioni dell'istanza.
import { call } from "./api";

const q = encodeURIComponent;

export type OAuthOrg = {
  tenant_id: string;
  slug: string;
  name: string;
  available: boolean;
  reason?: "suspended" | "mcp_off" | "oauth_off";
  can_write: boolean;
};

export type OAuthRequestView = {
  client: { id: string; name: string; client_uri: string; software_id: string; registered_at: string };
  redirect_uri: string;
  redirect_host: string;
  redirect_loopback: boolean;
  write_requested: boolean;
  read_only_requested: boolean;
  organizations: OAuthOrg[];
  active_tenant_id: string;
  account_email: string;
  expires_at: string;
  csrf: string;
};

export type OAuthGrant = {
  id: string;
  client_id: string;
  client_name: string;
  redirect_host: string;
  read_only: boolean;
  member_id: string;
  member_name?: string;
  created_at: string;
  expires_at: string;
  last_used_at: string | null;
  client_revoked: boolean;
};

export type OAuthTenantView = {
  enabled: boolean;
  mcp_enabled: boolean;
  instance: { enabled: boolean; registration_enabled: boolean };
  grants: OAuthGrant[];
};

export type OAuthClient = {
  id: string;
  name: string;
  client_uri: string;
  software_id: string;
  software_version: string;
  redirect_uris: string[];
  created_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
  grants: number;
};

export type OAuthPlatformView = {
  settings: { enabled: boolean; registration_enabled: boolean; updated_at: string };
  clients: OAuthClient[];
  max_clients: number;
  issuer: string;
  base_url_set: boolean;
};

export const oauthApi = {
  request: (id: string) => call<OAuthRequestView>("GET", `/auth/oauth/requests/${q(id)}`),
  decide: (id: string, body: { csrf: string; approve: boolean; tenant_id: string; read_only: boolean }) =>
    call<{ redirect: string }>("POST", `/auth/oauth/requests/${q(id)}`, body),
  myGrants: () => call<{ items: OAuthGrant[]; available: boolean; mcp_url: string }>("GET", "/me/oauth-grants"),
  revokeMine: (id: string) => call<void>("DELETE", `/me/oauth-grants/${q(id)}`),
  tenant: () => call<OAuthTenantView>("GET", "/ai/mcp-oauth"),
  setTenant: (enabled: boolean) => call<OAuthTenantView>("PUT", "/ai/mcp-oauth", { enabled }),
  revokeTenant: (id: string) => call<void>("DELETE", `/ai/mcp-oauth/grants/${q(id)}`),
  platform: () => call<OAuthPlatformView>("GET", "/platform/oauth"),
  setPlatform: (s: { enabled: boolean; registration_enabled: boolean }) =>
    call<OAuthPlatformView>("PUT", "/platform/oauth", s),
  revokeClient: (id: string) => call<void>("POST", `/platform/oauth/clients/${q(id)}/revoke`),
};
