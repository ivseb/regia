import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import type { Me } from "./api";
import { oidcQuery } from "./api/authApi";
import { ApiError } from "./http";
import { ErrorNote } from "./components/ErrorNote";
import { applyTheme, followThemeColor, getTheme } from "./theme";
import { applyAppearance, storedAppearance } from "./appearance";
import { initLanguage, loadApplicationLanguage, tr } from "./i18n/core";
import { setAppBadge, watchInstall } from "./lib/installApp";
import { queryClient, sessionQuery } from "./session";
import "./styles.css";

applyTheme(getTheme());
void applyAppearance(storedAppearance());
followThemeColor();
watchInstall();
const language = initLanguage();
const root = createRoot(document.getElementById("root")!);

function render(content: ReactNode) {
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>{content}</QueryClientProvider>
    </StrictMode>,
  );
}

function failed(error: unknown) {
  render(
    <div className="p-8">
      <ErrorNote error={error} />
    </div>,
  );
}

async function application(me?: Me) {
  const [{ App }] = await Promise.all([import("./app"), loadApplicationLanguage(me?.language?.effective)]);
  render(<App />);
}

async function start() {
  // Inviti, password e la pagina di errore OAuth restano navigabili anche senza sessione.
  const { pathname, search } = window.location;
  const params = new URLSearchParams(search);
  if (/^\/(invite|password)\//.test(pathname) || (pathname === "/authorize" && !params.has("request"))) {
    return application();
  }

  let me: Me;
  try {
    me = await queryClient.fetchQuery(sessionQuery);
  } catch (error) {
    if (!(error instanceof ApiError && error.status === 401)) {
      await language;
      return failed(error);
    }
    // Uscita o sessione scaduta: sull'icona non resta il numero di chi era dentro.
    setAppBadge(0);
    // Configurazione e codice viaggiano in parallelo. Il primo render ha già il modulo
    // corretto (solo SSO, misto o password), senza un fallback Suspense intermedio.
    const [{ Login, safeNext }] = await Promise.all([
      import("./pages/auth/Login"),
      language,
      queryClient.prefetchQuery(oidcQuery),
    ]);
    render(
      <Login
        onLogin={(user) => {
          if (window.location.pathname === "/login") {
            const next = safeNext(params.get("next") ?? params.get("redirect"));
            window.history.replaceState(null, "", next ?? "/");
          }
          render(
            <p role="status" className="p-8">
              {tr("common.loading")}
            </p>,
          );
          void application(user).catch(failed);
        }}
      />,
    );
    return;
  }
  await application(me);
}

void start().catch(failed);
