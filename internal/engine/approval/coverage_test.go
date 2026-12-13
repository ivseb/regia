package approval

import "testing"

func TestIndependent(t *testing.T) {
	for _, c := range []struct {
		slots [][]string
		ok    bool
	}{
		{nil, true},
		{[][]string{{}}, false},
		{[][]string{{"u", "v"}, {"u"}}, true},
		{[][]string{{"u", "u"}, {"u"}}, false},
		{[][]string{{"u", "v"}, {"v", "u"}, {"u", "v"}}, false},
		{[][]string{{"u", "v"}, {"v", "w"}, {"u"}}, true},
	} {
		if independent(c.slots) != c.ok {
			t.Errorf("firme %v: atteso %t", c.slots, c.ok)
		}
	}
}
