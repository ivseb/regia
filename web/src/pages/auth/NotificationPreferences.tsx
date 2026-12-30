import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { collab, type NotificationPrefs } from "../../api";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { lookup, tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { DeviceAlerts, useDeviceAlerts } from "./DeviceAlerts";
import {
  KIND_LABELS,
  NOTIFICATIONS_ID,
  canChoose,
  groupState,
  groupedKinds,
  withChannel,
  type Channel,
  type KindGroup,
  type KindLabel,
} from "./notificationKinds";

type Pref = NotificationPrefs["kinds"][number];

/** Nome e spiegazione di un tipo di avviso; i tipi senza voce in KIND_LABELS (audit) dal catalogo. */
function kindText(kind: string, part: "label" | "hint"): string {
  const known = (KIND_LABELS as Record<string, KindLabel | undefined>)[kind];
  if (known) return tr(known[part]);
  return lookup(`notifications.messages.kind.${kind}.${part}`) ?? (part === "label" ? kind : "");
}

function Check({
  label,
  state,
  disabled,
  onChange,
}: {
  label: string;
  state: "all" | "some" | "none";
  disabled?: boolean;
  onChange: (value: boolean) => void;
}) {
  const box = useRef<HTMLInputElement>(null);
  // «In parte» non ha un attributo HTML: si imposta solo dal codice.
  useEffect(() => {
    if (box.current) box.current.indeterminate = state === "some";
  }, [state]);
  return (
    <label className="inline-flex items-center justify-center max-md:size-11">
      <input
        ref={box}
        type="checkbox"
        className="size-4 accent-[var(--accent)] max-md:size-5"
        aria-label={label}
        checked={state === "all"}
        disabled={disabled}
        onChange={() => onChange(state !== "all")}
      />
    </label>
  );
}

function GroupRows({
  group,
  kinds,
  text,
  emailAvailable,
  devices,
  onSet,
}: {
  group: KindGroup;
  text: string;
  kinds: Pref[];
  emailAvailable: boolean;
  devices: boolean;
  onSet: (kinds: Pref[], channel: Channel, value: boolean) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const title = t(`profile.notify.${group}.title`);
  const cells = (label: string, targets: Pref[]) => (
    <>
      <td className="text-center align-top py-2.5">
        {targets.every((k) => k.mandatory) ? (
          <span className="text-[12px] font-semibold text-muted">{t("settings.avvisi.notif.always")}</span>
        ) : (
          <Check
            label={t("profile.notify.ariaInApp", { label })}
            state={groupState(targets, "in_app")}
            onChange={(v) => onSet(targets, "in_app", v)}
          />
        )}
      </td>
      {devices && (
        <td className="text-center align-top py-2.5">
          <Check
            label={t("profile.notify.ariaDevice", { label })}
            state={groupState(targets, "push")}
            disabled={!canChoose(targets, "push")}
            onChange={(v) => onSet(targets, "push", v)}
          />
        </td>
      )}
      {emailAvailable && (
        <td className="text-center align-top py-2.5">
          <Check
            label={t("profile.notify.ariaEmail", { label })}
            state={groupState(targets, "email")}
            onChange={(v) => onSet(targets, "email", v)}
          />
        </td>
      )}
    </>
  );
  return (
    <tbody data-testid={`notify-${group}`}>
      <tr className="border-b border-hair">
        <td className="py-2.5 pr-3">
          <span className="block font-semibold">{title}</span>
          <span className="block text-[12.5px] text-muted">{text}</span>
          <button
            type="button"
            className="touch-44 text-[12.5px] text-accent underline md:min-h-0"
            aria-expanded={open}
            aria-label={`${title}: ${open ? t("profile.notify.hide") : t("profile.notify.show", { count: kinds.length })}`}
            onClick={() => setOpen(!open)}
          >
            {open ? t("profile.notify.hide") : t("profile.notify.show", { count: kinds.length })}
          </button>
        </td>
        {cells(title, kinds)}
      </tr>
      {open &&
        kinds.map((k) => (
          <tr key={k.kind} className="border-b border-hair">
            <td className="py-2 pr-3 pl-5">
              <span className="block font-medium">{kindText(k.kind, "label")}</span>
              <span className="block text-[12px] text-muted">{kindText(k.kind, "hint")}</span>
              {k.mandatory && (
                <span className="block text-[12px] text-muted" data-testid="preferenze-obbligatorio">
                  {t("settings.avvisi.notif.mandatory")}
                </span>
              )}
            </td>
            {cells(kindText(k.kind, "label"), [k])}
          </tr>
        ))}
    </tbody>
  );
}

/** Profilo, sezione «Notifiche»: tre gruppi da accendere o spegnere, con il singolo tipo a richiesta. */
export function NotificationPreferences() {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data;
  const alerts = useDeviceAlerts();
  const section = useRef<HTMLElement>(null);
  const prefs = useQuery({ queryKey: ["notification-prefs"], queryFn: collab.prefs });
  const save = useMutation({
    mutationFn: (kinds: NotificationPrefs["kinds"]) => collab.setPrefs(kinds),
    onSuccess: (p) => qc.setQueryData(["notification-prefs"], p),
  });
  const ready = !!prefs.data;
  // La sezione arriva dopo la pagina: il collegamento da Attività non la troverebbe al primo disegno.
  useEffect(() => {
    if (ready && window.location.hash === `#${NOTIFICATIONS_ID}`) section.current?.scrollIntoView({ block: "start" });
  }, [ready]);
  if (!prefs.data) return <ErrorNote error={prefs.error} />;
  const all = save.isPending && save.variables ? save.variables : prefs.data.kinds;
  const portal = me?.active_tenant?.member_type === "requester";
  const email = prefs.data.email_available;
  // Senza un dispositivo che li riceve la colonna sarebbe una scelta senza effetto.
  const devices = alerts.state === "on" || alerts.list.length > 0;
  return (
    <section
      ref={section}
      id={NOTIFICATIONS_ID}
      className="flex scroll-mt-32 flex-col gap-2"
      data-testid="profile-notifications"
    >
      <SectionTitle>{t("profile.notify.title")}</SectionTitle>
      <p className="m-0 max-w-[640px] text-muted">
        {t(portal ? "profile.notify.portal.text" : "profile.notify.text")}
        {!email && ` ${t("profile.notify.noEmail")}`}
      </p>
      <DeviceAlerts alerts={alerts} />
      <table className="w-full border-collapse">
        <thead>
          <tr className="label h-8 text-left">
            <th scope="col" className="border-b border-rule pr-3">
              {t("profile.notify.event")}
            </th>
            <th scope="col" className="w-20 border-b border-rule text-center">
              {t("profile.notify.inApp")}
            </th>
            {devices && (
              <th scope="col" className="w-20 border-b border-rule text-center">
                {t("profile.notify.device")}
              </th>
            )}
            {email && (
              <th scope="col" className="w-16 border-b border-rule text-center">
                {t("profile.notify.email")}
              </th>
            )}
          </tr>
        </thead>
        {groupedKinds(all, (m) => moduleOn(me, m), portal).map((g) => (
          <GroupRows
            key={g.group}
            group={g.group}
            kinds={g.kinds}
            text={t(
              portal && g.group !== "work" ? `profile.notify.portal.${g.group}` : `profile.notify.${g.group}.text`,
            )}
            emailAvailable={email}
            devices={devices}
            onSet={(kinds, channel, value) => save.mutate(withChannel(all, kinds, channel, value))}
          />
        ))}
      </table>
      <ErrorNote error={save.error} />
    </section>
  );
}
