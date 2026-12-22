package evidence

import (
	"regexp"
)

// Controlli interni: elementi "control" dello spazio GRC con il loro processo (pacchetto
// control_standard), un responsabile, la frequenza di verifica, il tipo, l'automazione e
// l'efficacia valutata dalla compliance. Un controllo copre requisiti di più normative
// (control_requirements) e vale ovunque, salvo decisioni o regole di applicabilità.

// CollectorRe è la forma ammessa per la chiave di un raccoglitore di evidenze automatiche.
var CollectorRe = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,62}$`)
