package platform

import "testing"

func TestValidStreamLanguages(t *testing.T) {
	for _, ok := range [][]string{nil, {}, {"fr"}, {"fr", "en", "zh"}} {
		if !ValidStreamLanguages(ok) {
			t.Errorf("%v should be valid", ok)
		}
	}
	for _, bad := range [][]string{{""}, {"FR"}, {"xx"}, {"fr", "fr"}, {"fr", "en", "de", "es"}} {
		if ValidStreamLanguages(bad) {
			t.Errorf("%v should be refused", bad)
		}
	}
}
