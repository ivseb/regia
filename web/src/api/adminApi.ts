// API di Persone e accessi, Registro di audit, MFA, link monouso e webhook (piano, passo 15).
// Rispecchia internal/api/admin/admin.go, mfa.go, webhooks.go.
import { call, q } from "./";
import { queryString } from "../http";
import type { SeparationWarning } from "./separationApi";

type AccessDecision = { allowed: boolean; reason: string; detail?: string };
type ObjectAccess = {
  key: string;
  title: string;
  more: boolean;
  page_size: number;
  items: ({
    member_id: string;
    name: string;
    sources: string[];
    channels: Record<string, AccessDecision>;
    fields: { key: string; name: string; visible: boolean; write: AccessDecision }[];
  } & Record<"read" | "write" | "sign" | "export", AccessDecision>)[];
};

export type Ref = {
  id: string;
  name: string;
  system?: boolean;
  /** Scadenza dell'appartenenza al gruppo. */ expires_at?: string | null;
};
export type RoleGrant = {
  id: string;
  name: string;
  key: string | null;
  assignment_id: string;
  via_group: string | null;
  admin: boolean;
  /** Scadenza dell'assegnazione diretta. */ expires_at?: string | null;
};
export type MemberStatus = "invited" | "active" | "suspended" | "anonymized";
export type AdminMember = {
  id: string;
  display_name: string;
  email: string;
  member_type: string;
  status: MemberStatus;
  has_account: boolean;
  last_login_at: string | null;
  has_password: boolean;
  sso: boolean;
  mfa: boolean;
  admin: boolean;
  roles: RoleGrant[];
  groups: Ref[];
  /** Unità di cui fa parte oggi, la principale per prima. */
  units: { id: string; name: string; kind: string; primary: boolean }[];
  invite_expires_at: string | null;
  created_at: string;
  sessions: number;
  tokens: number;
  other_tenants: boolean;
  /** Chi ha creato il membro: amministratore, primo accesso OIDC o SCIM. */
  origin: "admin" | "oidc" | "scim";
  /** Chi ha deciso la sospensione (solo se sospeso). */
  suspended_source: "admin" | "idp" | null;
  /** L'unico ruolo è «Lettore» diretto (il vecchio default degli inviti). */
  only_viewer: boolean;
  /** Scadenza dell'accesso all'organizzazione (revisione degli accessi). */
  access_until: string | null;
};
/** `more`: ci sono altre persone oltre quelle date, e l'elenco è tagliato. */
export type MemberList = {
  items: AdminMember[];
  more: boolean;
  me: string;
  sso_only: boolean;
  email_available: boolean;
};
/** Filtri dell'elenco delle persone; group «none» = in nessun gruppo. */
export type MemberFilter = { q?: string; unit?: string; group?: string; status?: string; sort?: string };
export type OneTimeLink = { kind: "invite" | "password"; path: string; url?: string; expires_at: string };

export type Holder = { assignment_id: string; id: string; name: string; status?: string };
export type AdminRole = {
  id: string;
  key: string | null;
  name: string;
  description: string;
  permissions: string[];
  scopes: string[];
  system: boolean;
  admin: boolean;
  /** Chi lo ha può chiedere l'accesso d'emergenza; lo può avere una persona esterna sull'organizzazione; scadenza obbligatoria entro tanti giorni. */
  emergency: boolean;
  external_org: boolean;
  expiry_max_days: number | null;
  members: Holder[];
  groups: Holder[];
  created_at: string;
  /** Avvisi sul ruolo non ancora visti. module_reads_kept: ha tenuto le quattro letture per modulo, da rivedere. */
  notices?: string[];
  /** Incarichi dati su un'unità o su un'area, che members e groups non elencano. */
  scoped_count?: number;
  /** Aree del menu di chi ha il ruolo; proposed: quelle di Regia; chosen: l'organizzazione ha scelto le sue. */
  menu_areas: string[];
  menu_areas_proposed: string[];
  menu_areas_chosen: boolean;
};
export type Permission = { key: string; name: string; description: string; area: string; sensitive?: boolean };

export type GroupUsage = {
  processes: string[];
  /** Documenti del progetto che il gruppo scrive o firma. */
  documents: string[];
  elements: number;
  approvals: number;
};
/** A chi arriva un ruolo: persone contate una volta sola, e unità che lo danno a chi ne fa parte. */
export type RoleReach = { people: number; units: string[] };
export type AdminGroup = {
  id: string;
  name: string;
  system: boolean;
  /** Destinazione di una mappatura dell'IdP: l'appartenenza la decide l'IdP. */
  idp_managed: boolean;
  /** Gruppi aziendali da cui arrivano le persone; waiting: scritto a mano e mai arrivato dalla rubrica. */
  corporate: { mapping_id: string; name: string; waiting: boolean }[];
  /** Reparto (o altra unità) da cui arrivano le persone. */
  unit: { id: string; name: string; include_sub: boolean } | null;
  members: Holder[];
  roles: Holder[];
  /** Ruoli proposti per i gruppi di partenza, finché non li hanno. */
  suggested_roles: { id: string; name: string; key: string }[];
  usage: GroupUsage;
  created_at: string;
};
export type GroupUnitChange = { joining: string[]; leaving: string[] };
export type GroupImportRow = {
  line: number;
  group: string;
  action: "create" | "update" | "unchanged" | "error";
  /** Ruoli, gruppo aziendale e reparto: solo ciò che la riga aggiunge o cambia. */
  roles: string[];
  corporate: string;
  unit: string;
  /** Quante persone escono perché cambia la provenienza. */
  leaving: number;
  error: { code: string; message: string; params: Record<string, string | number> | null } | null;
};
export type GroupImportReport = {
  sha256: string;
  rows: GroupImportRow[];
  create: number;
  update: number;
  unchanged: number;
  errors: number;
  applied: boolean;
};
/** Che cosa un ruolo sugli oggetti può fare e chi lo nomina (engine.RoleCaps). */
export type RoleCapabilities = {
  plans?: boolean;
  single?: boolean;
  creates_project?: boolean;
  manages_documents?: boolean;
  edits_demand?: boolean;
  verifies_estimate?: boolean;
  plans_part?: boolean;
  /** Chiavi di ruolo, «body:<tipo organo>», «team_lead» o «admin». */
  appointed_by?: string[];
  appoint_by?: string;
};
export type StakeholderRole = {
  id: string;
  key: string;
  name: string;
  elements: number;
  processes: string[];
  capabilities: RoleCapabilities;
};
export type Security = {
  mfa_policy: "off" | "admins" | "all";
  updated_at: string | null;
  pending_mfa: number;
};
type AccessScope = {
  scope: "tenant" | "space" | "unit";
  scope_id: string;
  scope_name: string;
  include_sub: boolean;
};
export type AccessGrant = AccessScope & {
  unit_kind: string;
  role_id: string;
  role: string;
  permissions: string[];
  source: "direct" | "group" | "unit" | "substitute" | "manager" | "membership";
  holder_id: string;
  holder_name: string;
  assignment_id: string;
  origin: "manual" | "idp" | "idp_rule" | "manager" | "system" | "emergency";
  state: "active" | "expired" | "scheduled" | "inactive" | "revoked";
  starts_at: string | null;
  expires_at: string | null;
  holder_expiry: string | null;
  last_day: string | null;
  holder_last_day: string | null;
};
export type AccessExplain = {
  enabled: boolean;
  grants: AccessGrant[];
  permissions: (AccessScope & { permission: string; from: number[] })[];
};

export type AuditItem = {
  seq: number;
  at: string;
  actor_account_id: string | null;
  actor_member_id: string | null;
  action: string;
  entity_type: string;
  entity_id: string | null;
  payload: Record<string, unknown>;
};
/** `restorable`: i numeri degli eventi che chi legge può ripristinare («Ripristina questi valori»). */
export type AuditPage = {
  items: AuditItem[];
  next_before?: number;
  actors: Record<string, string>;
  restorable?: number[];
  /** Chiave e nome degli oggetti citati (oggetto della voce e identificativi dei dettagli). */
  entities?: Record<string, { key?: string; name: string }>;
};
export type AuditFilter = {
  action?: string;
  entity_type?: string;
  entity_id?: string;
  actor?: string;
  from?: string;
  to?: string;
  area?: string;
};
/** Un evento del riquadro «Ultime modifiche qui» (GET /config-audit): con il nome di chi e l'area. */
export type ConfigAuditItem = AuditItem & { area: string; actor_name: string | null; restorable: boolean };
/** Un valore che cambia nel ripristino: il campo (percorso con i punti), com'è ora e com'è dopo. */
export type RestoreChange = { field: string; from: string; to: string };
/** Anteprima e esito di «Ripristina questi valori» (POST /config-audit/{seq}/restore). */
export type RestoreResult = {
  seq: number;
  action: string;
  at: string;
  area: string;
  changes: RestoreChange[];
  newer: number;
  restored: boolean;
};
export type ConfigAuditPage = { items: ConfigAuditItem[]; can_audit: boolean };
export type ChainStatus = {
  entries: number;
  broken_seq: number | null;
  last_seq: number | null;
  last_hash: string | null;
  intact: boolean;
};

export const adminApi = {
  members: (f: MemberFilter = {}) => call<MemberList>("GET", `/admin/members${queryString(f)}`),
  member: (id: string) => call<AdminMember>("GET", `/admin/members/${q(id)}`),
  addMember: (m: {
    email: string;
    display_name: string;
    member_type: string;
    mode: "invite" | "create";
    role_ids: string[];
    group_ids: string[];
    access_until?: string;
  }) =>
    call<{ member_id: string; new_account: boolean; link: OneTimeLink | null; emailed: boolean }>(
      "POST",
      "/admin/members",
      m,
    ),
  updateMember: (id: string, m: { display_name?: string; member_type?: string }) =>
    call<void>("PATCH", `/admin/members/${q(id)}`, m),
  suspend: (id: string) => call<void>("POST", `/admin/members/${q(id)}/suspend`),
  reactivate: (id: string) => call<void>("POST", `/admin/members/${q(id)}/reactivate`),
  resendInvite: (id: string) =>
    call<{ link: OneTimeLink; emailed: boolean }>("POST", `/admin/members/${q(id)}/invitation`),
  passwordLink: (id: string) =>
    call<{ link: OneTimeLink; emailed: boolean }>("POST", `/admin/members/${q(id)}/password-link`),
  resetMfa: (id: string) => call<void>("POST", `/admin/members/${q(id)}/mfa-reset`),

  roles: () => call<{ items: AdminRole[]; permissions: Permission[] }>("GET", "/admin/roles"),
  roleReach: (id: string) => call<RoleReach>("GET", `/admin/roles/${q(id)}/reach`),
  createRole: (r: { name: string; description: string; permissions: string[]; copy_of?: string }) =>
    call<{ id: string }>("POST", "/admin/roles", r),
  updateRole: (id: string, r: { name: string; description: string; permissions: string[] }) =>
    call<void>("PATCH", `/admin/roles/${q(id)}`, r),
  deleteRole: (id: string) => call<void>("DELETE", `/admin/roles/${q(id)}`),
  /** null = torna alla proposta di Regia. */
  roleMenuAreas: (id: string, areas: string[] | null) =>
    call<void>("PUT", `/admin/roles/${q(id)}/menu-areas`, { areas }),
  roleNoticeSeen: (id: string, kind: string) => call<void>("POST", `/admin/roles/${q(id)}/notices/${q(kind)}/seen`),
  /** `override`: motivo d'ufficio di chi amministra per passare dal blocco della separazione dei compiti. */
  assign: (roleID: string, to: { member_id?: string; group_id?: string; expires_at?: string }, override?: string) =>
    call<{ id: string; warnings?: SeparationWarning[] }>("POST", `/admin/roles/${q(roleID)}/assignments`, to, override),
  unassign: (assignmentID: string) => call<void>("DELETE", `/admin/role-assignments/${q(assignmentID)}`),

  groups: () => call<{ items: AdminGroup[] }>("GET", "/admin/groups"),
  createGroup: (g: { name: string }) => call<{ id: string }>("POST", "/admin/groups", g),
  updateGroup: (id: string, g: { name: string }) => call<void>("PATCH", `/admin/groups/${q(id)}`, g),
  deleteGroup: (id: string) => call<void>("DELETE", `/admin/groups/${q(id)}`),
  addToGroup: (id: string, member_id: string) => call<void>("POST", `/admin/groups/${q(id)}/members`, { member_id }),
  removeFromGroup: (id: string, member: string) => call<void>("DELETE", `/admin/groups/${q(id)}/members/${q(member)}`),

  /** unit_id vuoto = di nuovo a mano: chi c'è resta. */
  setGroupUnit: (id: string, unit_id: string, include_sub: boolean) =>
    call<void>("PUT", `/admin/groups/${q(id)}/unit`, { unit_id, include_sub }),
  previewGroupUnit: (id: string, unit_id: string, include_sub: boolean) =>
    call<GroupUnitChange>("GET", `/admin/groups/${q(id)}/unit-preview${queryString({ unit_id, include_sub })}`),
  groupImportPreview: (csv: string) => call<GroupImportReport>("POST", "/admin/groups/import/preview", { csv }),
  groupImportConfirm: (csv: string, sha256: string) =>
    call<GroupImportReport>("POST", "/admin/groups/import/confirm", { csv, sha256 }),

  stakeholderRoles: () => call<{ items: StakeholderRole[]; body_kinds: string[] }>("GET", "/admin/stakeholder-roles"),
  setStakeholderRoleCapabilities: (id: string, c: RoleCapabilities) =>
    call<void>("PUT", `/admin/stakeholder-roles/${q(id)}/capabilities`, c),
  createStakeholderRole: (r: { key: string; name: string }) =>
    call<{ id: string }>("POST", "/admin/stakeholder-roles", r),
  renameStakeholderRole: (id: string, name: string) =>
    call<void>("PATCH", `/admin/stakeholder-roles/${q(id)}`, { name }),

  security: () => call<Security>("GET", "/admin/security"),
  objectAccess: (ref: string, member: string | undefined, filter: string, offset: number) => {
    const params = new URLSearchParams({ offset: String(offset) });
    if (member) params.set("member_id", member);
    if (filter) params.set("q", filter);
    return call<ObjectAccess>("GET", `/admin/object-access/${q(ref)}?${params}`);
  },
  memberAccess: (id: string) => call<AccessExplain>("GET", `/admin/members/${q(id)}/access`),
  setSecurity: (mfa_policy: Security["mfa_policy"]) =>
    call<{ security: Security; sessions_closed: number }>("PUT", "/admin/security", { mfa_policy }),

  /** Indirizzo del CSV dei risultati filtrati (GET /audit/export, stessi filtri e permessi della lista). */
  auditExportUrl: (f: AuditFilter) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, v);
    return `/api/v1/audit/export?${p.toString()}`;
  },
  audit: (f: AuditFilter, before?: number) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, v);
    if (before) p.set("before", String(before));
    p.set("limit", "100");
    return call<AuditPage>("GET", `/audit?${p.toString()}`);
  },
  /** Ultime modifiche di un'area o di un oggetto (403 per chi non può configurarli). */
  configAudit: (area: string, kind?: string, key?: string, limit = 5, azioni?: string[]) => {
    const p = new URLSearchParams({ area, limit: String(limit) });
    if (azioni?.length) p.set("actions", azioni.join(","));
    if (kind && key) {
      p.set("kind", kind);
      p.set("key", key);
    }
    return call<ConfigAuditPage>("GET", `/config-audit?${p.toString()}`);
  },
  /** Anteprima del ripristino: che cosa cambierebbe e quante modifiche sono venute dopo quell'evento. */
  restorePreview: (seq: number) => call<RestoreResult>("POST", `/config-audit/${seq}/restore?dry=1`),
  /** Riscrive i valori di prima di quell'evento con la funzione di salvataggio di sempre. */
  restore: (seq: number) => call<RestoreResult>("POST", `/config-audit/${seq}/restore`),
  verifyAudit: () => call<ChainStatus>("GET", "/audit/verify"),
};

// ---------------------------------------------------------------------------
// MFA (profilo e login) e link monouso
// ---------------------------------------------------------------------------

export {
  linksApi,
  type InviteInfo,
  needsMfa,
  mfaApi,
  type MfaStatus,
  type MfaSetup,
  type LoginResult,
} from "./authApi";

// ---------------------------------------------------------------------------
// Webhook
// ---------------------------------------------------------------------------

export type WebhookEvent = { key: string; name: string; description: string };
export type Webhook = {
  id: string;
  name: string;
  url: string;
  events: string[];
  filter: string;
  active: boolean;
  secret_hint: string;
  created_at: string;
  updated_at: string;
  last_status: "pending" | "delivered" | "failed" | null;
  last_delivery_at: string | null;
  failing: number;
  pending: number;
};
export type WebhookInput = { name: string; url: string; events: string[]; filter: string; active: boolean };
export type Delivery = {
  id: string;
  event_id: string;
  event: string;
  status: "pending" | "delivered" | "failed";
  attempts: number;
  response_status: number | null;
  last_error: string | null;
  duration_ms: number | null;
  next_attempt_at: string | null;
  last_attempt_at: string | null;
  created_at: string;
  redelivery_of: string | null;
  body?: string;
};

export const webhookApi = {
  list: () =>
    call<{ items: Webhook[]; events: WebhookEvent[]; version: number; allow_private: boolean }>(
      "GET",
      "/admin/webhooks",
    ),
  create: (w: WebhookInput) => call<{ id: string; secret: string }>("POST", "/admin/webhooks", w),
  update: (id: string, w: WebhookInput) => call<void>("PATCH", `/admin/webhooks/${q(id)}`, w),
  remove: (id: string) => call<void>("DELETE", `/admin/webhooks/${q(id)}`),
  rotate: (id: string) => call<{ secret: string }>("POST", `/admin/webhooks/${q(id)}/secret`),
  ping: (id: string) => call<{ delivery_id: string }>("POST", `/admin/webhooks/${q(id)}/ping`),
  deliveries: (id: string) => call<{ items: Delivery[] }>("GET", `/admin/webhooks/${q(id)}/deliveries`),
  redeliver: (deliveryID: string) =>
    call<{ delivery_id: string }>("POST", `/admin/webhook-deliveries/${q(deliveryID)}/redeliver`),
};

/** Indirizzo completo di un link monouso (con REGIA_BASE_URL arriva già dal server). */
export function absoluteLink(l: OneTimeLink): string {
  return l.url ?? window.location.origin + l.path;
}

// ---------------------------------------------------------------------------
// Identità aziendale: creazione al primo accesso, gruppi dell'IdP, SCIM (internal/api/admin/idp.go)
// ---------------------------------------------------------------------------

export type IdPSettings = {
  provisioning: boolean;
  allowed_domains: string[];
  /** Dove stanno i gruppi nell'ID token: nome o percorso («realm_access.roles», «groups[].name»). */
  groups_claim: string;
  /** Divide i gruppi quando arrivano in un testo solo; vuoto = arrivano in un elenco. */
  groups_separator: string;
  /** Da quando i gruppi arrivano in una forma che Regia non sa leggere (lo scrive il server). */
  groups_unreadable_at?: string | null;
  /** Claim OIDC con il reparto della persona; vuoto = spento. */
  department_claim: string;
  updated_at?: string | null;
};
export type IdPMapping = { id: string; group_id: string; group_name: string };
export type IdPGroup = {
  id: string;
  external_id: string;
  display_name: string;
  source: "scim" | "oidc" | "manual";
  members: number;
  mappings: IdPMapping[];
  updated_at: string;
};
export type SCIMToken = { id: string; name: string; hint: string; created_at: string; last_used_at: string | null };
export type IdPOverview = {
  settings: IdPSettings;
  groups: IdPGroup[];
  scim_tokens: SCIMToken[];
  scim_active: boolean;
  scim_base_url: string;
  oidc: { enabled: boolean; name: string };
  all_members_roles: string[];
  only_viewer: number;
};

/** L'ultima prova dell'accesso aziendale: i gruppi letti con le impostazioni salvate e gli altri campi possibili. */
export type GroupsTest = {
  at: string;
  /** Perché l'accesso non è riuscito; vuoto = riuscito. */
  problem: "" | "denied" | "unavailable" | "invalid";
  account: string;
  claim: string;
  separator: string;
  status: "" | "read" | "absent" | "unreadable";
  groups: string[];
  candidates: { path: string; separator: string; values: string[] }[];
};
type GroupState = { memberships: string[]; permissions: string[]; sources: string[]; object_roles: string[] };
export const idpApi = {
  preview: (member_id: string, from: string, to: string) =>
    call<{ before: GroupState; after: GroupState; no_admin: boolean }>("POST", "/admin/idp/preview", {
      member_id,
      from,
      to,
    }),
  overview: () => call<IdPOverview>("GET", "/admin/idp"),
  lastTest: () => call<{ test: GroupsTest | null }>("GET", "/admin/idp/test"),
  setSettings: (s: IdPSettings) => call<void>("PUT", "/admin/idp/settings", s),
  createGroup: (external_id: string, display_name: string) =>
    call<{ id: string }>("POST", "/admin/idp/groups", { external_id, display_name }),
  deleteGroup: (id: string) => call<void>("DELETE", `/admin/idp/groups/${q(id)}`),
  map: (idp_group_id: string, group_id: string) =>
    call<{ id: string }>("POST", "/admin/idp/mappings", { idp_group_id, group_id }),
  unmap: (id: string) => call<void>("DELETE", `/admin/idp/mappings/${q(id)}`),
  createToken: (name: string) => call<{ token: string; item: SCIMToken }>("POST", "/admin/idp/scim-tokens", { name }),
  revokeToken: (id: string) => call<void>("DELETE", `/admin/idp/scim-tokens/${q(id)}`),
};
