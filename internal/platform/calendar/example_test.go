package calendar_test

import (
	"fmt"

	"regia/internal/platform/calendar"
)

// Con il calendario predefinito i sabati, le domeniche e le festività nazionali non contano:
// tre giorni lavorativi dopo martedì 22 aprile 2025 saltano il 25 aprile e il fine settimana.
func ExampleAddWorkdays() {
	start, _ := calendar.Parse("2025-04-22")
	end := calendar.AddWorkdays(start, 3)
	fmt.Println(end.Format("2006-01-02 Mon"))
	fmt.Println(calendar.Workdays(start, end))
	// Output:
	// 2025-04-28 Mon
	// 4
}
