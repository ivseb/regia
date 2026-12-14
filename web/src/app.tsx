import { RouterProvider } from "@tanstack/react-router";
import { router } from "./router";
import { useLang } from "./i18n/react";
import { installaScorrimentoSchede } from "./schedeScorrimento";

installaScorrimentoSchede();

/** Rimonta anche i componenti che formattano date e numeri nel render. */
export function App() {
  const lang = useLang();
  return <RouterProvider key={lang} router={router} />;
}
