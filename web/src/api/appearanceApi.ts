import { call } from "../http";
import type { Appearance, AppearanceChoice } from "../appearance";

export type Preferences = {
  appearance: AppearanceChoice;
  tenant_default: AppearanceChoice | null;
  effective: Appearance;
  options: { themes: string[]; fonts: string[] };
};
export type TenantAppearance = AppearanceChoice & { updated_at: string | null; updated_by: string | null };

export const appearanceApi = {
  preferences: () => call<Preferences>("GET", "/me/preferences"),
  savePreferences: (appearance: AppearanceChoice) => call<Preferences>("PUT", "/me/preferences", { appearance }),
  tenant: () => call<TenantAppearance>("GET", "/tenant/appearance"),
  saveTenant: (a: AppearanceChoice) => call<TenantAppearance>("PUT", "/tenant/appearance", a),
};
