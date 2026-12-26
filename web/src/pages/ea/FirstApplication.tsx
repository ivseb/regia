// Lo stato vuoto delle pagine che vivono di applicazioni: a che cosa servono, da dove si comincia, e il pulsante solo a
// chi può farlo.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { firstStep } from "../../lib/firstApplication";
import { useMe } from "../../shell";

export function FirstApplication({ why }: { why: string }) {
  const t = useT();
  const me = useMe().data;
  if (!me) return null;
  const step = firstStep(me);
  return (
    <div className="flex max-w-3xl flex-col items-start gap-3" data-testid="first-application" data-step={step}>
      <p className="m-0">
        {why} {t(`ea.first.${step}`)}
      </p>
      {step === "register" && (
        <Link to="/architecture" search={{ tab: "applications" }} className="btn btn-primary no-underline">
          {t("ea.first.registerGo")}
        </Link>
      )}
      {step === "enable" && (
        <Link to="/settings/modules" className="btn btn-primary no-underline">
          {t("ea.first.enableGo")}
        </Link>
      )}
    </div>
  );
}
