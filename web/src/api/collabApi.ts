import { q, ApiError, call } from "../http";

// Collaborazione: commenti, allegati, osservatori e notifiche.

export type Mention = { id: string; name: string };
export type Attachment = {
  id: string;
  element_id: string;
  comment_id: string | null;
  author_name: string;
  name: string;
  mime_type: string;
  size_bytes: number;
  sha256: string;
  width: number | null;
  height: number | null;
  preview: boolean;
  created_at: string;
  can_delete: boolean;
};
export type Comment = {
  id: string;
  element_id: string;
  author_id: string | null;
  author_name: string;
  body: string;
  mentions: Mention[];
  created_at: string;
  edited_at: string | null;
  can_edit: boolean;
  can_delete: boolean;
  attachments: Attachment[];
};
export type WatchStatus = { following: boolean; auto: boolean; followers: number };
export type NotificationKind =
  | "program"
  | "mention"
  | "comment"
  | "role"
  | "phase"
  | "approval"
  | "referent"
  | "review"
  | "sla"
  | "report"
  | "requirement"
  // Knowledge: revisione periodica dei documenti controllati.
  | "document"
  // Rischi, fornitori ICT e incidenti.
  | "risk"
  // DevSecOps, vulnerabilità governate: scadenze, escalation, eccezioni.
  | "vulnerability"
  // Budget gerarchico: avviso prima della chiusura del periodo.
  | "budget"
  // Timesheet: settimane da approvare, esito, riapertura.
  | "timesheet"
  // Progetti: conflitti sulle applicazioni, SAL e consegne dei fornitori da accettare.
  | "project"
  // AI: il budget del mese ha superato l'80% (a chi amministra l'organizzazione).
  | "ai"
  // Automazioni: notifica mandata da una regola di processo (azione «notify»).
  | "automation"
  // Revisione degli accessi: voci da rivedere, promemoria, revoche da applicare, scadenze.
  | "access"
  // Sostituti per assenza: nomina e revoca, al sostituto (substitutesApi.ts).
  | "delegation"
  // Sedute degli organi: spostata, con un altro luogo o annullata, ai partecipanti (notify/meetings.go).
  | "meeting"
  // Modifiche sensibili alla configurazione che aspettano una seconda approvazione (quattro occhi).
  | "config_change"
  // Avvisi dell'organizzazione: regole dei responsabili, obbligatori in app (orgNoticesApi.ts).
  | "org"
  // Azioni d'ufficio di chi amministra, a chi avrebbe dovuto agire (engine/by_admin.go).
  | "by_admin"
  // Un dato già bloccato corretto con motivazione: a chi aveva approvato e a chi ne subisce gli effetti.
  | "correction"
  // Un servizio esterno da completare, o a posto dopo che lo si era chiesto.
  | "external_service";
export type Notification = {
  id: string;
  kind: NotificationKind;
  payload: Record<string, unknown>;
  element_id: string | null;
  element_key: string;
  title: string;
  type: string;
  actor_name: string;
  read_at: string | null;
  created_at: string;
  /** La frase scritta dal server, per gli avvisi senza una resa propria nella pagina. */
  text?: string;
};
export type NotificationPrefs = {
  kinds: {
    kind: NotificationKind;
    in_app: boolean;
    email: boolean;
    push: boolean;
    group: "waiting" | "work" | "info";
    mandatory?: boolean;
  }[];
  email_available: boolean;
};

/** Carica un file con l'avanzamento (fetch non lo espone): onProgress riceve 0..1. */
function uploadFile(
  elementRef: string,
  file: File,
  commentId?: string,
  onProgress?: (p: number) => void,
): Promise<Attachment> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    if (commentId) form.append("comment_id", commentId);
    form.append("file", file, file.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/v1/elements/${q(elementRef)}/attachments`);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress?.(e.loaded / e.total);
    };
    xhr.onload = () => {
      let data: Record<string, unknown> = {};
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        /* risposta non JSON */
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(data as unknown as Attachment);
      else reject(new ApiError(xhr.status, String(data.code ?? "unknown"), String(data.detail ?? xhr.statusText)));
    };
    xhr.onerror = () => reject(new ApiError(0, "network", "Errore di rete durante il caricamento: riprova."));
    xhr.send(form);
  });
}

export const collab = {
  comments: (ref: string) => call<{ items: Comment[] }>("GET", `/elements/${q(ref)}/comments`),
  addComment: (ref: string, body: string) => call<Comment>("POST", `/elements/${q(ref)}/comments`, { body }),
  editComment: (id: string, body: string) => call<Comment>("PATCH", `/comments/${id}`, { body }),
  deleteComment: (id: string) => call<void>("DELETE", `/comments/${id}`),

  attachments: (ref: string) =>
    call<{ items: Attachment[]; max_bytes: number }>("GET", `/elements/${q(ref)}/attachments`),
  upload: uploadFile,
  removeAttachment: (id: string) => call<void>("DELETE", `/attachments/${id}`),
  contentUrl: (id: string, download = false) => `/api/v1/attachments/${id}/content${download ? "?download=1" : ""}`,

  watch: (ref: string) => call<WatchStatus>("GET", `/elements/${q(ref)}/watch`),
  setWatch: (ref: string, follow: boolean) => call<WatchStatus>(follow ? "PUT" : "DELETE", `/elements/${q(ref)}/watch`),

  notifications: (unread: boolean, cursor?: string) =>
    call<{ items: Notification[]; next?: string }>(
      "GET",
      `/notifications?limit=50${unread ? "&unread=true" : ""}${cursor ? `&cursor=${q(cursor)}` : ""}`,
    ),
  unread: () => call<{ unread: number }>("GET", "/notifications/count"),
  markRead: (id: string) => call<void>("POST", `/notifications/${id}/read`),
  markAllRead: () => call<{ updated: number }>("POST", "/notifications/read-all"),
  prefs: () => call<NotificationPrefs>("GET", "/me/notification-prefs"),
  setPrefs: (kinds: NotificationPrefs["kinds"]) => call<NotificationPrefs>("PUT", "/me/notification-prefs", { kinds }),
};
