// Il server prepara le voci in internal/api/todo/todo_sections.go e internal/api/todo/todo_tasks.go.
// La pagina e la navigazione condividono la stessa suddivisione per contare solo le voci visibili.
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import type { Todo, TodoItem } from "../../api/todoApi";
import { Section, SECTION_ID, type DoneMsg } from "./TodoParts";
import { TodoItemCard, type TodoItemGroup } from "./TodoItemCard";

export { waitingFor, waitingText } from "./waitingTime";
export { Target } from "./TodoTarget";

type SectionKey =
  | "requests"
  | "projects"
  | "tests"
  | "security"
  | "deadlines"
  | "audit"
  | "checks"
  | "readings"
  | "risks"
  | "meetings"
  | "audit_watch"
  | "waiting"
  | "setup";

/** Le sezioni di «Da fare», nell'ordine della pagina. */
export const MORE_SECTIONS: { key: SectionKey; id: string; title: Key; hint: Key; closed?: boolean }[] = [
  { key: "requests", id: SECTION_ID.requests, title: "todo.s.sec.requests", hint: "todo.s.hint.requests" },
  {
    key: "meetings",
    id: SECTION_ID.meetings,
    title: "todo.tasks.sec.meetings",
    hint: "todo.tasks.hint.meetings",
  },
  { key: "risks", id: SECTION_ID.risks, title: "todo.tasks.sec.risks", hint: "todo.tasks.hint.risks" },
  { key: "projects", id: SECTION_ID.projects, title: "todo.s.sec.projects", hint: "todo.s.hint.projects" },
  { key: "tests", id: SECTION_ID.tests, title: "todo.s.sec.tests", hint: "todo.s.hint.tests" },
  { key: "security", id: SECTION_ID.security, title: "todo.s.sec.security", hint: "todo.s.hint.security" },
  { key: "deadlines", id: SECTION_ID.deadlines, title: "todo.s.sec.deadlines", hint: "todo.s.hint.deadlines" },
  { key: "audit", id: SECTION_ID.audit, title: "todo.s.sec.audit", hint: "todo.s.hint.audit" },
  // In sola lettura: le richieste dell'auditor del perimetro rivolte ad altri, con le scadenze.
  {
    key: "audit_watch",
    id: SECTION_ID.auditWatch,
    title: "todo.tasks.sec.auditWatch",
    hint: "todo.tasks.hint.auditWatch",
  },
  // Le firme e le approvazioni che ho chiesto io e che aspettano altri, con «Sollecita».
  { key: "waiting", id: SECTION_ID.waiting, title: "signature.sec.titolo", hint: "signature.sec.aiuto", closed: true },
  { key: "checks", id: SECTION_ID.checks, title: "todo.s.sec.checks", hint: "todo.s.hint.checks" },
  // Le azioni che nessuno può fare: non sono cose da approvare, sono configurazione da sistemare.
  { key: "setup", id: SECTION_ID.setup, title: "todo.s.sec.setup", hint: "todo.s.hint.setup" },
  { key: "readings", id: SECTION_ID.readings, title: "todo.s.sec.readings", hint: "todo.s.hint.readings" },
];

/** Le sezioni che stanno in alto, subito dopo le decisioni: chiedono una mossa che sblocca altri. */
export const TOP_SECTIONS: SectionKey[] = ["requests", "deadlines"];

/** Le più urgenti prima: scadute, poi in attesa da più tempo, poi le altre (a parità resta l'ordine di arrivo). */
export function mostUrgentFirst(items: TodoItem[]): TodoItem[] {
  const rank = (i: TodoItem) => (i.late ? 0 : i.since ? 1 : 2);
  return [...items].sort((a, b) => {
    const r = rank(a) - rank(b);
    if (r !== 0) return r;
    return a.since && b.since ? new Date(a.since).getTime() - new Date(b.since).getTime() : 0;
  });
}

/** Le voci di una sezione: «Da rivedere e approvare» e «Configurazione da sistemare» arrivano dalla stessa lista del server. */
export function sectionItems(data: Todo, key: SectionKey): TodoItem[] {
  if (key === "setup") return (data.checks ?? []).filter((i) => i.kind === "coverage");
  if (key === "checks") return (data.checks ?? []).filter((i) => i.kind !== "coverage");
  return data[key] ?? [];
}

/** Le notifiche dello stesso incidente stanno sotto un titolo solo: portano tutte alla stessa pagina. */
function byElement(items: TodoItem[]): TodoItemGroup[] {
  const out: TodoItemGroup[] = [];
  const incidents = new Map<string, TodoItemGroup>();
  for (const it of items) {
    if (it.kind !== "notification" || !it.key) {
      out.push([it]);
      continue;
    }
    const group = incidents.get(it.key);
    if (group) group.push(it);
    else {
      // Conserva l'ordine di urgenza della prima notifica, anche se le altre non sono consecutive.
      const first: TodoItemGroup = [it];
      incidents.set(it.key, first);
      out.push(first);
    }
  }
  return out;
}

export function MoreSections({
  data,
  only,
  onDone,
}: {
  data: Todo;
  only: SectionKey[];
  onDone: (msg: DoneMsg) => void;
}) {
  const t = useT();
  return (
    <>
      {MORE_SECTIONS.filter((s) => only.includes(s.key)).map((s) => {
        const items = mostUrgentFirst(sectionItems(data, s.key));
        return (
          <Section key={s.key} id={s.id} title={t(s.title)} count={items.length} hint={t(s.hint)} closed={s.closed}>
            {byElement(items).map((group) => (
              <TodoItemCard key={`${group[0].kind}-${group[0].id}`} items={group} onDone={onDone} />
            ))}
          </Section>
        );
      })}
    </>
  );
}
