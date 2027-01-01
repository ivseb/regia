import { useEffect, useState } from "react";

/** Le scadenze cambiano a mezzanotte locale, anche se la scheda resta aperta durante un cambio di ora legale. */
export function useLocalDay() {
  const [day, setDay] = useState(() => new Date());
  useEffect(() => {
    const next = new Date(day);
    next.setHours(24, 0, 0, 0);
    const timer = window.setTimeout(() => setDay(new Date()), next.getTime() - Date.now());
    return () => window.clearTimeout(timer);
  }, [day]);
  return day;
}
