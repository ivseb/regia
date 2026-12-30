import { api } from "../api";
import { stopAlerts } from "./browserAlerts";

/** Esce da Regia e spegne gli avvisi su questo dispositivo, senza che un intoppo lì impedisca di uscire. */
export async function signOut() {
  await stopAlerts().catch(() => undefined);
  return api.logout();
}
