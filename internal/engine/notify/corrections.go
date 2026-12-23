package notify

import "regia/internal/platform/i18n"

// KindCorrection: un dato già bloccato dalla fase è stato corretto. Lo riceve chi aveva approvato
// l'elemento, perché ha deciso su un valore che ora è diverso, e chi ne subisce gli effetti.
const KindCorrection = "correction"

// CorrectionNotice sono i dati dell'avviso: i nomi dei dati corretti e il motivo.
type CorrectionNotice struct {
	Fields string `json:"fields"`
	Reason string `json:"reason"`
}

func init() {
	Kinds = append(Kinds, KindCorrection)
	i18n.Register(map[string]i18n.Msg{
		"notify.correction": {It: "{actor} ha corretto un dato già bloccato di {key} — {fields}: «{reason}»",
			En: "{actor} corrected data already locked on {key} — {fields}: “{reason}”"},
	})
}
