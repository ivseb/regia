package clip_test

import (
	"fmt"

	"regia/internal/platform/clip"
)

// I tagli contano i caratteri e non i byte: una lettera accentata non si spezza mai.
func ExampleEllipsis() {
	fmt.Println(clip.Ellipsis("Attività già conclusa", 9))
	fmt.Println(clip.Ellipsis("Breve", 9))
	// Output:
	// Attività …
	// Breve
}
