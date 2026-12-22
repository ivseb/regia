package config

import (
	"regia/internal/modules/risk/providers"
)

// MatrixSaved è il payload del registro al salvataggio di una matrice; Before è il «prima» completo,
// da cui si ripristina.
type MatrixSaved struct {
	Key        string  `json:"key"`
	Likelihood int     `json:"likelihood"`
	Impact     int     `json:"impact"`
	Bands      int     `json:"bands"`
	Appetite   *int    `json:"appetite"`
	Before     *Matrix `json:"before,omitempty"`
}

// SettingsUpdated è il payload del registro alla modifica delle impostazioni; Before è il «prima» completo.
type SettingsUpdated struct {
	Columns            int                 `json:"columns"`
	ContractNoticeDays int                 `json:"contract_notice_days"`
	ReviewNoticeDays   int                 `json:"review_notice_days"`
	Before             *providers.Settings `json:"before"`
}
