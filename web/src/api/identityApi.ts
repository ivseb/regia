import { type Membership } from "./sessionTypes";
import { oidcApi } from "./authApi";
import { call, q } from "../http";

// Accesso unico OIDC, profilo e token API personali.
export type OIDCConfig = { setup?: boolean; enabled: boolean; name: string; password_login: boolean };
export type LinkedIdentity = { issuer: string; linked_at: string; last_login_at: string | null };
export type Account = {
  account_id: string;
  email: string;
  display_name: string;
  is_platform_admin: boolean;
  method: "password" | "oidc" | "token";
  has_password: boolean;
  identities: LinkedIdentity[];
  last_login_at: string | null;
  oidc_name: string;
  password_login: boolean;
  tenant?: Membership;
};
export type APIToken = {
  id: string;
  name: string;
  hint: string;
  scopes: string[];
  expires_at: string;
  last_used_at: string | null;
  created_at: string;
};
export type TokenList = { items: APIToken[]; scopes: string[]; default_days: number; max_days: number };

export const ssoApi = {
  ...oidcApi,
  account: () => call<Account>("GET", "/me/account"),
  tokens: () => call<TokenList>("GET", "/me/tokens"),
  createToken: (t: { name: string; expires_in_days: number; scopes: string[] }) =>
    call<{ token: string; item: APIToken }>("POST", "/me/tokens", t),
  revokeToken: (id: string) => call<void>("DELETE", `/me/tokens/${q(id)}`),
};
