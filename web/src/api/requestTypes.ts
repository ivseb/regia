export type Activity = {
  id: number;
  actor_name: string;
  kind: string;
  field_key: string | null;
  added: Record<string, unknown> | null;
  removed: Record<string, unknown> | null;
  created_at: string;
  relation_label?: string;
  other?: string;
};

export type InboxItem = {
  step_id: string;
  element_id: string;
  element_key: string;
  title: string;
  stage: string;
  amount_cents: number | null;
  requested_at: string;
  inline_decision: boolean;
  /** «stage_gate», «budget», … o «timesheet». Una settimana di timesheet e un trasferimento tra due aree non hanno elemento (element_key vuoto). */
  approval_subject: string;
  /** Tipo dell'elemento del passo («project», «page»…): serve a scegliere dove si firma. */
  element_type?: string;
  timesheet_member: string | null;
  timesheet_week: string | null;
  /** L'hai chiesto tu (o ne hai deciso un altro passo): da amministratore lo decidi d'ufficio. */
  by_admin?: boolean;
  /** Nome di chi sostituisci, se il passo arriva solo per sostituzione. */
  on_behalf_of?: string | null;
};

/** service: utente di servizio (solo il ruolo «Pipeline»), non una persona. */
export type Member = { id: string; display_name: string; member_type: string; service?: boolean };
export type OrgUnit = { id: string; name: string; kind: string };

export type NewRequest = {
  title: string;
  description: string;
  sponsor_id?: string;
  business_owner_id?: string;
  requesting_unit_id?: string;
  /** Unità responsabile (components/OwnerUnitField.tsx, o request_units di /me per chi crea solo nelle sue unità). */
  unit_id?: string;
  driver?: string;
  is_mandatory?: boolean;
  regulatory_deadline?: string;
  desired_date?: string;
  fields?: Record<string, unknown>;
};
