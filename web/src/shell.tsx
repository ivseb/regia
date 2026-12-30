import { AssistantScope } from "./pages/ai/assistantScope";
import { sessionQuery } from "./session";
import { Select } from "./components/select";
import { ScopePicker } from "./pages/programs/ScopePicker";
import { OtherOrganization, useTodoElsewhere } from "./components/otherOrganizations";
import {
  Fragment,
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Navigate, Link, Outlet, useNavigate, useRouterState } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tempoApi } from "./api/tempoApi";
import { api, ApiError, collab, type Me } from "./api";
import { todoApi } from "./api/todoApi";
import { AiActivity, AiMark } from "./components/AiMark";
import { aiApi } from "./api/aiApi";
import { applyTheme, getTheme, type Theme } from "./theme";
import { ErrorNote } from "./components/ui";
import { useLiveUpdates } from "./live";
import { useBrowserAlerts } from "./useBrowserAlerts";
import { signOut } from "./lib/signOut";
import {
  createKinds,
  SHORTCUT,
  useCurrentKey,
  useKeyboardShortcuts,
  usePaletteShortcut,
  type CreateKind,
  type ItemAction,
  type PaletteStart,
} from "./shortcuts";
import { FavoriteViews } from "./views/FavoriteViews";
import { EmergencyMenuLink } from "./pages/access/EmergencyMenuLink";
import { viewsApi } from "./views/viewsApi";
import {
  buildNav,
  menuTrimmed,
  navItemActive,
  navPages,
  sectionKey,
  type MenuView,
  type NavItem,
  type NavSection,
} from "./nav";
import { Avatar, ModuleChip, uiIconOfPath, uiModuleOfPath } from "./components/moduleIcon";
import { useExplain } from "./components/tidy";
import { useTypeNames } from "./api/typesApi";
import { homeApi } from "./api/homeApi";
import { cveOnly, moduleOfPath, moduleOn, pathAfterSwitch, pathOn, type ModuleKey } from "./modules";
import { useT } from "./i18n/react";
import { Logo, SourceLink } from "./components/brand";
import { SetupStrip } from "./pages/setup/SetupStrip";
import { SandboxBar } from "./pages/setup/SandboxBar";
import { OrganizationSuspended } from "./pages/admin/OrganizationSuspended";
import { tr } from "./i18n/core";
import type { Key } from "./i18n/core";
import { startVisita, useVisita } from "./pages/guided/visita";
import { useCriticalityLabels } from "./lib/criticality";
import { setAppBadge } from "./lib/installApp";
import { canSimulate, openSimulate, useSimulateOpen } from "./pages/admin/impersonate";

// Palette dei comandi: si carica alla prima apertura (piano, passo 16).
const CommandPalette = lazy(() => import("./palette").then((m) => ({ default: m.CommandPalette })));
// Pannello «?» e dialogo «+ Crea» (keyboard.tsx): si caricano alla prima apertura.
const KeyboardLayer = lazy(() => import("./keyboard").then((m) => ({ default: m.KeyboardLayer })));
// Pannello «Assistente» (pages/ai/Assistant.tsx): si carica alla prima apertura.
// Motivazione delle azioni d'ufficio dell'amministratore (byAdmin.ts): un dialogo solo per tutte le pagine.
const CorrectionDialog = lazy(() =>
  import("./components/CorrectionDialog").then((m) => ({ default: m.CorrectionDialog })),
);
const ByAdminDialog = lazy(() => import("./pages/admin/ByAdminDialog").then((m) => ({ default: m.ByAdminDialog })));
const AssistantPanel = lazy(() => import("./pages/ai/Assistant").then((m) => ({ default: m.AssistantPanel })));
// Visita guidata «La storia di una richiesta» (pages/guided/GuidedTour.tsx): si carica quando si avvia.
const GuidedTour = lazy(() => import("./pages/guided/GuidedTour").then((m) => ({ default: m.GuidedTour })));
// Simulare un utente (impersonate.ts, pages/admin/ImpersonateUser.tsx): la finestra di scelta e la barra in basso; si
// caricano solo per chi sta simulando o apre la scelta.
const SimulateLayer = lazy(() => import("./pages/admin/ImpersonateUser").then((m) => ({ default: m.SimulateLayer })));
// Accesso (pages/auth/Login.tsx, con il secondo passo dell'MFA): si carica solo senza sessione.
const Login = lazy(() => import("./pages/auth/Login").then((m) => ({ default: m.Login })));
// Portale del fornitore (pages/suppliers/Portal.tsx): un guscio suo, che non chiama le API interne.
const SupplierShell = lazy(() => import("./pages/suppliers/Portal").then((m) => ({ default: m.SupplierShell })));

export function useMe() {
  return useQuery(sessionQuery);
}

/** Radice: senza sessione mostra l'accesso, altrimenti il guscio con la pagina corrente. */
export function Root() {
  const me = useMe();
  // Link monouso (invito, scelta della password): pagine pubbliche, con o senza sessione.
  const path = useRouterState({ select: (s) => s.location.pathname });
  if (path.startsWith("/invite/") || path.startsWith("/password/")) return <Outlet />;
  if (me.isPending) return null;
  // Consenso al collegamento di un'app (OAuth): senza menu; senza sessione prima l'accesso, poi si torna qui.
  if (path === "/authorize") {
    const needsLogin =
      me.error instanceof ApiError &&
      me.error.status === 401 &&
      new URLSearchParams(window.location.search).has("request");
    return needsLogin ? (
      <Suspense fallback={null}>
        <Login />
      </Suspense>
    ) : (
      <Outlet />
    );
  }
  if (me.error instanceof ApiError && me.error.status === 401)
    return (
      <Suspense fallback={null}>
        <Login />
      </Suspense>
    );
  if (me.error)
    return (
      <div className="p-8">
        <ErrorNote error={me.error} />
      </div>
    );
  return (
    <>
      <Guscio me={me.data!} />
      <Simulate me={me.data!} />
    </>
  );
}

/** Il guscio giusto per la persona: interno, portale del richiedente o portale del fornitore. */
function Guscio({ me }: { me: Me }) {
  // Portale del richiedente (piano, passo 14): i membri «requester» non vedono i menu interni.
  if (me.active_tenant?.member_type === "requester")
    return (
      <PortalShell me={me}>
        <Outlet />
      </PortalShell>
    );
  // Persone dei fornitori delegati: solo il loro portale (/supplier), con le API che il server lascia passare.
  if (me.active_tenant?.member_type === "supplier") {
    return (
      <Suspense fallback={null}>
        <SupplierShell me={me}>
          <Outlet />
        </SupplierShell>
      </Suspense>
    );
  }
  return (
    <Shell me={me}>
      <Outlet />
    </Shell>
  );
}

/** Simulazione di un utente: sopra qualunque guscio, perché chi amministra può simulare anche un richiedente o un fornitore. */
function Simulate({ me }: { me: Me }) {
  const open = useSimulateOpen();
  if (!me.impersonated_by && !open) return null;
  return (
    <Suspense fallback={null}>
      <SimulateLayer me={me} />
    </Suspense>
  );
}

// All'apertura di «Da fare» o della pagina iniziale il totale è già nella risposta usata dalla pagina.
// Menu, campanello e lista condividono la stessa lettura e lo stesso aggiornamento.
function useTodoCounter(enabled: boolean) {
  const home = useRouterState({ select: (s) => ["/todo", "/home"].includes(s.location.pathname) });
  const list = useQuery({
    queryKey: ["todo"],
    queryFn: todoApi.todo,
    enabled: enabled && home,
    refetchInterval: 120_000,
    select: (data) => data.counts,
  });
  const count = useQuery({
    queryKey: ["todo", "count"],
    queryFn: todoApi.count,
    enabled: enabled && !home,
    refetchInterval: 120_000,
  });
  return home ? list : count;
}

function Shell({ me, children }: { me: Me; children: ReactNode }) {
  const t = useT();
  const qc = useQueryClient();
  // «Da fare»: un solo numero per ciò che chiede un'azione, per il menu e per il campanello.
  const todoCount = useTodoCounter(!!me.active_tenant && !cveOnly(me));
  // Avvisi non letti: il numero accanto ad «Attività».
  const unread = useQuery({
    queryKey: ["notifications", "count"],
    queryFn: collab.unread,
    enabled: !!me.active_tenant,
    refetchInterval: 120_000,
  });
  // Timesheet da approvare (piano, passo 18): il numero accanto alla voce Timesheet.
  const timePending = useQuery({
    queryKey: ["tempo", "pending"],
    queryFn: tempoApi.pending,
    enabled: !!me.active_tenant && moduleOn(me, "timesheet"),
    staleTime: 60_000,
  });
  useLiveUpdates(me.active_tenant?.tenant_id);
  useBrowserAlerts(me);
  // I nomi della criticità scelti dall'azienda, pronti prima che le pagine li mostrino.
  useCriticalityLabels(!!me.active_tenant);
  // Sotto i 768 px il menu è a scomparsa: si apre dalla barra in alto e si chiude cambiando pagina.
  const [menuOpen, setMenuOpen] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const path = useRouterState({ select: (s) => s.location.pathname });
  useEffect(() => setMenuOpen(false), [path]);
  // Palette dei comandi ⌘K / Ctrl+K (piano, passo 16), disponibile in tutta l'app.
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [paletteStart, setPaletteStart] = useState<PaletteStart | undefined>();
  const openPalette = useCallback((start?: PaletteStart) => {
    setPaletteStart(start);
    setPaletteOpen(true);
  }, []);
  const togglePalette = useCallback(() => {
    setPaletteStart(undefined);
    setPaletteOpen((o) => !o);
  }, []);
  usePaletteShortcut(togglePalette);
  // Assistente: solo con l'AI accesa e un modello pronto.
  const aiStatus = useQuery({
    queryKey: ["ai-status"],
    queryFn: aiApi.status,
    enabled: !!me.active_tenant && !cveOnly(me),
    staleTime: 60_000,
    refetchInterval: (q) => (q.state.data?.intake_running ? 4000 : false),
  });
  const aiReady = !cveOnly(me) && !!me.active_tenant && !!aiStatus.data?.enabled && !!aiStatus.data?.ready;
  const [assistantOpen, setAssistantOpen] = useState(false);
  const [talkAbout, setTalkAbout] = useState<string[]>([]);
  const [scope, register] = useState("");
  const [host, mount] = useState<HTMLDivElement | null>(null);
  const closeLocalAssistant = useCallback(() => {
    setAssistantOpen(false);
    setTalkAbout([]);
  }, []);
  const localAssistant = useMemo(
    () =>
      aiReady
        ? {
            register,
            host,
            open: () => setAssistantOpen(true),
            close: closeLocalAssistant,
            discuss: (items: string[]) => {
              setTalkAbout(items);
              setAssistantOpen(true);
            },
          }
        : null,
    [aiReady, host, closeLocalAssistant],
  );
  useEffect(() => setAssistantOpen(false), [me.active_tenant?.tenant_id]);
  // Tastiera e «+ Crea»: pannello «?», dialogo di creazione e avvisi brevi.
  const navigate = useNavigate();
  const [helpOpen, setHelpOpen] = useState(false);
  const [creating, setCreating] = useState<{ kind?: CreateKind } | null>(null);
  useEffect(() => {
    if (!menuOpen || paletteOpen || helpOpen || creating || assistantOpen) return;
    const dismiss = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented || event.isComposing) return;
      // Il primo Esc spetta al selettore o al dialogo sopra il menu.
      if (
        Array.from(
          document.querySelectorAll('[role="dialog"], [role="menu"], [role="listbox"], [aria-modal="true"]'),
        ).some((el) => el.getClientRects().length > 0)
      )
        return;
      setMenuOpen(false);
      menuButton.current?.focus({ preventScroll: true });
    };
    window.addEventListener("keydown", dismiss);
    return () => window.removeEventListener("keydown", dismiss);
  }, [menuOpen, paletteOpen, helpOpen, creating, assistantOpen]);
  const [notice, setNotice] = useState("");
  const noticeTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const notify = useCallback((text: string) => {
    setNotice(text);
    clearTimeout(noticeTimer.current);
    noticeTimer.current = setTimeout(() => setNotice(""), 4000);
  }, []);
  // l'avviso breve della pagina precedente non segue il cambio di organizzazione.
  useEffect(() => setNotice(""), [me.active_tenant?.tenant_id]);
  // Quattro occhi: una modifica sensibile salvata da un responsabile diventa una proposta (202).
  useEffect(() => {
    const onProposed = () => {
      notify(tr("settings.quattroOcchi.proposedNotice"));
      for (const k of [["config-proposals"], ["todo"]]) void qc.invalidateQueries({ queryKey: k });
    };
    window.addEventListener("regia:proposed", onProposed);
    return () => window.removeEventListener("regia:proposed", onProposed);
  }, [notify, qc]);
  const canCreate = createKinds(me).length > 0;
  // Il comando resta nella testata. Le pagine con creazione propria lo conservano solo nel menu.
  const mobileCreate =
    canCreate &&
    !MOBILE_CREATE_EXCLUDED.some((x) => path === x || path.startsWith(x + "/")) &&
    !path.includes("/meetings/");
  const openCreate = useCallback((kind?: CreateKind) => setCreating({ kind }), []);
  const visita = useVisita();
  const tenantName =
    me.tenants.find((t) => t.tenant_id === me.active_tenant?.tenant_id)?.name ?? me.tenants[0]?.name ?? "Regia";
  // Organizzazioni sospese: se l'account non ne ha di attive, la pagina lo dice invece di un errore generico.
  const suspendedOrgs = me.tenants.filter((o) => o.status && o.status !== "active");
  const switchTenant = useMutation({
    mutationFn: api.switchTenant,
    onSuccess: (m) => {
      // Si azzerano i dati dell'organizzazione precedente, anche quelli sotto «me» (il profilo «Per Regia sei»
      // dipende dall'organizzazione): resta solo /me, appena aggiornato. I componenti restano collegati e ricaricano.
      qc.setQueryData(["me"], m);
      qc.resetQueries({ predicate: (q) => !(q.queryKey.length === 1 && q.queryKey[0] === "me") });
      // Pilota «Home lab», difetto 8: se nella nuova organizzazione la pagina non vale, si va all'inizio.
      const next = pathAfterSwitch(m, path);
      if (next !== path) navigate({ to: next as never });
    },
  });
  const logout = useMutation({
    mutationFn: signOut,
    onSuccess: () => {
      qc.clear();
      window.location.assign("/");
    },
  });

  const tn = useTypeNames();
  // «Inizio» e «I miei grafici» solo a chi ha una vista o può averne una.
  const home = useQuery({
    queryKey: ["home"],
    queryFn: homeApi.get,
    enabled: !!me.active_tenant && !cveOnly(me),
    staleTime: 60_000,
    select: (h) => h.views.length + h.available.length > 0,
  });
  const counts = {
    home: home.data,
    todo: todoCount.data?.total,
    todoMore: todoCount.data?.more,
    activity: unread.data?.unread,
    // Le richieste di correzione delle settimane approvate non sono «da approvare»: non si contano qui.
    timePending: timePending.data?.items.filter((p) => p.correction == null).length,
  };
  // Menu per ruolo: solo le aree su cui la persona lavora; «Mostra tutto il menu» riapre le altre.
  const profilo = useQuery({
    queryKey: ["me", "profilo"],
    queryFn: todoApi.profile,
    enabled: !!me.active_tenant,
    staleTime: 5 * 60_000,
  });
  const [showAll, setShowAll] = useMenuAll(me.active_tenant?.member_id ?? "");
  // Finché il profilo non è arrivato nessuna voce sparisce: nel dubbio il menu resta intero.
  const menuView: MenuView = { areas: profilo.data?.areas ?? [], all: showAll || !profilo.data, path };
  const sections = buildNav(me, counts, tn, menuView);
  const trimmed = !!profilo.data && menuTrimmed(me, counts, tn, menuView);
  // Tutte le pagine del menu, anche quelle riunite in una voce o in un indice (Configurazione, Elenchi).
  const pages = navPages(me, counts, tn);

  // Pagine raggiungibili con «g» + lettera: le pagine del menu (con i permessi e i moduli accesi) e le due fisse.
  const allowedKey = pages.map((i) => i.to ?? "").join("|");
  const allowed = useMemo(
    () => new Set<string>(["/notifications", "/profile", ...allowedKey.split("|")]),
    [allowedKey],
  );
  // Aree del menu: partono aperte, perché ci sono solo quelle della persona; un clic le chiude e la scelta si
  // ricorda per persona, su questo browser. Quella della pagina attiva resta sempre aperta.
  const member = me.active_tenant?.member_id ?? "";
  const [aree, setArea] = useAreeMenu(member);
  // Chi amministra ha tutte le aree: DevSecOps, la più lunga, parte chiusa per tenere corto il menu.
  const everything = !!me.active_tenant?.permissions.some((p) => p === "*" || p === "tenant.admin");
  const areaOpen = (key: string) => aree[key] ?? (key !== "devsecops" || !everything || showAll);
  // Menu a sole icone (dal tablet in su): la scelta si ricorda per persona; sul telefono il menu resta intero.
  const [icone, setIcone] = useMenuIcone(member);
  const desktop = useDesktop();
  const compatto = icone && desktop;
  const currentKey = useCurrentKey();
  useKeyboardShortcuts(
    {
      allowed,
      help: () => setHelpOpen(true),
      create: () => canCreate && openCreate(),
      search: openPalette,
      go: (to) => navigate({ to: to as never }),
      open: (key) => navigate({ to: "/e/$key", params: { key } }),
      item: (action: ItemAction, key) => {
        if (action === "phase") return openPalette({ only: "phase", key });
        void import("./keyboard").then((m) =>
          m.runItemAction(action, key, { me, qc, notify, navigate: (to, hash) => navigate({ to: to as never, hash }) }),
        );
      },
    },
    currentKey,
  );

  // Titolo della scheda del browser: la voce di menu della pagina corrente (le pagine con un
  // titolo proprio, come elementi e documenti, lo impostano dopo aver caricato i dati).
  // Il layout effect gira prima degli effetti dei figli: le pagine con un titolo proprio (e la pagina
  // «non trovato», anche sotto una voce di menu come /architecture/xyz) lo impostano dopo di lui.
  const navTitle = pageTitleFor(path, pages);
  useLayoutEffect(() => {
    if (navTitle) document.title = `${navTitle} · Regia`;
  }, [navTitle, path]);

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <a href="#contenuto" className="skip-link">
        {t("shell.skip")}
      </a>
      <div className="sticky top-0 z-40 bg-bg md:hidden print:hidden">
        <header className="ux-mobile flex items-center gap-2 border-b border-hair bg-bg px-4 py-1 md:hidden">
          <Logo />
          <span
            className="line-clamp-2 min-w-0 flex-1 text-[13px] leading-tight font-bold [overflow-wrap:anywhere]"
            title={tenantName}
          >
            {tenantName}
          </span>
          <button
            className="ux-search"
            aria-haspopup="dialog"
            aria-label={t("shell.search")}
            title={t("shell.search")}
            onClick={() => openPalette()}
          >
            <svg
              width="20"
              height="20"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              aria-hidden="true"
            >
              <circle cx="10" cy="10" r="7" />
              <path d="m15 15 6 6" />
            </svg>
          </button>
          {mobileCreate && !menuOpen && !paletteOpen && !creating && (
            <button
              type="button"
              className="ux-create"
              aria-label={t("keyboard.create.button")}
              title={t("keyboard.create.button")}
              aria-haspopup="dialog"
              onClick={() => openCreate()}
            >
              <span aria-hidden="true">+</span>
            </button>
          )}
          <Bell enabled={!!me.active_tenant} todo />
          <button
            ref={menuButton}
            className="btn py-1"
            aria-expanded={menuOpen}
            aria-controls="menu-principale"
            onClick={() => setMenuOpen((o) => !o)}
          >
            {menuOpen ? t("shell.menu.close") : t("shell.menu.open")}
          </button>
        </header>
        {!desktop && member && <ScopePicker member={member} path={path} bar="border-b border-hair px-3 py-1" />}
      </div>
      <nav
        id="menu-principale"
        aria-label={t("shell.mainNav")}
        className={`${menuOpen ? "fixed inset-x-0 top-[53px] bottom-0 z-50 flex overflow-y-auto bg-side" : "hidden"} flex-col border-r border-hair bg-side md:sticky md:top-0 md:flex md:h-screen md:shrink-0 md:overflow-y-auto ${compatto ? "items-center gap-1.5 px-2 py-3 md:w-14" : "gap-5 px-3 py-4 md:w-[248px]"}`}
        data-compatto={compatto || undefined}
      >
        {compatto ? (
          <MenuIcone
            me={me}
            tenantName={tenantName}
            sections={sections}
            path={path}
            onPickTenant={(id) => switchTenant.mutate(id)}
            onSearch={() => openPalette()}
            onCreate={canCreate ? () => openCreate() : undefined}
            onHelp={() => setHelpOpen(true)}
            onAssistant={aiReady ? () => setAssistantOpen(true) : undefined}
            assistantOpen={assistantOpen}
            mostraTutto={trimmed ? { on: showAll, set: setShowAll } : undefined}
            onLogout={() => logout.mutate()}
            onNames={() => setIcone(false)}
          />
        ) : (
          <>
            <div className="flex items-center gap-2.5">
              <Logo />
              {me.tenants.length + (me.other_tenants?.length ?? 0) > 1 ? (
                <OrgSelect me={me} onPick={(id) => switchTenant.mutate(id)} />
              ) : (
                <span className="text-[15px] font-bold">{me.tenants[0]?.name ?? t("shell.noOrganization")}</span>
              )}
              <span className="ml-auto hidden shrink-0 md:inline-flex">
                <Bell enabled={!!me.active_tenant} todo />
              </span>
            </div>

            {me.is_platform_admin && (
              <Link
                to={"/platform/organizations" as never}
                className="-mt-3 flex min-h-11 shrink-0 items-center text-[12.5px] text-muted underline hover:text-fg md:min-h-0"
              >
                {t("organizations.manage")}
              </Link>
            )}
            <button
              className="hidden items-center gap-2 border border-hair px-2.5 py-1.5 text-left text-muted hover:border-rule hover:text-fg md:flex"
              aria-haspopup="dialog"
              aria-keyshortcuts="Meta+K Control+K"
              onClick={() => openPalette()}
            >
              <span className="flex-1">{t("shell.searchOrGo")}</span>
              <kbd className="font-mono text-[11px]">{SHORTCUT}</kbd>
            </button>
            <div className="hidden gap-1.5 md:flex">
              {canCreate && (
                <button
                  className="btn btn-primary flex-1 justify-center"
                  aria-haspopup="dialog"
                  aria-keyshortcuts="c"
                  onClick={() => openCreate()}
                >
                  {t("keyboard.create.button")}
                  {/* La scorciatoia come un tasto: piena opacità, centrata sulla riga e con un bordo, così
                  sul colore d'accento non sembra una lettera tagliata. */}
                  <kbd className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-[3px] border border-current/50 px-1 font-mono text-[11px] leading-none font-semibold">
                    C
                  </kbd>
                </button>
              )}
              <button
                className="btn flex-1 justify-center md:flex-none"
                aria-haspopup="dialog"
                aria-keyshortcuts="?"
                aria-label={t("keyboard.help.open")}
                title={t("keyboard.help.open")}
                onClick={() => setHelpOpen(true)}
              >
                ?
              </button>
            </div>
            {aiReady && (
              <button
                className="btn justify-center"
                aria-haspopup="dialog"
                aria-expanded={assistantOpen}
                data-testid="apri-assistente"
                onClick={() => setAssistantOpen(true)}
              >
                <AiMark /> {t("ai.panel.open")}
              </button>
            )}
            <FavoriteViews enabled={!!me.active_tenant} />
            {sections.map((sec) => {
              const key = sectionKey(sec);
              const open = areaOpen(key);
              return (
                <NavGroup
                  key={key}
                  id={key}
                  sec={sec}
                  path={path}
                  closed={!open}
                  onToggle={() => setArea(key, !open)}
                />
              );
            })}
            {trimmed && (
              <button
                type="button"
                className="-mt-2 min-h-11 shrink-0 self-start text-left text-[12.5px] text-muted underline hover:text-fg md:min-h-0"
                data-testid="menu-mostra-tutto"
                onClick={() => setShowAll(!showAll)}
              >
                {showAll ? t("shell.menuHints.onlyMine") : t("shell.menuHints.showAll")}
              </button>
            )}
            <div className="mt-auto flex flex-col gap-3 border-t border-hair pt-4">
              {me.active_tenant && (
                <button
                  type="button"
                  className="flex min-h-11 items-center gap-2 text-left text-[13px] text-fg underline decoration-hair underline-offset-4 hover:decoration-fg md:min-h-0"
                  aria-haspopup="dialog"
                  data-testid="avvia-visita"
                  onClick={() => {
                    setMenuOpen(false);
                    startVisita();
                  }}
                >
                  <span
                    className="inline-flex size-5 shrink-0 items-center justify-center rounded-full border border-rule font-mono text-[11px] font-bold"
                    aria-hidden="true"
                  >
                    ?
                  </span>
                  {t("tour.start")}
                </button>
              )}
              <SimulateEntry me={me} onOpen={() => setMenuOpen(false)} />
              <EmergencyMenuLink onOpen={() => setMenuOpen(false)} />
              <ThemeSwitch />
              <button
                type="button"
                className="hidden items-center gap-2 text-left text-[12.5px] text-muted underline hover:text-fg md:flex"
                data-testid="menu-solo-icone"
                onClick={() => setIcone(true)}
              >
                <FrecciaMenu verso="sinistra" />
                {t("shell.menu.icons")}
              </button>
              <div className="flex items-center gap-2.5">
                <Link
                  to="/profile"
                  title={t("shell.profileLink")}
                  className="flex min-w-0 flex-1 items-center gap-2.5 text-fg no-underline hover:text-accent"
                >
                  <Avatar name={me.display_name} className="size-7 text-[11px]" />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="font-semibold [overflow-wrap:anywhere]">{me.display_name}</span>
                    <span className="text-[12px] [overflow-wrap:anywhere] text-muted">{me.email}</span>
                  </span>
                </Link>
                <button
                  className="touch-44 text-[12px] text-muted underline hover:text-fg"
                  onClick={() => logout.mutate()}
                >
                  {t("shell.logout")}
                </button>
              </div>
              <SourceLink className="text-muted" />
            </div>
          </>
        )}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col">
        {me.active_tenant && (
          <div className="sticky top-0 z-30 hidden min-w-0 items-center gap-3 border-b border-hair bg-bg px-4 py-2 md:flex print:hidden">
            {desktop && <ScopePicker member={member} path={path} />}
            <button
              type="button"
              aria-haspopup="dialog"
              className="ml-auto flex min-h-9 min-w-0 flex-1 max-w-2xl items-center justify-center lg:justify-start gap-3 rounded-lg border border-hair px-3 text-sm text-muted hover:border-current hover:text-fg"
              onClick={() => openPalette()}
            >
              <svg
                width="17"
                height="17"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                aria-hidden="true"
              >
                <circle cx="10" cy="10" r="7" />
                <path d="m15 15 6 6" />
              </svg>
              <strong className="truncate text-fg max-lg:sr-only">{t("palette.global")}</strong>
              <span className="hidden truncate xl:block">{t("palette.hint")}</span>
              <kbd className="ml-auto text-xs max-lg:hidden">{SHORTCUT}</kbd>
            </button>
          </div>
        )}
        {!cveOnly(me) && aiStatus.data?.enabled && (
          <AiActivity background={!!aiStatus.data.intake_running} local={!!aiStatus.data.local} />
        )}
        <main
          id="contenuto"
          tabIndex={-1}
          data-modulo={uiModuleOfPath(path)}
          className="flex min-w-0 flex-1 flex-col outline-none"
        >
          {!me.active_tenant ? (
            // Le pagine di piattaforma restano raggiungibili al superamministratore anche senza organizzazione attiva.
            me.is_platform_admin && path.startsWith("/platform/") ? (
              <PageEnter path={path}>{children}</PageEnter>
            ) : suspendedOrgs.length > 0 ? (
              <OrganizationSuspended names={suspendedOrgs.map((o) => o.name)} />
            ) : (
              <p className="p-8 text-muted">{t("shell.noActiveOrg")}</p>
            )
          ) : pathOn(me, path) ? (
            <>
              <SandboxBar />
              {!cveOnly(me) && <SetupStrip me={me} />}
              {/* cambiando organizzazione la pagina si rimonta: conferme, bozze e messaggi dell'altra non restano. */}
              <AssistantScope.Provider value={localAssistant}>
                <PageEnter key={me.active_tenant.tenant_id} path={path}>
                  {children}
                </PageEnter>
              </AssistantScope.Provider>
            </>
          ) : cveOnly(me) ? (
            <Navigate to="/devsecops/vulnerabilities" replace />
          ) : (
            <ModuleOff module={moduleOfPath(path)!} me={me} />
          )}
        </main>
      </div>
      {me.active_tenant && paletteOpen && (
        <Suspense fallback={null}>
          <CommandPalette
            open={paletteOpen}
            start={paletteStart}
            onClose={() => setPaletteOpen(false)}
            notify={notify}
            onCreate={canCreate ? openCreate : undefined}
            onHelp={() => setHelpOpen(true)}
          />
        </Suspense>
      )}
      {(me.active_tenant?.permissions ?? []).some((p) => p === "*" || p === "tenant.admin") && (
        <Suspense fallback={null}>
          <ByAdminDialog />
        </Suspense>
      )}
      <Suspense fallback={null}>
        <CorrectionDialog />
      </Suspense>
      {aiReady && assistantOpen && (
        <Suspense fallback={null}>
          <AssistantPanel
            key={scope}
            mount={scope ? mount : undefined}
            me={me}
            items={talkAbout}
            onClose={closeLocalAssistant}
          />
        </Suspense>
      )}
      {me.active_tenant && (helpOpen || creating) && (
        <Suspense fallback={null}>
          <KeyboardLayer
            help={helpOpen}
            create={creating}
            allowed={allowed}
            onClose={() => {
              setHelpOpen(false);
              setCreating(null);
            }}
            notify={notify}
          />
        </Suspense>
      )}
      {me.active_tenant && visita && (
        <Suspense fallback={null}>
          <GuidedTour me={me} step={visita.step} />
        </Suspense>
      )}
      <div
        role="status"
        aria-live="polite"
        className={`pointer-events-none fixed inset-x-4 z-[80] flex justify-center ${me.impersonated_by ? "bottom-44 md:bottom-20" : "bottom-20 md:bottom-6"}`}
      >
        {notice && (
          <span
            key={notice}
            className="avviso-entra pointer-events-auto flex items-center gap-2.5 bg-fg px-3.5 py-2.5 text-[13px] font-semibold text-bg shadow-[5px_5px_0_var(--m-devsecops)]"
          >
            <span className="size-2.5 shrink-0 bg-m-devsecops" aria-hidden="true" />
            {notice}
          </span>
        )}
      </div>
    </div>
  );
}

/** Percorsi le cui voci restano attive anche nelle sottopagine. */
const NAV_PREFIX = new Set([
  "/processes",
  "/settings/assessments",
  "/settings/fields",
  "/settings/types",
  "/settings/requirements",
  "/documents",
  "/architecture",
]);

const CLOSED_KEY = "regia.menu.chiuse";

/** «Mostra tutto il menu»: la scelta si ricorda per persona, su questo browser, come le sezioni chiuse. */
function useMenuAll(member: string): [boolean, (v: boolean) => void] {
  const key = `regia.menu.tutto.${member}`;
  const [all, setAll] = useState(() => {
    try {
      return localStorage.getItem(key) === "1";
    } catch {
      return false;
    }
  });
  return [
    all,
    (v) => {
      setAll(v);
      try {
        if (v) localStorage.setItem(key, "1");
        else localStorage.removeItem(key);
      } catch {
        /* la scelta vale fino al prossimo caricamento */
      }
    },
  ];
}

/** Aree aperte o chiuse a mano, per persona. Alla prima lettura si riprendono le sezioni chiuse di prima. */
function readAree(storeKey: string): Record<string, boolean> {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(storeKey) ?? "null");
    if (v && typeof v === "object" && !Array.isArray(v)) {
      return Object.fromEntries(Object.entries(v).filter((e): e is [string, boolean] => typeof e[1] === "boolean"));
    }
    const old: unknown = JSON.parse(localStorage.getItem(CLOSED_KEY) ?? "[]");
    return Array.isArray(old)
      ? Object.fromEntries(old.filter((x): x is string => typeof x === "string").map((k) => [k, false]))
      : {};
  } catch {
    return {};
  }
}

function useAreeMenu(member: string): [Record<string, boolean>, (key: string, open: boolean) => void] {
  const storeKey = `regia.menu.aree.${member}`;
  const [state, setState] = useState(() => ({ storeKey, aree: readAree(storeKey) }));
  // Cambiando organizzazione cambia la persona: si rilegge la sua scelta.
  const aree = state.storeKey === storeKey ? state.aree : readAree(storeKey);
  if (state.storeKey !== storeKey) setState({ storeKey, aree });
  const set = useCallback(
    (key: string, open: boolean) =>
      setState((prev) => {
        const next = { ...(prev.storeKey === storeKey ? prev.aree : readAree(storeKey)), [key]: open };
        try {
          localStorage.setItem(storeKey, JSON.stringify(next));
        } catch {
          // Archivio del browser non disponibile: la scelta vale fino al prossimo caricamento.
        }
        return { storeKey, aree: next };
      }),
    [storeKey],
  );
  return [aree, set];
}

function useMenuIcone(member: string): [boolean, (v: boolean) => void] {
  const storeKey = `regia.menu.icone.${member}`;
  const read = () => {
    try {
      return localStorage.getItem(storeKey) === "1";
    } catch {
      return false;
    }
  };
  const [state, setState] = useState(() => ({ storeKey, on: read() }));
  const on = state.storeKey === storeKey ? state.on : read();
  if (state.storeKey !== storeKey) setState({ storeKey, on });
  return [
    on,
    (v) => {
      setState({ storeKey, on: v });
      try {
        if (v) localStorage.setItem(storeKey, "1");
        else localStorage.removeItem(storeKey);
      } catch {
        /* la scelta vale fino al prossimo caricamento */
      }
    },
  ];
}

/** Schermo da tablet in su (768 px, il «md» di Tailwind). */
function useDesktop() {
  const q = "(min-width: 768px)";
  const [on, setOn] = useState(() => typeof matchMedia === "function" && matchMedia(q).matches);
  useEffect(() => {
    if (typeof matchMedia !== "function") return;
    const m = matchMedia(q);
    const f = () => setOn(m.matches);
    m.addEventListener("change", f);
    return () => m.removeEventListener("change", f);
  }, []);
  return on;
}

/** Freccia della sezione richiudibile: giù se aperta, a destra se chiusa. */
function Chevron({ open }: { open: boolean }) {
  return (
    <svg
      viewBox="0 0 12 12"
      width="12"
      height="12"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="square"
      aria-hidden="true"
      className={`shrink-0 text-muted transition-transform ${open ? "rotate-90" : ""}`}
    >
      <path d="M4.5 2.5 8 6l-3.5 3.5" />
    </svg>
  );
}

/** Freccia doppia del pulsante che riduce o allarga il menu. */
function FrecciaMenu({ verso }: { verso: "sinistra" | "destra" }) {
  return (
    <svg
      viewBox="0 0 16 16"
      width="14"
      height="14"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="square"
      aria-hidden="true"
      className={`shrink-0 ${verso === "destra" ? "rotate-180" : ""}`}
    >
      <path d="M8 3 3 8l5 5M13 3 8 8l5 5" />
    </svg>
  );
}

/**
 * Pannello del menu a sole icone: si apre al passaggio del mouse e quando l'icona prende il fuoco (Tab), si chiude
 * uscendo, con Esc o portando il fuoco altrove. Sta in posizione fissa, così la colonna può scorrere senza tagliarlo.
 */
function Volo({
  className = "",
  trigger,
  children,
}: {
  className?: string;
  trigger: (aperto: boolean, apri: () => void) => ReactNode;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const zitto = useRef(false);
  const [pos, setPos] = useState<{ top?: number; bottom?: number; left: number; maxHeight: number } | null>(null);
  const apri = useCallback(() => {
    const r = ref.current?.getBoundingClientRect();
    if (!r || zitto.current) return;
    const h = window.innerHeight;
    // Il pannello parte dal bordo della colonna, così non copre il contatore sull'icona.
    const left = (ref.current?.closest("nav")?.getBoundingClientRect().right ?? r.right) - 1;
    // Vicino al fondo il pannello si apre verso l'alto.
    setPos(
      h - r.top < 280
        ? { bottom: h - r.bottom, left, maxHeight: r.bottom - 8 }
        : { top: r.top, left, maxHeight: h - r.top - 8 },
    );
  }, []);
  const chiudi = useCallback(() => {
    zitto.current = false;
    setPos(null);
  }, []);
  return (
    <div
      ref={ref}
      className={`relative ${className}`}
      onMouseEnter={apri}
      onMouseLeave={chiudi}
      onFocus={apri}
      onBlur={(e) => {
        const to = e.relatedTarget as HTMLElement | null;
        // La tendina di un selettore sta in un portale: andarci non chiude il pannello.
        if (to && (e.currentTarget.contains(to) || to.closest("[role=listbox]"))) return;
        chiudi();
      }}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || !pos) return;
        e.stopPropagation();
        setPos(null);
        zitto.current = true;
        ref.current?.querySelector<HTMLElement>("a,button")?.focus();
      }}
    >
      {trigger(!!pos, apri)}
      {pos && (
        <div className="volo-pannello" style={{ position: "fixed", ...pos }}>
          {children}
        </div>
      )}
    </div>
  );
}

/** Badge sull'icona di un'area: le voci che chiedono un'azione, se ce ne sono, altrimenti tutte. */
function areaAccounts(items: NavItem[]) {
  const conti = items.filter((it) => it.to && it.count);
  const hot = conti.filter((it) => it.hot);
  const base = hot.length ? hot : conti;
  const n = base.reduce((a, it) => a + (it.count ?? 0), 0);
  const more = base.some((it) => it.more) || n > 99;
  return { conti, hot: hot.length > 0, testo: n ? `${Math.min(n, 99)}${more ? "+" : ""}` : "" };
}

type MenuIconeProps = {
  me: Me;
  tenantName: string;
  sections: NavSection[];
  path: string;
  onPickTenant: (id: string) => void;
  onSearch: () => void;
  onCreate?: () => void;
  onHelp: () => void;
  onAssistant?: () => void;
  assistantOpen: boolean;
  mostraTutto?: { on: boolean; set: (v: boolean) => void };
  onLogout: () => void;
  onNames: () => void;
};

/**
 * Menu a sole icone (dal tablet in su, per scelta della persona). Nessuna funzione sparisce: ogni area è un'icona
 * con il suo nome e le sue voci nel pannello; i contatori restano sull'icona. In fondo, il pulsante che rimette i nomi.
 */
function MenuIcone(p: MenuIconeProps) {
  const t = useT();
  const { me, path } = p;
  const panelTitle = "px-6 pt-1 pb-1.5 text-[12.5px] font-bold";
  // Stessa richiesta delle viste preferite nella barra intera: la stella compare solo se ce n'è almeno una.
  const favs = useQuery({
    queryKey: ["views", "favorites"],
    queryFn: viewsApi.favorites,
    enabled: !!me.active_tenant,
    staleTime: 15_000,
  });
  const icona = "nav-icona";
  return (
    <>
      <Volo
        trigger={(aperto, apri) => (
          <button type="button" className={icona} aria-label={p.tenantName} aria-expanded={aperto} onClick={apri}>
            <Logo />
          </button>
        )}
      >
        <div className="flex flex-col gap-2 p-2">
          {me.tenants.length + (me.other_tenants?.length ?? 0) > 1 ? (
            <OrgSelect me={me} onPick={p.onPickTenant} />
          ) : (
            <span className="text-[15px] font-bold">{p.tenantName}</span>
          )}
          {me.is_platform_admin && (
            <Link to={"/platform/organizations" as never} className="text-[12.5px] text-muted underline hover:text-fg">
              {t("organizations.manage")}
            </Link>
          )}
        </div>
      </Volo>
      <span className="flex h-9 items-center">
        <Bell enabled={!!me.active_tenant} todo />
      </span>
      <button
        type="button"
        className={icona}
        aria-haspopup="dialog"
        aria-keyshortcuts="Meta+K Control+K"
        aria-label={t("shell.searchOrGo")}
        title={`${t("shell.searchOrGo")} ${SHORTCUT}`}
        onClick={p.onSearch}
      >
        <svg
          viewBox="0 0 16 16"
          width="16"
          height="16"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.7"
          aria-hidden="true"
        >
          <circle cx="7" cy="7" r="4.5" />
          <path d="m10.5 10.5 3.5 3.5" strokeLinecap="square" />
        </svg>
      </button>
      {p.onCreate && (
        <button
          type="button"
          className="btn btn-primary size-9 justify-center p-0 text-[18px] leading-none"
          aria-haspopup="dialog"
          aria-keyshortcuts="c"
          aria-label={t("keyboard.create.button")}
          title={`${t("keyboard.create.button")} (C)`}
          onClick={p.onCreate}
        >
          +
        </button>
      )}
      <button
        type="button"
        className={`${icona} font-bold`}
        aria-haspopup="dialog"
        aria-keyshortcuts="?"
        aria-label={t("keyboard.help.open")}
        title={t("keyboard.help.open")}
        onClick={p.onHelp}
      >
        ?
      </button>
      {p.onAssistant && (
        <button
          type="button"
          className={`${icona} font-mono text-[11px] font-bold`}
          aria-haspopup="dialog"
          aria-expanded={p.assistantOpen}
          aria-label={t("ai.panel.open")}
          title={t("ai.panel.open")}
          data-testid="apri-assistente"
          onClick={p.onAssistant}
        >
          AI
        </button>
      )}
      {(favs.data?.items.length ?? 0) > 0 && (
        <Volo
          trigger={(aperto, apri) => (
            <button
              type="button"
              className={`${icona} text-flag`}
              aria-label={t("views.mine")}
              aria-expanded={aperto}
              onClick={apri}
            >
              <span aria-hidden="true">★</span>
            </button>
          )}
        >
          <div className="p-1">
            <FavoriteViews enabled={!!me.active_tenant} />
          </div>
        </Volo>
      )}
      <span className="my-1 h-px w-8 bg-hair" aria-hidden="true" />
      {p.sections.map((sec) => {
        const head = sec.items[0]?.to && sec.items[0].label === sec.label ? sec.items[0] : null;
        const rest = head ? sec.items.slice(1) : sec.items;
        const attiva = sec.items.some((it) => navItemActive(it, path, NAV_PREFIX));
        const c = areaAccounts(sec.items);
        const id = `menu-icona-${sectionKey(sec)}`;
        const descr = c.conti.length > 0 ? `${id}-conti` : undefined;
        const corpo = (
          <>
            <ModuleChip module={sec.module} icon={sec.icon} />
            {c.testo && (
              <span className={`nav-conta tabular ${c.hot ? "urgente" : ""}`} aria-hidden="true">
                {c.testo}
              </span>
            )}
            {descr && (
              <span id={descr} className="sr-only">
                {c.conti
                  .map(
                    (it) => `${it.label} ${it.count}${it.more ? "+" : ""}${it.countLabel ? ` ${it.countLabel}` : ""}`,
                  )
                  .join(", ")}
              </span>
            )}
          </>
        );
        return (
          <Volo
            key={sectionKey(sec)}
            className={`m-${sec.module}`}
            trigger={(aperto, apri) =>
              head ? (
                <Link
                  to={head.to!}
                  aria-label={sec.label}
                  aria-describedby={descr}
                  {...(navItemActive(head, path, NAV_PREFIX) ? { "aria-current": "page" as const } : {})}
                  className={`${icona} ${attiva ? "attiva" : ""}`}
                >
                  {corpo}
                </Link>
              ) : (
                <button
                  type="button"
                  aria-label={sec.label}
                  aria-describedby={descr}
                  aria-expanded={aperto}
                  className={`${icona} ${attiva ? "attiva" : ""}`}
                  onClick={apri}
                >
                  {corpo}
                </button>
              )
            }
          >
            <div className={`m-${sec.module} flex flex-col gap-0.5 py-1`}>
              <span className={panelTitle}>{sec.label}</span>
              {rest.length > 0 && <SectionEntries items={rest} path={path} indent={false} />}
            </div>
          </Volo>
        );
      })}
      <div className="mt-auto flex flex-col items-center gap-1.5 border-t border-hair pt-3">
        <Volo
          trigger={(aperto, apri) => (
            <button
              type="button"
              className={icona}
              aria-label={`${me.display_name}, ${t("shell.menu.account")}`}
              aria-expanded={aperto}
              onClick={apri}
            >
              <Avatar name={me.display_name} className="size-7 text-[11px]" />
            </button>
          )}
        >
          <div className="flex w-[248px] flex-col gap-3 p-3">
            <Link
              to="/profile"
              title={t("shell.profileLink")}
              className="flex min-w-0 flex-col text-fg no-underline hover:text-accent"
            >
              <span className="font-semibold [overflow-wrap:anywhere]">{me.display_name}</span>
              <span className="text-[12px] [overflow-wrap:anywhere] text-muted">{me.email}</span>
            </Link>
            {me.active_tenant && (
              <button
                type="button"
                className="flex items-center gap-2 text-left text-[13px] text-fg underline decoration-hair underline-offset-4 hover:decoration-fg"
                aria-haspopup="dialog"
                data-testid="avvia-visita"
                onClick={() => startVisita()}
              >
                <span
                  className="inline-flex size-5 shrink-0 items-center justify-center rounded-full border border-rule font-mono text-[11px] font-bold"
                  aria-hidden="true"
                >
                  ?
                </span>
                {t("tour.start")}
              </button>
            )}
            <SimulateEntry me={me} />
            <EmergencyMenuLink />
            {p.mostraTutto && (
              <button
                type="button"
                className="self-start text-left text-[12.5px] text-muted underline hover:text-fg"
                data-testid="menu-mostra-tutto"
                onClick={() => p.mostraTutto!.set(!p.mostraTutto!.on)}
              >
                {p.mostraTutto.on ? t("shell.menuHints.onlyMine") : t("shell.menuHints.showAll")}
              </button>
            )}
            <ThemeSwitch />
            <button
              type="button"
              className="self-start text-[12px] text-muted underline hover:text-fg"
              onClick={p.onLogout}
            >
              {t("shell.logout")}
            </button>
            <SourceLink className="text-muted" />
          </div>
        </Volo>
        <button
          type="button"
          className={icona}
          aria-label={t("shell.menu.names")}
          title={t("shell.menu.names")}
          data-testid="menu-mostra-nomi"
          onClick={p.onNames}
        >
          <FrecciaMenu verso="destra" />
        </button>
      </div>
    </>
  );
}

/**
 * «Simula un utente» in fondo al menu (impersonate.ts): solo per chi amministra l'organizzazione. Durante la
 * simulazione non c'è: si cambia persona e si torna se stessi dalla barra in basso.
 */
function SimulateEntry({ me, onOpen }: { me: Me; onOpen?: () => void }) {
  const t = useT();
  if (!canSimulate(me) || me.impersonated_by) return null;
  return (
    <button
      type="button"
      className="flex min-h-11 items-center gap-2 text-left text-[13px] text-fg underline decoration-hair underline-offset-4 hover:decoration-fg md:min-h-0"
      aria-haspopup="dialog"
      data-testid="simula-apri"
      onClick={() => {
        onOpen?.();
        openSimulate();
      }}
    >
      <svg
        viewBox="0 0 20 20"
        className="size-5 shrink-0"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        aria-hidden="true"
      >
        <circle cx="7" cy="7" r="3" />
        <path d="M1.5 17c.5-3 2.7-4.5 5.5-4.5s5 1.5 5.5 4.5" />
        <path d="M13 5.5h5.5m-2-2 2 2-2 2M18.5 11H13m2 2-2-2 2-2" />
      </svg>
      {t("impersonate.open")}
    </button>
  );
}

/** Contatore di una voce di menu (a pillola, pieno se chiede un'azione). */
function Count({ it, nome = false, id }: { it: NavItem; nome?: boolean; id?: string }) {
  return (
    <span id={id} className={`nav-conta tabular ${it.hot ? "urgente" : ""}`}>
      {nome && <span className="sr-only">{it.label} </span>}
      {it.count}
      {it.more ? "+" : ""}
      {it.countLabel ? ` ${it.countLabel}` : ""}
    </span>
  );
}

/** Le voci di una sezione: nella barra intera e nel pannello del menu a sole icone. */
function SectionEntries({ items, path, indent = true }: { items: NavItem[]; path: string; indent?: boolean }) {
  const t = useT();
  const id = useId();
  const pad = indent ? "pl-[30px]" : "pl-6";
  return items.map((it, i) =>
    it.to ? (
      <span className="ux-menu-row" key={it.label}>
        <Link
          to={it.to}
          aria-describedby={it.count ? `${id}-count-${i}` : undefined}
          {...(navItemActive(it, path, NAV_PREFIX) ? { "aria-current": "page" as const } : {})}
          activeOptions={{ exact: true, includeSearch: false }}
          className={`nav-voce flex min-h-11 items-center gap-2 py-1 pr-2 ${pad} text-fg no-underline md:min-h-0 ${navItemActive(it, path, NAV_PREFIX) ? "nav-attiva" : ""}`}
        >
          <span className="flex-1">{it.label}</span>
        </Link>
        {!!it.count && <Count it={it} id={`${id}-count-${i}`} />}
      </span>
    ) : (
      <span key={it.label} className={`flex items-center gap-2 py-1 ${pad} text-muted`} aria-disabled="true">
        <span className="flex-1">{it.label}</span>
        <span className="font-mono text-[10.5px]">{t("shell.soon")}</span>
      </span>
    ),
  );
}

/**
 * Sezione della barra laterale: quadratino del modulo con l'icona, voci con la barretta del colore del
 * modulo quando sono attive, contatori a pillola (pieni se chiedono un'azione). Una sezione con una sola
 * voce dallo stesso nome (Documenti, Architettura, Elenchi, Configurazione) è un collegamento unico.
 * Le sezioni con più voci si chiudono dalla testata; quella della pagina attiva resta sempre aperta.
 * Ad area chiusa i contatori delle voci restano sulla testata, così «Da fare 14» non si perde.
 */
function NavGroup({
  id,
  sec,
  path,
  closed,
  onToggle,
}: {
  id: string;
  sec: NavSection;
  path: string;
  closed: boolean;
  onToggle: () => void;
}) {
  const t = useT();
  // La prima voce con il nome della sezione (DevSecOps, Documenti, Architettura) diventa la testata.
  const head = sec.items[0]?.to && sec.items[0].label === sec.label ? sec.items[0] : null;
  const rest = head ? sec.items.slice(1) : sec.items;
  const isActive = (it: NavItem) => navItemActive(it, path, NAV_PREFIX);
  const current = sec.items.some(isActive);
  const canClose = rest.length > 0 && !current;
  const open = !canClose || !closed;
  const listId = `menu-sezione-${id}`;
  const conti = open ? [] : rest.filter((it) => it.to && it.count);
  // I contatori stanno fuori dal pulsante: il suo nome resta quello dell'area.
  const headAccounts = conti.length > 0 && (
    <span id={`${listId}-conti`} className="flex shrink-0 items-center gap-1" data-testid="menu-conti-area">
      {conti.map((it) => (
        <Count key={it.label} it={it} nome />
      ))}
    </span>
  );
  return (
    <div className={`m-${sec.module} flex flex-col gap-0.5`}>
      {head ? (
        <div className="flex items-center">
          <Link
            to={head.to!}
            {...(isActive(head) ? { "aria-current": "page" as const } : {})}
            activeOptions={{ exact: true, includeSearch: false }}
            className={`nav-voce nav-testa -mx-1 flex min-h-11 flex-1 items-center gap-2 px-1 py-1 text-[12.5px] font-bold text-fg no-underline md:min-h-0 ${isActive(head) ? "nav-attiva" : ""}`}
          >
            <ModuleChip module={sec.module} icon={sec.icon} />
            <span className="flex-1">{sec.label}</span>
          </Link>
          {headAccounts}
          {canClose && (
            <button
              type="button"
              className="flex size-11 shrink-0 items-center justify-center text-muted hover:text-fg md:size-7"
              aria-expanded={open}
              aria-controls={listId}
              aria-label={t("shell.menu.section", { name: sec.label })}
              onClick={onToggle}
            >
              <Chevron open={open} />
            </button>
          )}
        </div>
      ) : canClose ? (
        <button
          type="button"
          className="flex min-h-11 w-full items-center gap-2 pb-1 text-left text-fg md:min-h-0"
          aria-expanded={open}
          aria-controls={listId}
          aria-label={sec.label}
          aria-describedby={headAccounts ? `${listId}-conti` : undefined}
          onClick={onToggle}
        >
          <ModuleChip module={sec.module} icon={sec.icon} />
          <span className="flex-1 text-[12.5px] font-bold">{sec.label}</span>
          {headAccounts}
          <Chevron open={open} />
        </button>
      ) : (
        <div className="flex items-center gap-2 pb-1">
          <ModuleChip module={sec.module} icon={sec.icon} />
          <span className="text-[12.5px] font-bold">{sec.label}</span>
        </div>
      )}
      {rest.length > 0 && (
        <div id={listId} hidden={!open} className="flex flex-col gap-0.5">
          <SectionEntries items={rest} path={path} />
        </div>
      )}
    </div>
  );
}

/** Ingresso della pagina (6 px, 0,25 s) a ogni cambio di percorso, senza rimontare la pagina. */
function PageEnter({ path, children }: { path: string; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el?.animate || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    el.animate(
      [
        { opacity: 0, transform: "translateY(6px)" },
        { opacity: 1, transform: "none" },
      ],
      { duration: 250, easing: "cubic-bezier(.2,.7,.2,1)" },
    );
  }, [path]);
  return (
    <div ref={ref} className="flex min-w-0 flex-1 flex-col">
      {children}
    </div>
  );
}

/** Pagine con azioni dedicate sul telefono. */
const MOBILE_CREATE_EXCLUDED = ["/crisis", "/e", "/settings", "/delivery/board", "/portal"];

export const MODULE_NAMES: Record<ModuleKey, Key> = {
  demand: "shell.module.demand",
  projects: "shell.module.projects",
  work: "shell.module.work",
  timesheet: "shell.module.timesheet",
  knowledge: "shell.module.knowledge",
  devsecops: "shell.module.devsecops",
  grc: "shell.module.grc",
  architecture: "shell.module.architecture",
  continuity: "continuity.module.name",
  discovery: "discovery.name",
  testing: "testing.module.name",
};

/** Pagina di un modulo spento per l'organizzazione: dice perché e dove si riaccende. */
function ModuleOff({ module, me }: { module: ModuleKey; me: Me }) {
  const t = useT();
  useEffect(() => {
    document.title = `${t("shell.moduleOff.title")} · Regia`;
  }, [t]);
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canSwitch = perms.includes("*") || perms.includes("tenant.admin");
  return (
    <div>
      <PageHeader path="moduli" title={t("shell.moduleOff.title")} />
      {/* l'indirizzo è di un dato di un'altra organizzazione della persona: lo dice e offre di andarci. */}
      <OtherOrganization me={me} />
      <div className="flex max-w-[60ch] flex-col gap-3 px-4 pb-8 md:px-7">
        <p className="m-0">{t("shell.moduleOff.text", { name: t(MODULE_NAMES[module]) })}</p>
        {canSwitch ? (
          <div className="flex gap-2">
            <Link to="/settings/modules" className="btn btn-primary no-underline">
              {t("shell.moduleOff.goTo")}
            </Link>
          </div>
        ) : (
          <p className="m-0 text-muted">{t("shell.moduleOff.askAdmin")}</p>
        )}
      </div>
    </div>
  );
}

const EXTRA_TITLES: [string, Key][] = [
  ["/privacy", "shell.nav.privacy"],
  ["/ranking", "shell.menu.portfolio"],
  ["/finance", "budget.finance.title"],
  ["/budget", "portfolio.tab.areas"],
  ["/platform/organizations", "organizations.title"],
  ["/process-map", "map.title"],
  ["/settings/who-approves", "owners.chiApprova.title"],
  ["/settings/involve", "settings.coinvolgi.title"],
  ["/settings/automations", "settings.automazioni.titolo"],
  ["/access-emergency", "access.emergency.title"],
];

/**
 * Pagina del menu che corrisponde meglio al percorso (la più specifica), per il titolo della scheda.
 * Usa tutte le pagine (navPages), anche quelle che nel menu stanno dentro un indice o una scheda.
 */
function pageTitleFor(path: string, pages: NavItem[]): string | null {
  let best: NavItem | null = null;
  for (const it of pages) {
    if (!it.to) continue;
    if (path === it.to || path.startsWith(it.to + "/")) {
      if (!best || it.to.length > best.to!.length) best = it;
    }
  }
  // Pagine senza voce di menu propria (o con voce di un gruppo più ampio, come «Configurazione»): il loro nome.
  const own = EXTRA_TITLES.filter(([p]) => path === p || path.startsWith(p + "/")).sort(
    (x, y) => y[0].length - x[0].length,
  )[0];
  if (own) return tr(own[1]);
  if (best) return best.label;
  if (path.startsWith("/notifications")) return tr("todo.nav.activity");
  // Le vecchie code, ora dentro «Da fare», conservano il loro titolo.
  if (path === "/approvals") return tr("shell.nav.approvals");
  if (path === "/assessments") return tr("shell.nav.reviews");
  if (path === "/requirements") return tr("shell.nav.verify");
  if (path.startsWith("/profile")) return tr("shell.portal.profile");
  return null;
}

export function ThemeSwitch() {
  const t = useT();
  const [theme, setTheme] = useState<Theme>(getTheme());
  const opts: { v: Theme; label: string }[] = [
    { v: "light", label: t("shell.theme.light") },
    { v: "dark", label: t("shell.theme.dark") },
    { v: "system", label: t("shell.theme.system") },
  ];
  return (
    <div role="radiogroup" aria-label={t("shell.theme.label")} className="flex border border-hair text-[12px]">
      {opts.map((o) => (
        <button
          key={o.v}
          role="radio"
          aria-checked={theme === o.v}
          className={`flex-1 py-1 max-md:min-h-10 ${theme === o.v ? "bg-fg text-bg" : "text-muted hover:text-fg"}`}
          onClick={() => {
            applyTheme(o.v);
            setTheme(o.v);
          }}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/**
 * Intestazione di pagina, su una riga: icona del modulo, titolo, percorso, una nota breve (i contatori) e le azioni a
 * destra. `aiuto` è la spiegazione della pagina: sta dietro il «?» accanto al titolo, chiusa di partenza.
 */
export function PageHeader({
  path,
  title,
  actions,
  nota,
  aiuto,
  under,
}: {
  path: string;
  title: string;
  actions?: ReactNode;
  nota?: ReactNode;
  aiuto?: ReactNode;
  /** Il percorso dell'area che ospita la pagina, quando dipende dai moduli accesi. */
  under?: string;
}) {
  // Il modulo viene dal percorso della pagina: dà l'icona accanto al titolo.
  const here = useRouterState({ select: (s) => s.location.pathname });
  const pathname = under ?? here;
  const module = uiModuleOfPath(pathname);
  const explain = useExplain(`pagina.${path}.${title}`, aiuto, title);
  return (
    <header className={`ux-header m-${module} flex flex-col gap-1 px-4 py-4 md:px-7 md:pt-5`}>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <ModuleChip module={module} icon={uiIconOfPath(pathname)} size="sm" />
        <h1 className="m-0 text-[23px] leading-[1.15] font-bold tracking-[-0.015em]">{title}</h1>
        {explain.bottone}
        <span className="ux-path self-center text-[12px] font-medium text-muted max-sm:hidden">{path}</span>
        {nota && <div className="min-w-0 pt-0.5 max-sm:order-last max-sm:basis-full">{nota}</div>}
        {actions && <div className="ml-auto flex min-w-0 flex-wrap gap-2">{actions}</div>}
      </div>
      {explain.testo}
    </header>
  );
}

/**
 * Campanello. Nel guscio interno (`todo`) conta solo ciò che chiede un'azione e porta a «Da fare»; gli avvisi
 * informativi stanno in «Attività». Nel portale dei richiedenti, che non ha «Da fare», conta le notifiche non
 * lette e porta all'elenco.
 */
function Bell({ enabled, todo = false }: { enabled: boolean; todo?: boolean }) {
  const t = useT();
  // Si aggiorna con il flusso SSE (live.ts invalida tutte le query); l'intervallo è una riserva.
  const count = useQuery({
    queryKey: ["notifications", "count"],
    queryFn: collab.unread,
    enabled: enabled && !todo,
    refetchInterval: 120_000,
  });
  const todoCount = useTodoCounter(enabled && todo);
  const n = todo ? (todoCount.data?.total ?? 0) : (count.data?.unread ?? 0);
  const loaded = todo ? !!todoCount.data : !!count.data;
  useEffect(() => {
    if (loaded) setAppBadge(n);
  }, [loaded, n]);
  const big = todo ? (todoCount.data?.more ?? false) || n >= 100 : n >= 100;
  const label = todo
    ? n
      ? t("todo.bellTodo", { n: big ? t("shell.moreThan99") : n })
      : todoCount.data
        ? t("todo.bellNone")
        : t("todo.nav.todo") // finché il numero non è arrivato non si dice «niente in attesa»
    : n
      ? t("shell.notificationsUnread", { n: big ? t("shell.moreThan99") : n })
      : t("shell.notifications");
  return (
    <Link
      to={todo ? "/todo" : "/notifications"}
      aria-label={label}
      title={label}
      className="relative flex size-11 items-center justify-center text-fg no-underline hover:text-accent md:size-8"
      activeProps={{ className: "!text-accent" }}
    >
      <svg
        viewBox="0 0 24 24"
        width="18"
        height="18"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="square"
        aria-hidden="true"
      >
        <path d="M6 9a6 6 0 0 1 12 0c0 5 2 6.5 2 6.5H4S6 14 6 9Z" />
        <path d="M10 19a2 2 0 0 0 4 0" />
      </svg>
      {n > 0 && (
        <span className="absolute -top-0.5 -right-1 min-w-[18px] bg-accent px-1 text-center font-mono text-[10.5px] leading-[16px] text-accent-fg tabular">
          {n >= 99 && big ? "99+" : n}
        </span>
      )}
    </Link>
  );
}

// ---------------------------------------------------------------------
// Guscio del portale (piano, passo 14): per i membri «requester» niente menu interni,
// solo il portale, le notifiche e il profilo. I link agli elementi (dalle notifiche)
// portano alla richiesta nel portale.

const PORTAL_PATHS = ["/portal", "/notifications", "/profile"];

/** Il selettore dell'organizzazione: lo stesso nella barra laterale e nella testata del portale. Il nome lungo sta su una riga con i puntini. */
function OrgSelect({ me, onPick, className = "" }: { me: Me; onPick: (tenantId: string) => void; className?: string }) {
  const t = useT();
  // nelle altre organizzazioni, quante cose aspettano la persona, anche «niente da fare» (se il server non lo sa, solo il nome).
  // Si chiedono quando ci si avvicina al selettore o lo si apre con la tastiera o il tocco, non a ogni pagina.
  const [wanted, setWanted] = useState(false);
  const altrove = useTodoElsewhere(me, wanted);
  return (
    <span
      className="contents"
      onPointerEnter={() => setWanted(true)}
      onPointerDown={() => setWanted(true)}
      onFocusCapture={() => setWanted(true)}
    >
      <Select
        aria-label={t("shell.organization")}
        ellipsis
        className={`min-w-0 flex-1 border-0 bg-transparent text-[15px] font-bold text-fg max-md:min-h-11 ${className}`}
        value={me.active_tenant?.tenant_id ?? ""}
        onChange={(e) => onPick(e.target.value)}
      >
        {me.tenants.map((o) => (
          <option key={o.tenant_id} value={o.tenant_id} disabled={!!o.status && o.status !== "active"}>
            {o.status && o.status !== "active"
              ? tr("organizations.suspendedBetween", { name: o.name })
              : o.tenant_id !== me.active_tenant?.tenant_id && altrove.has(o.tenant_id)
                ? tr("organizations.conDaFare", { name: o.name, count: altrove.get(o.tenant_id)! })
                : o.name}
          </option>
        ))}
        {/* Superamministratore: le organizzazioni di cui non fa parte; ci entra d'ufficio come amministratore. */}
        {!!me.other_tenants?.length && (
          <optgroup label={t("organizations.altre")}>
            {me.other_tenants.map((o) => (
              <option key={o.tenant_id} value={o.tenant_id}>
                {o.name}
              </option>
            ))}
          </optgroup>
        )}
      </Select>
    </span>
  );
}

function PortalShell({ me, children }: { me: Me; children: ReactNode }) {
  const t = useT();
  const tn = useTypeNames();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const path = useRouterState({ select: (s) => s.location.pathname });
  useLiveUpdates(me.active_tenant?.tenant_id);
  useBrowserAlerts(me);
  const allowed = PORTAL_PATHS.some((p) => path === p || path.startsWith(p + "/"));
  useEffect(() => {
    if (allowed) return;
    const m = /^\/(?:e|richieste)\/([A-Za-z][A-Za-z0-9_]*-\d+)/.exec(path);
    // I documenti del piano (link dal cancello e dalle notifiche) si scrivono dal portale, se se ne è autori.
    const doc = /^\/documents\/([A-Za-z][A-Za-z0-9_]*-\d+)$/.exec(path);
    if (doc) navigate({ to: "/portal/documents/$key", params: { key: doc[1].toUpperCase() }, replace: true });
    else if (m) navigate({ to: "/portal/requests/$key", params: { key: m[1].toUpperCase() }, replace: true });
    else navigate({ to: "/portal", replace: true });
  }, [allowed, path, navigate]);
  const tenantName = me.tenants.find((t) => t.tenant_id === me.active_tenant?.tenant_id)?.name ?? "Regia";
  // chi è in più organizzazioni sceglie per quale chiede. Dopo il cambio si torna all'inizio del portale
  // (o dell'applicazione, se nell'altra organizzazione è una persona interna), mai a un indirizzo dell'altra.
  const several = me.tenants.length + (me.other_tenants?.length ?? 0) > 1;
  const switchTenant = useMutation({
    mutationFn: api.switchTenant,
    onSuccess: (m) => {
      qc.setQueryData(["me"], m);
      qc.resetQueries({ predicate: (q) => !(q.queryKey.length === 1 && q.queryKey[0] === "me") });
      navigate({ to: (m.active_tenant?.member_type === "requester" ? "/portal" : "/") as never });
    },
  });
  const logout = useMutation({
    mutationFn: signOut,
    onSuccess: () => {
      qc.clear();
      window.location.assign("/");
    },
  });
  const initials = me.display_name
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0])
    .join("")
    .toUpperCase();
  return (
    <div className="flex min-h-screen flex-col">
      <div className="sticky top-0 z-40 bg-bg">
        <header className="flex items-center gap-3 border-b border-hair bg-bg px-4 py-2 md:px-7">
          {several ? (
            <>
              <Link
                to="/portal"
                className="flex shrink-0 items-center text-fg no-underline max-md:size-9 max-md:justify-center"
                aria-label={t("shell.portal.name")}
              >
                <Logo />
              </Link>
              <OrgSelect me={me} className="sm:max-w-[340px]" onPick={(id) => switchTenant.mutate(id)} />
            </>
          ) : (
            <Link to="/portal" className="flex min-w-0 items-center gap-2.5 text-fg no-underline">
              <Logo />
              <span className="truncate text-[15px] font-bold" title={tenantName}>
                {tenantName}
              </span>
              <span className="hidden font-mono text-[11.5px] text-muted sm:inline">{t("shell.portal.name")}</span>
            </Link>
          )}
          <span className="ml-auto flex shrink-0 items-center gap-1.5">
            {/* Nella home del portale il catalogo ha già «Inizia» per ogni voce: il pulsante della testata sarebbe un doppione. */}
            {path.replace(/\/+$/, "") !== "/portal" && (
              <Link to="/portal/new" className="btn btn-primary hidden py-1 no-underline sm:inline-flex">
                {tn.create("business_request", t("shell.portal.requestFallback"))}
              </Link>
            )}
            <Bell enabled={!!me.active_tenant} />
            <Link
              to="/profile"
              title={t("shell.portal.profile")}
              className="flex size-8 items-center justify-center no-underline"
            >
              <span className="sr-only">{t("shell.portal.profileOf")}</span>
              <span className="flex size-7 items-center justify-center rounded-full bg-accent text-[11px] font-semibold text-accent-fg">
                {initials}
              </span>
            </Link>
            <button className="touch-44 text-[12px] text-muted underline hover:text-fg" onClick={() => logout.mutate()}>
              {t("shell.logout")}
            </button>
          </span>
        </header>
        {allowed && me.active_tenant && (
          <ScopePicker
            member={me.active_tenant.member_id}
            path={path}
            bar="border-b border-hair px-3 py-1 md:px-7 print:hidden"
          />
        )}
      </div>
      <main className="flex min-w-0 flex-1 flex-col">
        {allowed && me.active_tenant ? <Fragment key={me.active_tenant.tenant_id}>{children}</Fragment> : null}
      </main>
      <footer className="flex flex-wrap items-center gap-3 border-t border-hair px-4 py-3 md:px-7">
        <span className="w-48">
          <ThemeSwitch />
        </span>
        <span className="text-[12px] text-muted">{me.email}</span>
        <SourceLink className="ml-auto text-muted" />
      </footer>
    </div>
  );
}
