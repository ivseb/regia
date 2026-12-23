import { useT } from "../../i18n/react";

/** Il consenso si dà una volta per persona e per bozza: poi si parla senza altre conferme. */
export function TalkConsent({ local, on, set }: { local: boolean; on: boolean; set: (on: boolean) => void }) {
  const t = useT();
  return (
    <label className="flex items-start gap-2 text-[13px] text-muted">
      <input
        type="checkbox"
        className="mt-1 shrink-0"
        data-testid="talk-consent"
        checked={on}
        onChange={(e) => set(e.target.checked)}
      />
      {t(local ? "ideaGuide.talk.consentLocal" : "ideaGuide.talk.consent")}
    </label>
  );
}
