// Che cosa si può fare con gli avvisi del sistema su questo browser, e come chiamarlo nell'elenco dei dispositivi.

/** off: da attivare; on: attivi; denied: li blocca il browser; ios: prima va installata; none: qui non si può. */
export type AlertState = "off" | "on" | "denied" | "ios" | "none";

export function alertState(d: {
  supported: boolean;
  permission: string;
  chosen: boolean;
  userAgent: string;
  touchPoints: number;
}): AlertState {
  if (!d.supported) {
    const apple = /iPhone|iPad|iPod/.test(d.userAgent) || (d.userAgent.includes("Macintosh") && d.touchPoints > 1);
    return apple ? "ios" : "none";
  }
  if (d.permission === "denied") return "denied";
  return d.permission === "granted" && d.chosen ? "on" : "off";
}

/** Browser e sistema in parole, per riconoscere un dispositivo nell'elenco. */
export function deviceNames(userAgent: string): { browser: string; system: string } {
  const first = (names: [RegExp, string][]) => names.find(([r]) => r.test(userAgent))?.[1] ?? "";
  return {
    browser: first([
      [/Edg/, "Edge"],
      [/OPR/, "Opera"],
      [/Firefox|FxiOS/, "Firefox"],
      [/Chrome|CriOS/, "Chrome"],
      [/Safari/, "Safari"],
    ]),
    system: first([
      [/iPhone/, "iPhone"],
      [/iPad/, "iPad"],
      [/Android/, "Android"],
      [/Windows/, "Windows"],
      [/Macintosh/, "Mac"],
      [/CrOS/, "ChromeOS"],
      [/Linux/, "Linux"],
    ]),
  };
}
