// Palette dei comandi ⌘K / Ctrl+K (passo 16): ricerca
// di elementi di tutti i moduli accesi, persone, unità, pagine, pagine della configurazione e
// comandi; azioni sull'elemento aperto; ricerche recenti. Su ogni risultato ci sono azioni
// dirette («Apri», «Assegna a me», «Copia link»: Tab sceglie, Invio esegue). Stile Atlante:
// una lista netta, chiavi in mono, nessun effetto vetro. Sotto i 768 px è a tutto schermo.
import { homeApi } from "./api/homeApi";
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, collab, orgApi, type Element, type TransitionView } from "./api";
import { searchEntities } from "./components/entities";
import { ErrorNote, titleParts } from "./components/ui";
import { moduleOn, pathVisible, cveOnly } from "./modules";
import { createsRequests, opensGovernance, readsWholeOrg, writesWholeOrg } from "./lib/orgReach";
import { navPages } from "./nav";
import { createKinds, useCurrentKey, useKindLabel, type CreateKind, type PaletteStart } from "./shortcuts";
import { tr } from "./i18n/core";
import { useTypeNames, useWorkTypes } from "./api/typesApi";
import { useT } from "./i18n/react";
import { lookup } from "./i18n/core";
import { startVisita } from "./pages/guided/visita";
import { reads, seesRiskArea } from "./lib/reads";
import { configEntries, entryHref, searchEntries, workEntries } from "./configHub/configIndex";

import { ALL_TYPES, paletteQuery, useRelatedResults, useSearchTypes } from "./globalSearch";
import { useDebounced } from "./lib/useDebounced";
import { inGroupOrder } from "./lib/groupOrder";
import { asksFirst, needsConfirm } from "./lib/transitions";
import { useStateName } from "./lib/stateLabels";
import { StepEffects } from "./components/StepEffects";
import type { Transition } from "./api/goBackApi";
export { paletteQuery } from "./globalSearch";
function readRecent(key: string): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string").slice(0, 8) : [];
  } catch {
    return [];
  }
}

function storeRecent(key: string, text: string) {
  const t = text.trim();
  if (t.length < 2) return;
  try {
    localStorage.setItem(key, JSON.stringify([t, ...readRecent(key).filter((x) => x !== t)].slice(0, 8)));
  } catch {
    // Archiviazione del browser non disponibile: le ricerche recenti non si salvano.
  }
}

const sevName = (sev: string) => lookup(`palette.sev.${sev}`) ?? sev;

// I nomi dei tipi (singolare e plurale) arrivano da Configurazione → Tipi: niente testi scritti a mano.
// Ordine dei gruppi nei risultati: prima i tipi di uso più comune.
const TYPE_ORDER = ALL_TYPES;

const cap = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);

/** Azione diretta su un risultato, oltre a «Apri»: Tab la sceglie, Invio la esegue. */
type Act = { id: string; label: string; run: () => void };

type Item = {
  id: string;
  group: string;
  label: string;
  keyText?: string;
  detail?: string;
  disabled?: boolean;
  run: () => void;
  /** Azioni dirette oltre a quella principale (la principale è `run`, «Apri»). */
  more?: Act[];
};

export type PaletteProps = {
  open: boolean;
  onClose: () => void;
  start?: PaletteStart;
  /** Messaggio breve dopo un'azione (assegnato, link copiato…). */
  notify?: (text: string) => void;
  /** Apre «+ Crea» (con un tipo, se indicato) e il pannello «?». */
  onCreate?: (kind?: CreateKind) => void;
  onHelp?: () => void;
};

export function CommandPalette({ open, ...rest }: PaletteProps) {
  if (!open) return null;
  return <Palette {...rest} />;
}

function Palette({ onClose, start, notify, onCreate, onHelp }: Omit<PaletteProps, "open">) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const me = useQuery({ queryKey: ["me"], queryFn: api.me }).data;
  const perms = me?.active_tenant?.permissions ?? [];
  const tn = useTypeNames();
  const workTypes = useWorkTypes();
  const t = useT();
  const stateName = useStateName();
  const kindLabel = useKindLabel();
  const say = notify ?? (() => {});
  const types = useSearchTypes(me);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const [text, setText] = useState(start?.text ?? "");
  const [active, setActive] = useState(0);
  // Azione scelta con Tab sul risultato evidenziato (0 = «Apri»).
  const [actIdx, setActIdx] = useState(0);
  const recentKey = `regia.palette.recenti.${me?.active_tenant?.member_id}`;
  const recent = useMemo(() => readRecent(recentKey), [recentKey]);
  const saveRecent = (value: string) => storeRecent(recentKey, value);
  const [pending, setPending] = useState<{ el: Element; t: Transition } | null>(null);
  // Nei rischi la nota è facoltativa, come nella scheda.
  const writes = !!pending && (pending.t.comment_required || pending.el.type === "risk");
  const [comment, setComment] = useState("");
  const only = start?.only;

  // Il fuoco torna dove era alla chiusura.
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null;
    input.current?.focus();
    return () => prev?.focus?.();
  }, []);

  const pageKey = useCurrentKey();
  const current = start?.key ?? pageKey;
  const detail = useQuery({ queryKey: ["element", current], queryFn: () => api.element(current!), enabled: !!current });
  const watch = useQuery({
    queryKey: ["watch", current],
    queryFn: () => collab.watch(current!),
    enabled: !!current && !only,
  });

  const dq = useDebounced(text, 110);
  const pq = paletteQuery(dq, types);
  const related = useRelatedResults(me, only ? "" : dq);
  const showResults = () => {
    saveRecent(text);
    go("/search", { q: text.trim() });
  };
  // Le voci della pagina iniziale solo a chi ha una vista o può averne una.
  const hasHome = useQuery({
    queryKey: ["home"],
    queryFn: homeApi.get,
    enabled: !!me?.active_tenant && !cveOnly(me),
    staleTime: 60_000,
    select: (h) => h.views.length + h.available.length > 0,
  }).data;
  const found = useQuery({
    queryKey: ["palette", pq],
    queryFn: () => api.search(pq!, undefined, 8),
    enabled: !!pq && dq.trim().length >= 2 && !only,
    staleTime: 15_000,
  });

  // Persone e unità non sono elementi: si cercano a parte. Aprono la lista delle richieste filtrata,
  // quindi non compaiono se quella pagina non è visibile (modulo spento, profilo del revisore).
  const vq0 = dq.trim();
  const listTarget = pathVisible(me, "/requests") ? "/requests" : null;
  const people = useQuery({
    queryKey: ["palette-people", vq0],
    queryFn: () => searchEntities("member", vq0, { limit: 5 }),
    enabled: !!listTarget && vq0.length >= 2 && !only,
    staleTime: 15_000,
    retry: false,
  });
  const units = useQuery({
    queryKey: ["palette-units", vq0],
    queryFn: () => orgApi.units({ q: vq0, limit: 5 }),
    enabled: !!listTarget && vq0.length >= 2 && !only,
    staleTime: 15_000,
    retry: false,
  });

  // Le vulnerabilità non sono elementi: si cercano a parte, per identificativo (CVE-2026-…, GHSA-…),
  // pacchetto o servizio. Il modulo si carica solo se si scrive qualcosa che somiglia a un identificativo.
  const canVuln = reads(perms, "vuln.read") && moduleOn(me, "devsecops");
  const vq = dq.trim();
  const vulns = useQuery({
    queryKey: ["palette-vuln", vq],
    queryFn: () => import("./api/vulnApi").then((m) => m.vulnApi.items({ q: vq, stage: "all", limit: 6 })),
    enabled: canVuln && vq.length >= 3 && /^(cve|ghsa|osv|pysec|rustsec)|^\d{4}-\d/i.test(vq) && !only,
    staleTime: 15_000,
    retry: false,
  });

  const refresh = (key: string) => {
    qc.invalidateQueries({ queryKey: ["element", key] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["inbox"] });
    qc.invalidateQueries({ queryKey: ["activity"] });
  };
  const move = useMutation({
    mutationFn: ({ el, t, note }: { el: Element; t: TransitionView; note?: string }) =>
      api.transition(el.id, t.to, note),
    onSuccess: (_, v) => {
      refresh(v.el.key);
      onClose();
    },
  });
  const follow = useMutation({
    mutationFn: ({ key, on }: { key: string; on: boolean }) => collab.setWatch(key, on),
    onSuccess: (data, v) => {
      qc.setQueryData(["watch", v.key], data);
      onClose();
    },
  });
  // Azioni dirette su un risultato (le due librerie dell'elemento si caricano al primo uso).
  const assign = (key: string) =>
    import("./keyboard")
      .then((m) => m.assignToMe(key, { me, qc, notify: say }))
      .catch((e) => say(e instanceof Error && e.message ? e.message : tr("errors.network")))
      .finally(onClose);
  const copyKeyLink = (key: string) =>
    import("./keyboard")
      .then(async (m) => {
        if (await m.copyLink(key)) say(t("keyboard.linkCopied", { key }));
      })
      .finally(onClose);

  const go = (to: string, search?: Record<string, string>) => {
    navigate({ to, search: search as never });
    onClose();
  };
  const openElement = (el: Element) => {
    saveRecent(text);
    navigate({ to: el.type === "page" ? "/documents/$key" : "/e/$key", params: { key: el.key } });
    onClose();
  };

  // Tutte le pagine del menu, anche quelle che nel menu sono una voce sola (navPages): la configurazione
  // e l'indice degli elenchi (c'è se almeno un elenco è raggiungibile).
  const allPages = useMemo(() => (me?.active_tenant ? navPages(me, {}, tn) : []), [me, tn.byKey]);
  const hasLists = allPages.some((it) => it.to === "/lists");
  const navConfig = useMemo(
    () => allPages.filter((it) => it.to && (it.to.startsWith("/settings") || it.to === "/processes")),
    [allPages],
  );
  // Le voci dell'indice «Configurazione» con i loro sinonimi (configHub/configIndex.ts): «renovate» trova le regole delle vulnerabilità.
  const configIndex = useMemo(() => [...configEntries(me), ...workEntries(me)], [me]);

  const built = useMemo<Item[]>(() => {
    const q = text.trim().toLowerCase();
    const match = (...xs: (string | undefined)[]) => !q || xs.some((x) => x && x.toLowerCase().includes(q));
    const out: Item[] = [];
    const canWrite = perms.includes("*") || perms.includes("element.write");
    // Creare progetti e change vuole la modifica sull'organizzazione: chi modifica solo nelle sue unità
    // lavora sugli elementi che ci sono. Le richieste seguono createsRequests (orgReach.ts).
    const orgWrite = writesWholeOrg(me);
    const wholeOrg = readsWholeOrg(me);
    // Azioni: prima quelle sull'elemento aperto.
    const d = detail.data;
    if (d && current) {
      const key = d.element.key || current;
      for (const tr of d.transitions as Transition[]) {
        const blocked = tr.blocked.length > 0;
        if (match(tr.label, tr.to, t("palette.kw.stage"))) {
          out.push({
            id: `tr-${tr.to}`,
            group: t("palette.group.actions"),
            label: tr.label,
            keyText: key,
            detail: blocked
              ? tr.blocked.join("; ")
              : t(tr.comment_required ? "palette.detail.moveToComment" : "palette.detail.moveTo", { to: tr.to }),
            disabled: blocked,
            run: () =>
              asksFirst(tr, d.element.type)
                ? setPending({ el: d.element, t: tr })
                : move.mutate({ el: d.element, t: tr }),
          });
        }
      }
      if (only === "phase") return out;
      if (workTypes.isWork(d.element.type) && canWrite && match(t("keyboard.cmd.assignMe"), t("keyboard.kw.assign"))) {
        out.push({
          id: "assign-me",
          group: t("palette.group.actions"),
          label: t("keyboard.cmd.assignMe"),
          keyText: key,
          run: () => void assign(key),
        });
      }
      if (match(t("keyboard.cmd.copyLink"), t("keyboard.kw.copy"))) {
        out.push({
          id: "copy-link",
          group: t("palette.group.actions"),
          label: t("keyboard.cmd.copyLink"),
          keyText: key,
          run: () => void copyKeyLink(key),
        });
      }
      if (watch.data && match(t("palette.kw.follow"))) {
        const on = !watch.data.following;
        out.push({
          id: "watch",
          group: t("palette.group.actions"),
          label: on ? t("palette.act.follow") : t("palette.act.unfollow"),
          keyText: key,
          detail: t("palette.detail.watchers", { count: watch.data.followers }),
          run: () => follow.mutate({ key, on }),
        });
      }
      if (d.element.type === "business_request" && match(t("palette.kw.plan"))) {
        out.push({
          id: "plan",
          group: t("palette.group.actions"),
          label: t("palette.act.openPlan"),
          keyText: key,
          run: () => go(`/requests/${encodeURIComponent(key)}/plan`),
        });
      }
    }
    if (only === "phase") return out;
    const canCreate = createsRequests(me) && pathVisible(me, "/requests/new");
    const newReq = tn.create("business_request", "Richiesta");
    if (canCreate && match(newReq.toLowerCase(), t("palette.kw.new"))) {
      out.push({
        id: "new",
        group: t("palette.group.actions"),
        label: newReq,
        detail: t("palette.act.opensForm"),
        run: () => go("/requests/new"),
      });
    }
    // «Nuovo change»: il riquadro si apre nel calendario dei change; lo vede chi può registrarlo (change/create.go).
    const canNewChange = (orgWrite || perms.includes("release.manage")) && pathVisible(me, "/change/calendar");
    if (canNewChange && match(t("palette.act.newChange").toLowerCase(), t("palette.kw.newChange"))) {
      out.push({
        id: "new-change",
        group: t("palette.group.actions"),
        label: t("palette.act.newChange"),
        detail: t("palette.act.opensForm"),
        run: () => go("/change/calendar", { create: "1" }),
      });
    }
    // «Nuovo progetto»: fuori dal menu, resta qui e nella testata dei progetti.
    const canNewProject = (orgWrite || perms.includes("projects.plan")) && pathVisible(me, "/projects/new");
    const newProject = tn.create("project", "Progetto");
    if (canNewProject && match(newProject.toLowerCase(), t("palette.kw.new"))) {
      out.push({
        id: "new-project",
        group: t("palette.group.actions"),
        label: newProject,
        detail: t("shell.menu.newProject"),
        run: () => go("/projects/new"),
      });
    }
    // Comandi: «+ Crea» per ogni tipo permesso e l'elenco delle scorciatoie.
    const cmd = t("keyboard.group.commands");
    const kinds = createKinds(me, workTypes.creatable);
    if (onCreate && kinds.length > 0) {
      if (match(t("keyboard.cmd.create"), t("keyboard.kw.create"))) {
        out.push({
          id: "cmd-create",
          group: cmd,
          label: t("keyboard.cmd.create"),
          detail: t("keyboard.cmd.createDetail"),
          run: () => {
            onCreate();
            onClose();
          },
        });
      }
      if (q) {
        for (const k of kinds) {
          const name = kindLabel(k);
          if (match(t("keyboard.cmd.createKind", { name }), t("keyboard.kw.create"))) {
            out.push({
              id: `cmd-create-${k}`,
              group: cmd,
              label: t("keyboard.cmd.createKind", { name }),
              detail: t("keyboard.cmd.createDetail"),
              run: () => {
                onCreate(k);
                onClose();
              },
            });
          }
        }
      }
    }
    if (onHelp && match(t("keyboard.cmd.help"), t("keyboard.kw.help"))) {
      out.push({
        id: "cmd-help",
        group: cmd,
        label: t("keyboard.cmd.help"),
        keyText: "?",
        run: () => {
          onHelp();
          onClose();
        },
      });
    }
    if (match(t("tour.start"), t("tour.keywords"))) {
      out.push({
        id: "cmd-visita",
        group: cmd,
        label: t("tour.start"),
        detail: t("tour.title"),
        run: () => {
          onClose();
          startVisita();
        },
      });
    }
    // Elementi trovati, con le azioni dirette.
    if (dq === text && q.length >= 2) {
      for (const el of found.data?.items ?? []) {
        const more: Act[] = [];
        if (workTypes.isWork(el.type) && canWrite)
          more.push({ id: "assign", label: t("keyboard.act.assign"), run: () => void assign(el.key) });
        more.push({ id: "copy", label: t("keyboard.act.copy"), run: () => void copyKeyLink(el.key) });
        out.push({
          id: `el-${el.id}`,
          group: tn.byKey.has(el.type) ? tn.plural(el.type) : t("palette.group.otherItems"),
          label: titleParts(el.type, el.title).main,
          keyText: `${cap(tn.name(el.type, el.type_name))} · ${el.key}`,
          detail: [
            el.state,
            titleParts(el.type, el.title).context &&
              t("palette.detail.context", {
                type: tn.lower("business_request", t("palette.requestFallback")),
                context: titleParts(el.type, el.title).context ?? "",
              }),
          ]
            .filter(Boolean)
            .join(" · "),
          run: () => openElement(el),
          more,
        });
      }
    }
    if (dq === text && q.length >= 2) {
      for (const c of related.cycles.slice(0, 4))
        out.push({
          id: "cycle-" + c.id,
          label: c.name,
          group: t("palette.group.cycles"),
          detail: [c.version, c.environment, c.change_number].filter(Boolean).join(" · "),
          run: () => go("/test/cycles/" + c.id),
        });
      for (const g of related.groups.slice(0, 4))
        out.push({
          id: "rel-" + g.key,
          label: g.title || g.change || g.key,
          group: t("palette.group.releases"),
          detail: [g.change, ...g.components.map((c) => c.to)].filter(Boolean).join(" · "),
          run: () => go("/releases", { release: g.key }),
        });
    }
    if (dq === text && q.length >= 3) {
      for (const v of vulns.data?.items ?? []) {
        out.push({
          id: `vu-${v.id}`,
          group: t("palette.group.vulns"),
          label: [v.package, v.service].filter(Boolean).join(" · ") || v.cve,
          keyText: v.cve,
          detail: `${sevName(v.severity)} · ${v.stage_name}`,
          run: () => go("/devsecops/vulnerabilities", { view: "list", q: v.cve }),
        });
      }
    }
    // Persone (con la lista del loro lavoro) e unità (con le loro richieste).
    if (dq === text && q.length >= 2 && listTarget) {
      for (const p of people.data ?? []) {
        const name = p.label.replace(/"/g, "");
        out.push({
          id: `pe-${p.value}`,
          group: t("keyboard.group.people"),
          label: p.label,
          keyText: t("keyboard.person"),
          detail: p.detail,
          run: () => go(listTarget, { q: `assegnatario: "${name}"` }),
          more: [
            {
              id: "reported",
              label: t("keyboard.act.openedBy"),
              run: () => go(listTarget, { q: `autore: "${name}"` }),
            },
          ],
        });
      }
      for (const u of units.data?.items ?? []) {
        out.push({
          id: `un-${u.id}`,
          group: t("keyboard.group.units"),
          label: u.name,
          keyText: t("keyboard.unit"),
          detail: u.path,
          run: () => go(listTarget, { q: `tipo: business_request unita: "${u.name.replace(/"/g, "")}"` }),
        });
      }
    }
    // Pagine.
    // Le stesse pagine del menu (shell.tsx), con gli stessi permessi.
    const pages: [string, string, Record<string, string>?][] = [
      ...(hasHome
        ? ([
            [tr("home.nav"), "/home"],
            [tr("charts.mine"), "/charts"],
            [tr("charts.create"), "/charts/new"],
          ] as typeof pages)
        : []),
      [tr("todo.nav.todo"), "/todo"],
      [tn.plural("business_request", "Richieste"), "/requests"],
      [
        t("palette.page.requestsTable", { type: tn.plural("business_request", "Richieste").toLowerCase() }),
        "/requests",
        { view: "table" },
      ],
      [t("palette.page.dashboard"), "/dashboard"],
      [t("palette.page.roadmap"), "/roadmap"],
      // Le pagine che contano tutta l'organizzazione solo a chi la legge, come nel menu (nav.ts).
      ...(wholeOrg ? ([[t("shell.menu.portfolio"), "/control-room"]] as typeof pages) : []),
      ...(opensGovernance(me) ? ([[t("palette.page.governance"), "/governance"]] as typeof pages) : []),
      [t("palette.page.approvals"), "/approvals"],
      [t("palette.page.reviews"), "/assessments"],
      [t("palette.page.verify"), "/requirements"],
      [t("palette.page.board"), "/delivery/board"],
      [t("palette.page.backlog"), "/delivery/backlog"],
      [t("palette.page.mywork"), "/delivery/my-work"],
      [t("palette.page.archAssets"), "/architecture", { tab: "asset" }],
      [t("palette.page.archApps"), "/architecture", { tab: "applications" }],
      [t("palette.page.archTeams"), "/architecture", { tab: "team" }],
      [t("palette.page.notifications"), "/notifications"],
      [t("palette.page.documents"), "/documents"],
      [t("palette.page.archMap"), "/architecture/map"],
      [t("palette.page.capability"), "/architecture/capability"],
      [t("palette.page.deps"), "/architecture/dependencies"],
      [t("palette.page.rationalization"), "/architecture/rationalization"],
      [t("palette.page.diagrams"), "/architecture/diagrams"],
      ...(wholeOrg && (seesRiskArea(perms) || me?.active_tenant?.own_risks)
        ? ([
            [t("palette.page.risks"), "/risks"],
            [t("palette.page.incidents"), "/risks", { tab: "incidents" }],
          ] as typeof pages)
        : []),
      ...(reads(perms, "provider.read")
        ? ([[t("palette.page.providers"), "/risks", { tab: "providers" }]] as typeof pages)
        : []),
      ...(wholeOrg
        ? ([
            [t("palette.page.devsecops"), "/devsecops"],
            [t("panels.cru.palette"), "/devsecops/dashboard"],
            [t("panels.sviluppo"), "/devsecops/development"],
            [t("environments.palette"), "/devsecops/environments"],
            [t("environments.elenco.palette"), "/devsecops/environments", { view: "installations" }],
            [t("palette.page.dora"), "/devsecops/metrics"],
            ...(reads(perms, "vuln.read") || me?.active_tenant?.leads_team
              ? ([[t("palette.page.vulns"), "/devsecops/vulnerabilities"]] as typeof pages)
              : []),
            ...(reads(perms, "vuln.read")
              ? ([
                  [t("posture.title"), "/devsecops/posture"],
                  [t("reach.title"), "/devsecops/reach"],
                ] as typeof pages)
              : []),
            [t("palette.page.adherence"), "/settings/devsecops/policy", { tab: "adherence" }],
          ] as typeof pages)
        : []),
      ...(me?.active_tenant?.leads_team ? ([[t("posture.m.title"), "/my-applications"]] as typeof pages) : []),
      [t("palette.page.profile"), "/profile"],
      [t("palette.page.timesheet"), "/time"],
      ...(wholeOrg
        ? ([
            [t("palette.page.timeReport"), "/time/report"],
            [t("palette.page.timeTeam"), "/time/team"],
          ] as typeof pages)
        : []),
    ];
    const has = (...ps: string[]) => perms.includes("*") || ps.some((p) => perms.includes(p));
    if (has("grc.read", "grc.admin")) pages.push([t("palette.page.compliance"), "/compliance"]);
    if (has("finance.read")) pages.push([t("palette.page.finance"), "/finance"]);
    if (has("element.read")) pages.push([tr("budget.nav.treePalette"), "/budget"]);
    if (has("portal.submit") || orgWrite) pages.push([t("palette.page.portal"), "/portal"]);
    if (hasLists) pages.push([t("shell.menu.lists.title"), "/lists"]);
    for (const [label, to, search] of pages) {
      if (match(label) && pathVisible(me, to))
        out.push({ id: `p-${label}`, group: t("palette.group.pages"), label, detail: to, run: () => go(to, search) });
    }
    // Pagine della configurazione: le stesse del menu, con gli stessi permessi.
    const shown = new Set<string>();
    for (const it of navConfig) {
      if (match(it.label, it.to) && pathVisible(me, it.to!)) {
        shown.add(it.to!);
        out.push({
          id: `cfg-${it.to}`,
          group: t("keyboard.group.config"),
          label: it.label,
          detail: it.to,
          run: () => go(it.to!),
        });
      }
    }
    // Poi le voci dell'indice trovate per titolo, descrizione o sinonimi, senza ripetere le pagine già elencate.
    if (q) {
      for (const e of searchEntries(configIndex, q)) {
        const href = entryHref(e);
        if (shown.has(href)) continue;
        shown.add(href);
        out.push({
          id: `idx-${e.id}`,
          group: t("keyboard.group.config"),
          label: e.title,
          detail: href,
          run: () => go(e.to, e.search),
        });
      }
    }
    if (!q) {
      for (const r of recent)
        out.push({ id: `r-${r}`, group: t("palette.group.recent"), label: r, run: () => setText(r) });
    }
    return out;
    // go, move, follow, assign e openElement dipendono solo da valori già elencati.
  }, [
    hasHome,
    text,
    dq,
    related.cycles,
    related.groups,
    detail.data,
    watch.data,
    found.data,
    vulns.data,
    people.data,
    units.data,
    current,
    recent,
    perms.join(","),
    me,
    tn.byKey,
    workTypes,
    navConfig,
    configIndex,
    hasLists,
    only,
  ]);

  const groups = [
    t("palette.group.actions"),
    t("keyboard.group.commands"),
    ...[
      ...new Set(
        [...TYPE_ORDER, ...tn.items.map((t) => t.key)].filter((k) => tn.byKey.has(k)).map((k) => tn.plural(k)),
      ),
    ],
    t("palette.group.otherItems"),
    t("palette.group.cycles"),
    t("palette.group.releases"),
    t("palette.group.vulns"),
    t("keyboard.group.people"),
    t("keyboard.group.units"),
    t("palette.group.recent"),
    t("palette.group.pages"),
    t("keyboard.group.config"),
  ];
  // Le frecce seguono l'elenco come si legge, un gruppo dopo l'altro.
  const items = inGroupOrder(built, groups);
  const enabled = items.filter((i) => !i.disabled);
  const cur = enabled.length ? enabled[Math.min(active, enabled.length - 1)] : undefined;
  useEffect(() => {
    setActive(0);
    setActIdx(0);
  }, [text]);
  useEffect(() => setActIdx(0), [cur?.id]);
  useEffect(() => {
    if (cur) list.current?.querySelector(`[data-id="${CSS.escape(cur.id)}"]`)?.scrollIntoView({ block: "nearest" });
  }, [cur]);

  const acts = (it: Item): Act[] => [{ id: "open", label: t("keyboard.act.open"), run: it.run }, ...(it.more ?? [])];

  const loading =
    (related.loading || found.isFetching || people.isFetching || units.isFetching) && text.trim().length >= 2;

  return (
    <div
      className="fixed inset-0 z-[70] flex items-start justify-center bg-black/40 md:px-4 md:pt-[12vh]"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("palette.dialog")}
        className="flex w-full flex-col border-rule bg-bg max-md:h-dvh md:max-h-[70vh] md:max-w-[640px] md:border-[1.5px]"
      >
        {pending ? (
          <form
            className="flex flex-col gap-3 p-4"
            onSubmit={(e) => {
              e.preventDefault();
              move.mutate({ el: pending.el, t: pending.t, note: comment.trim() || undefined });
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                setPending(null);
                setTimeout(() => input.current?.focus());
              }
            }}
          >
            <span className="font-mono text-[12px] text-accent">{pending.el.key}</span>
            {needsConfirm(pending.t) && (
              <>
                <p className="m-0 font-semibold">{t("budgetCheck.confirmTitle", { step: pending.t.label })}</p>
                <StepEffects step={pending.t} itemKey={pending.el.key} phase={stateName(pending.t.to)} />
              </>
            )}
            {writes && (
              <label className="flex flex-col gap-1">
                <span className="label">
                  {pending.t.comment_required
                    ? t("palette.reasonFor", { name: pending.t.label })
                    : t("risks.norme.conferma.nota")}
                </span>
                <textarea
                  autoFocus
                  required={pending.t.comment_required}
                  className="field min-h-24"
                  value={comment}
                  onChange={(e) => setComment(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                      e.preventDefault();
                      e.currentTarget.form?.requestSubmit();
                    }
                  }}
                />
              </label>
            )}
            <ErrorNote error={move.error} />
            <div className="flex gap-2">
              <button
                className="btn btn-primary"
                autoFocus={!writes}
                disabled={move.isPending || (pending.t.comment_required && !comment.trim())}
              >
                {t("palette.confirm")}
              </button>
              <button type="button" className="btn" onClick={() => setPending(null)}>
                {t("palette.back")}
              </button>
            </div>
          </form>
        ) : (
          <>
            <div className="flex items-center border-b-2 border-rule">
              <span className="self-stretch bg-rule px-3 font-mono text-[11.5px] leading-[44px] text-bg">
                {t("palette.search.label")}
              </span>
              <input
                ref={input}
                value={text}
                onChange={(e) => setText(e.target.value)}
                role="combobox"
                aria-expanded="true"
                aria-controls="palette-risultati"
                aria-activedescendant={cur ? `palette-${cur.id}` : undefined}
                aria-label={t("palette.input.label")}
                placeholder={t("palette.input.placeholder")}
                autoComplete="off"
                spellCheck={false}
                enterKeyHint="search"
                className="h-11 min-w-0 flex-1 border-0 bg-bg px-3 text-[15px] text-fg outline-none"
                onKeyDown={(e) => {
                  switch (e.key) {
                    case "ArrowDown":
                      e.preventDefault();
                      if (enabled.length) setActive((a) => (Math.min(a, enabled.length - 1) + 1) % enabled.length);
                      break;
                    case "ArrowUp":
                      e.preventDefault();
                      if (enabled.length)
                        setActive((a) => (Math.min(a, enabled.length - 1) - 1 + enabled.length) % enabled.length);
                      break;
                    case "Enter": {
                      if (!only && (e.shiftKey || !cur || dq !== text) && text.trim().length >= 2) {
                        e.preventDefault();
                        showResults();
                        break;
                      }
                      e.preventDefault();
                      const list = cur ? acts(cur) : [];
                      (list[Math.min(actIdx, list.length - 1)] ?? cur)?.run();
                      break;
                    }
                    case "Escape":
                      e.preventDefault();
                      onClose();
                      break;
                    case "Tab": {
                      // Il fuoco resta nella palette; Tab passa all'azione diretta successiva del risultato.
                      e.preventDefault();
                      const n = cur ? acts(cur).length : 0;
                      if (n > 1) setActIdx((a) => (a + (e.shiftKey ? -1 : 1) + n) % n);
                      break;
                    }
                  }
                }}
              />
              <span className="px-3 font-mono text-[11px] text-muted tabular" aria-live="polite">
                {loading ? "…" : ""}
              </span>
              <button type="button" className="btn mr-1 border-transparent md:hidden" onClick={onClose}>
                {t("keyboard.close")}
              </button>
            </div>
            {!only && text.trim().length >= 2 && (
              <button
                type="button"
                className="flex items-center justify-between border-b border-hair px-4 py-2 text-sm font-bold text-accent hover:underline"
                onClick={showResults}
              >
                {t("palette.expand")} <kbd className="text-xs">⇧ ↵</kbd>
              </button>
            )}
            <ul
              id="palette-risultati"
              ref={list}
              role="listbox"
              aria-label={t("palette.results")}
              className="m-0 min-h-0 flex-1 list-none overflow-y-auto p-0"
            >
              {groups.map((g) => {
                const rows = items.filter((i) => i.group === g);
                if (!rows.length) return null;
                return (
                  <li key={g} role="presentation">
                    <div className="label border-b border-hair px-3 pt-3 pb-1 text-muted">{g}</div>
                    <ul role="group" aria-label={g} className="m-0 list-none p-0">
                      {rows.map((it) => {
                        const sel = cur?.id === it.id;
                        const list = acts(it);
                        const chips = (touch: boolean) => (
                          <span className={touch ? "flex flex-wrap gap-2" : "inline-flex gap-1"}>
                            {list.map((a, i) => (
                              <button
                                key={a.id}
                                type="button"
                                tabIndex={-1}
                                data-action={a.id}
                                onMouseDown={(e) => {
                                  e.preventDefault();
                                  e.stopPropagation();
                                  a.run();
                                }}
                                className={`border px-1.5 py-px text-[11.5px] ${touch ? "touch-44" : ""} ${sel && i === actIdx ? "border-fg bg-fg text-bg" : "border-hair text-muted hover:text-fg"}`}
                              >
                                {a.label}
                              </button>
                            ))}
                          </span>
                        );
                        return (
                          <li
                            key={it.id}
                            id={`palette-${it.id}`}
                            data-id={it.id}
                            role="option"
                            aria-selected={sel}
                            aria-disabled={it.disabled || undefined}
                            onMouseDown={(e) => {
                              e.preventDefault();
                              if (!it.disabled) it.run();
                            }}
                            onMouseMove={() => {
                              const k = enabled.indexOf(it);
                              if (k >= 0 && k !== active) setActive(k);
                            }}
                            className={`flex flex-col border-b border-hair px-3 py-2 ${it.disabled ? "cursor-not-allowed text-muted" : "cursor-pointer"} ${sel ? "bg-sel" : ""}`}
                          >
                            <span className="flex items-baseline gap-3">
                              {it.keyText && (
                                <span className="shrink-0 font-mono text-[12px] font-medium text-accent">
                                  {it.keyText}
                                </span>
                              )}
                              <span className={`min-w-0 flex-1 [overflow-wrap:anywhere] ${sel ? "font-semibold" : ""}`}>
                                {it.label}
                              </span>
                              {it.detail && (
                                <span className="hidden max-w-[40%] text-right text-[12px] [overflow-wrap:anywhere] text-muted sm:inline">
                                  {it.detail}
                                </span>
                              )}
                              {!!it.more?.length && sel && (
                                <span className="hidden shrink-0 md:inline-flex">{chips(false)}</span>
                              )}
                            </span>
                            {!!it.more?.length && <span className="mt-1 flex md:hidden">{chips(true)}</span>}
                          </li>
                        );
                      })}
                    </ul>
                  </li>
                );
              })}
              {text.trim().length >= 2 &&
                !loading &&
                found.data &&
                found.data.items.length === 0 &&
                !items.some((i) => i.group !== t("palette.group.pages")) && (
                  <li className="px-3 py-4 text-muted">{t("palette.noResults", { text: text.trim() })}</li>
                )}
              {only === "phase" && items.length === 0 && (
                <li className="px-3 py-4 text-muted">{t("keyboard.noPhase")}</li>
              )}
            </ul>
            {(move.error || follow.error || found.error) && (
              <div className="border-t border-hair px-3 py-2">
                <ErrorNote error={move.error ?? follow.error ?? found.error} />
              </div>
            )}
            <div className="hidden border-t border-hair px-3 py-1.5 font-mono text-[11px] text-muted sm:block">
              {t("palette.hints")}
              {!!cur?.more?.length && ` · ${t("keyboard.hintTab")}`}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
