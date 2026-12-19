package notify

import "regia/internal/platform/i18n"

// Eventi dell'accesso d'emergenza (internal/modules/emergency), sul tipo «access»:
//   - emergency_access: {member} ha chiesto l'accesso d'emergenza su {target} per {hours} ore, da riesaminare.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.access.emergency_access": {
			It: "{member} ha chiesto l'accesso d'emergenza su {target} per {hours} ore: poi va riesaminato",
			En: "{member} requested emergency access to {target} for {hours} hours: it must be reviewed afterwards"},
	})
}
