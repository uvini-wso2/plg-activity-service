package validation

import "testing"

func TestExcludeEarly(t *testing.T) {
	cases := []struct {
		name     string
		ec       EmailClassification
		excluded bool
		tag      string
	}{
		{"disposable", EmailClassification{Domain: "temp.io", Category: CategoryDisposable}, true, TagDisposableDomain},
		{"wso2 beats corporate", EmailClassification{Domain: "wso2.com", Category: CategoryCorporate}, true, TagWSO2Domain},
		{"provider testing counts as disposable", EmailClassification{Domain: "gmail.com", Category: CategoryProviderTesting}, true, TagDisposableDomain},
		{"invalid counts as disposable", EmailClassification{Domain: "bad", Category: CategoryInvalid}, true, TagDisposableDomain},
		{"corporate is not excluded", EmailClassification{Domain: "acme.com", Category: CategoryCorporate}, false, ""},
		{"personal is not excluded", EmailClassification{Domain: "gmail.com", Category: CategoryPersonal}, false, ""},
		{"unknown is not excluded", EmailClassification{Domain: "odd.io", Category: CategoryUnknown}, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, excluded := ExcludeEarly(c.ec)
			if excluded != c.excluded {
				t.Fatalf("excluded = %v, want %v", excluded, c.excluded)
			}
			if excluded && (r.Outcome != OutcomeExcluded || len(r.Tags) != 1 || r.Tags[0] != c.tag) {
				t.Errorf("got %+v, want Excluded with tag %q", r, c.tag)
			}
		})
	}
}

func TestNormalizeCategory(t *testing.T) {
	cases := map[string]string{
		"corporate": CategoryCorporate, "Personal": CategoryPersonal,
		"disposable": CategoryDisposable, "provider_testing": CategoryDisposable, "invalid": CategoryDisposable,
		"unknown": CategoryUnknown, "": CategoryUnknown, "something_new": CategoryUnknown,
	}
	for in, want := range cases {
		if got := NormalizeCategory(in); got != want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", in, got, want)
		}
	}
}
