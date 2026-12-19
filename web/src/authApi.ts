import type { Me, OIDCConfig } from "./api";
import { call } from "./http";

/**
 * L'interfaccia mostra azioni e sezioni a chi ha il permesso sull'organizzazione o su un'unità: su
 * quale oggetto valga lo decide il server, che filtra elenchi e schede per perimetro.
 */
export function withUnitPermissions(me: Me): Me {
  const t = me.active_tenant;
  if (!t) return me;
  const org = { ...t, org_permissions: t.permissions };
  if (!t.unit_permissions?.length) return { ...me, active_tenant: org };
  return { ...me, active_tenant: { ...org, permissions: [...new Set([...t.permissions, ...t.unit_permissions])] } };
}

export const readMe = () => call<Me>("GET", "/me").then(withUnitPermissions);

export const oidcApi = {
  oidcConfig: () => call<OIDCConfig>("GET", "/auth/oidc/config"),
  oidcStartUrl: (next: string) => `/api/v1/auth/oidc/start?next=${encodeURIComponent(next)}`,
};

export const oidcQuery = { queryKey: ["oidc-config"], queryFn: oidcApi.oidcConfig, staleTime: Infinity, retry: false };

export type MfaStatus = {
  available: boolean;
  enabled: boolean;
  enabled_at: string | null;
  recovery_codes_left: number;
  required: boolean;
  session_mfa: boolean;
};
export type MfaSetup = { secret: string; uri: string; qr_svg: string };
export type LoginResult = Me | { mfa_required: true; mfa_setup: boolean };

export function needsMfa(r: LoginResult): r is { mfa_required: true; mfa_setup: boolean } {
  return (r as { mfa_required?: boolean }).mfa_required === true;
}

export const mfaApi = {
  login: (email: string, password: string) => call<LoginResult>("POST", "/auth/login", { email, password }),
  verify: (code: string) => call<Me>("POST", "/auth/mfa/verify", { code }),
  challengeSetup: () => call<MfaSetup>("POST", "/auth/mfa/setup"),
  challengeConfirm: (code: string) =>
    call<{ me: Me; recovery_codes: string[] }>("POST", "/auth/mfa/setup/confirm", { code }),

  status: () => call<MfaStatus>("GET", "/me/mfa"),
  setup: () => call<MfaSetup>("POST", "/me/mfa/setup"),
  enable: (code: string) => call<{ recovery_codes: string[] }>("POST", "/me/mfa/enable", { code }),
  disable: (code: string) => call<void>("POST", "/me/mfa/disable", { code }),
  recoveryCodes: (code: string) => call<{ recovery_codes: string[] }>("POST", "/me/mfa/recovery-codes", { code }),
};

export type InviteInfo = {
  tenant: string;
  display_name: string;
  email: string;
  needs_password: boolean;
  sso_only: boolean;
  expires_at: string;
};

export const linksApi = {
  invitation: (token: string) => call<InviteInfo>("GET", `/auth/invitations/${encodeURIComponent(token)}`),
  accept: (token: string, body: { display_name: string; password: string }) =>
    call<void>("POST", `/auth/invitations/${encodeURIComponent(token)}/accept`, body),
  reset: (token: string) =>
    call<{ email: string; expires_at: string }>("GET", `/auth/password-reset/${encodeURIComponent(token)}`),
  setPassword: (token: string, password: string) =>
    call<void>("POST", `/auth/password-reset/${encodeURIComponent(token)}`, { password }),
};
