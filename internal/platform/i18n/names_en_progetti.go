package i18n

// Nomi di sistema della terza ondata di correzioni di usabilità sui progetti (permesso di
// pianificazione, G20): in un file a parte, così chi lavora su altri moduli non tocca le stesse
// righe di names_en.go.
func init() {
	for it, en := range map[string]string{
		"Pianificare tutti i progetti": "Plan all projects",
		"Modifica il piano di ogni progetto (fasi, work package, milestone, fornitori) e accetta o respinge SAL e deliverable come il PMO. Senza, si pianificano solo i progetti in cui si è PM o PMO.": "Edits the plan of every project (phases, work packages, milestones, suppliers) and accepts or rejects progress claims and deliverables like the PMO. Without it, people plan only the projects where they are PM or PMO.",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
