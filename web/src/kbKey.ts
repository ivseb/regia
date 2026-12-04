// Chiave proposta per un nuovo spazio dei documenti (simulazione Voltaria, F80): le iniziali delle parole e le cifre
// che contano, almeno tre caratteri quando il nome lo permette. «Progetti 2026» dava «P2»: ora «PRO26».

/** Chiave proposta dal nome (al massimo 10 caratteri, maiuscole e cifre). */
export function proposeSpaceKey(name: string): string {
  const words = name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toUpperCase()
    .split(/[^A-Z0-9]+/)
    .filter(Boolean);
  const text = words.filter((w) => /[A-Z]/.test(w));
  const nums = words.filter((w) => !/[A-Z]/.test(w));
  // Le cifre: un anno si accorcia alle ultime due, i numeri brevi restano interi.
  const digits = nums.map((n) => (n.length === 4 ? n.slice(2) : n.slice(0, 3))).join("");
  let letters = text.length > 1 ? text.map((w) => w[0]).join("") : (text[0] ?? "").slice(0, 3);
  if (text.length > 1 && letters.length + digits.length < 3) {
    // Poche lettere: si allunga con quelle seguenti della prima parola.
    letters += text[0].slice(1, 1 + 3 - letters.length - digits.length);
  }
  const key = (letters + digits).slice(0, 10);
  return /^[0-9]/.test(key) ? "S" + key : key;
}
