export type Membership = {
  tenant_id: string;
  slug: string;
  name: string;
  member_id: string;
  member_type: string;
  /** Stato dell'organizzazione: solo «active» si può usare; «suspended» la sospende il superamministratore. */
  status?: "active" | "suspended" | "offboarding";
};

export type LanguageInfo = {
  effective: "it" | "en";
  source: "member" | "tenant" | "browser" | "default";
  member: "it" | "en" | null;
  tenant: "it" | "en" | null;
  options: ("it" | "en")[];
};

export type Me = {
  account_id: string;
  email: string;
  display_name: string;
  tenants: Membership[];
  /** Superamministratore dell'istanza: può creare organizzazioni. */
  is_platform_admin?: boolean;
  /** Solo per il superamministratore: le organizzazioni attive di cui non fa parte. Sceglierne una
   *  lo fa entrare d'ufficio come amministratore. */
  other_tenants?: { tenant_id: string; slug: string; name: string }[];
  /** Lingua effettiva dell'interfaccia: la scelta del membro, il predefinito del tenant o il browser. */
  language?: LanguageInfo;
  /** Chi amministra sta simulando questa persona (impersonate.ts): c'è la barra «Stai vedendo Regia come…». */
  impersonated_by?: { member_id: string; display_name: string; email: string; read_only?: boolean };
  active_tenant: {
    tenant_id: string;
    member_id: string;
    member_type: string;
    permissions: string[];
    /** Permessi dati solo da incarichi su unità: valgono nel loro perimetro, lo controlla il server. */
    unit_permissions?: string[];
    /** Solo i permessi sull'organizzazione (withUnitPermissions li unisce a quelli delle unità in «permissions»):
     *  per le azioni che non stanno in un'unità, come segnalare un incidente. */
    org_permissions?: string[];
    /** Moduli accesi del tenant (chiave → acceso); un modulo assente vale acceso. */
    modules?: Record<string, boolean>;
    /** «auditor»: menu ridotto ai moduli di controllo, in sola lettura. */
    menu_profile?: string;
    cve_only?: boolean;
    cve_features?: string[] | null;
    /** Aree e oggetti di configurazione di cui la persona è responsabile (vuoto per chi amministra). */
    config?: { area: string; all: boolean; objects: { area: string; kind: string; key: string; name: string }[] }[];
    /** Siede in un organo (presidente, segretario o membro): il menu ha «Comitati». */
    committees?: boolean;
    discovery?: boolean;
    /** Titolare, segnalatore o assegnatario di almeno un rischio o incidente: il menu gli lascia «Rischi e incidenti». */
    own_risks?: boolean;
    /** Referente di almeno un team: il menu gli lascia «Vulnerabilità», dove trova quelle del suo team. */
    leads_team?: boolean;
    /** Guida almeno un'unità: vede «Il mio reparto» per assegnare gli incarichi delegabili. */
    manages_units?: boolean;
    /** Il tipo di ognuna delle unità che guida: ne segue il nome della voce di menu. */
    led_unit_kinds?: string[];
    /** Società, divisioni e reparti in cui apre richieste chi non può farlo sull'intera organizzazione. */
    request_units?: { id: string; name: string }[];
    /** Unità da proporre quando si crea un elemento: quelle della persona e la società; manca senza divisioni o reparti. */
    owner_units?: { mine: { id: string; name: string }[]; company_id?: string };
  } | null;
};
