package gate

import "testing"

func TestChangeOfRequestDoesNotCallTheRequestAChange(t *testing.T) {
	if got := changeOfRequest("DEM-19", "DEM-19", "Il change collegato", "Il change %s"); got != "Il change collegato" {
		t.Errorf("change senza numero proprio: %q", got)
	}
	if got := changeOfRequest("CHG-81", "DEM-19", "Il change collegato", "Il change %s"); got != "Il change CHG-81" {
		t.Errorf("change con numero: %q", got)
	}
}
