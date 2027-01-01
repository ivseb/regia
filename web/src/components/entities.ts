// Elenchi di entità per il selettore (web/src/components/select.tsx): ricerca sul server con limite e lettura
// in blocco dei nomi delle voci già scelte. Un tipo di elemento per volta, stesso comportamento con 60 o 60.000 voci.
import { useEffect, useSyncExternalStore } from "react";
import { entitiesApi, type EntityCollection, type EntitySummary } from "../api/entitiesApi";
import { tr } from "../i18n/core";
import { SERVER_LIMIT, type Opt } from "./selectLogic";

export type EntityKind = EntityCollection | "branch" | "element";

/** «branch» è un reparto o un team: chi può rispondere di qualcosa quando non è una persona. */
const BRANCH = ["unit", "team"] as const;

const toOption: Record<EntityCollection, (entity: EntitySummary) => Opt> = {
  member: (x) => ({
    value: x.id,
    label: x.display_name ?? "",
    detail: x.member_type === "requester" ? tr("common.role.requester") : x.email || undefined,
    requester: x.member_type === "requester" || undefined,
  }),
  group: (x) => ({ value: x.id, label: x.name ?? "" }),
  team: (x) => ({ value: x.id, label: x.name ?? "" }),
  unit: (x) => ({ value: x.id, label: x.name ?? "", detail: x.code || undefined }),
  application: (x) => ({ value: x.id, label: x.name ?? "", detail: x.code || x.key || undefined }),
  supplier: (x) => ({ value: x.id, label: x.name ?? "", detail: x.key || undefined }),
  risk: (x) => ({ value: x.id, label: `${x.key ?? ""} ${x.title ?? ""}` }),
};

const elementOpt = (e: { id: string; key: string; title: string; type_name?: string }): Opt => ({
  value: e.id,
  label: `${e.key} ${e.title}`,
  detail: e.type_name,
});

/** Cerca sul server: massimo `limit` voci che contengono il testo. Per gli elementi, `types` limita ai tipi indicati. */
export async function searchEntities(
  kind: EntityKind,
  q: string,
  opts: { limit?: number; types?: string[]; space?: string } = {},
): Promise<Opt[]> {
  const limit = opts.limit ?? SERVER_LIMIT;
  if (kind === "element") {
    const text = q.trim();
    const typed =
      (opts.types?.length ? `tipo: ${opts.types.join(", ")} ` : "") + (opts.space ? `spazio: ${opts.space} ` : "");
    const body = /^[A-Za-z][A-Za-z0-9_]*-\d+$/.test(text) ? `chiave: ${text.toUpperCase()}` : text;
    const { api } = await import("../api/coreApi");
    const r = await api.search(typed + body, undefined, limit);
    return r.items.map(elementOpt);
  }
  if (kind === "branch") {
    const out = (await Promise.all(BRANCH.map((k) => searchEntities(k, q, opts)))).flat();
    remember(kind, out);
    return out;
  }
  const r = await entitiesApi.search(kind, q, limit);
  const out = r.items.map(toOption[kind]);
  remember(kind, out);
  return out;
}

// ---------------------------------------------------------------------
// Nomi delle voci scelte: una sola richiesta per tipo, anche con cento selettori nella pagina.

const names = new Map<string, Opt>();
const asked = new Set<string>();
const queue = new Map<EntityKind, Set<string>>();
const listeners = new Set<() => void>();
let version = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

const keyOf = (kind: EntityKind, id: string) => `${kind}:${id}`;

function bump() {
  version++;
  listeners.forEach((l) => l());
}

/** Registra le voci già note (risultati di ricerca) così la scelta non richiede un'altra richiesta. */
export function remember(kind: EntityKind, opts: Opt[]) {
  let changed = false;
  for (const o of opts) {
    const k = keyOf(kind, o.value);
    if (!names.has(k)) {
      names.set(k, o);
      changed = true;
    }
  }
  if (changed) bump();
}

export function knownEntity(kind: EntityKind, id: string): Opt | undefined {
  return names.get(keyOf(kind, id));
}

/** I nomi delle voci indicate, a gruppi di cento. */
async function readNames(kind: EntityKind, collection: EntityCollection, list: string[]) {
  for (let i = 0; i < list.length; i += 100) {
    const part = list.slice(i, i + 100);
    const r = await entitiesApi.byIds(collection, part);
    remember(kind, r.items.map(toOption[collection]));
  }
}

async function flush() {
  timer = undefined;
  const batch = [...queue];
  queue.clear();
  await Promise.all(
    batch.map(async ([kind, ids]) => {
      const list = [...ids];
      try {
        if (kind === "element") {
          const { api } = await import("../api/coreApi");
          const found = await Promise.all(
            list.map((id) =>
              api
                .element(id)
                .then((d) => elementOpt({ ...d.element, type_name: d.element.type_name }))
                .catch(() => undefined),
            ),
          );
          remember(
            kind,
            found.filter((o): o is Opt => !!o),
          );
        } else {
          for (const k of kind === "branch" ? BRANCH : [kind]) await readNames(kind, k, list);
        }
      } catch {
        /* il nome resta quello di riserva */
      }
      bump();
    }),
  );
}

function want(kind: EntityKind, id: string) {
  const k = keyOf(kind, id);
  if (names.has(k) || asked.has(k)) return;
  asked.add(k);
  if (!queue.has(kind)) queue.set(kind, new Set());
  queue.get(kind)!.add(id);
  timer ??= setTimeout(() => void flush(), 0);
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Nome di una voce scelta: dalla memoria, dai suggerimenti o con una richiesta in blocco. */
export function useEntityLabels(
  kind: EntityKind,
  ids: string[],
  hints?: Record<string, string>,
): Record<string, string> {
  useSyncExternalStore(subscribe, () => version);
  const missing = ids.filter((id) => id && !hints?.[id]);
  const key = missing.join(",");
  useEffect(() => {
    for (const id of key ? key.split(",") : []) want(kind, id);
  }, [kind, key]);
  const out: Record<string, string> = {};
  for (const id of ids) out[id] = hints?.[id] ?? names.get(keyOf(kind, id))?.label ?? "";
  return out;
}
