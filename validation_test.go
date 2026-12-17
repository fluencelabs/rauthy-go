package rauthy_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	rauthy "github.com/fluencelabs/rauthy-go"
)

type constraintCase struct {
	ID        string `json:"id"`
	Value     string `json:"value"`
	Validator string `json:"validator"`
	Expected  bool   `json:"expected"`
	Responses map[string]struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	} `json:"responses"`
}

func TestClientConstraintUnion(t *testing.T) {
	t.Parallel()
	runConstraintCases(t, map[string]func(string) bool{
		"ClientName":  rauthy.ClientNamePattern().MatchString,
		"Contact":     rauthy.ContactPattern().MatchString,
		"URI":         rauthy.URIPattern().MatchString,
		"Group":       rauthy.GroupPattern().MatchString,
		"Scope":       rauthy.ScopePattern().MatchString,
		"Origin":      rauthy.OriginPattern().MatchString,
		"GrantTypes":  func(value string) bool { return slices.Contains(rauthy.GrantTypes(), value) },
		"SigningAlgs": func(value string) bool { return slices.Contains(rauthy.SigningAlgs(), value) },
	})
}

func runConstraintCases(t *testing.T, validators map[string]func(string) bool) {
	t.Helper()
	raw, err := os.ReadFile("testdata/constraints-live.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []constraintCase
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		validate, ok := validators[tc.Validator]
		if !ok {
			continue
		}
		t.Run(tc.ID, func(t *testing.T) {
			t.Parallel()
			accepted := acceptedByEitherVersion(t, tc)
			if accepted != tc.Expected {
				t.Fatalf("live union = %v, expected %v", accepted, tc.Expected)
			}
			if got := validate(tc.Value); got != tc.Expected {
				t.Errorf("%s(%q) = %v, want %v from live union", tc.Validator, tc.Value, got, tc.Expected)
			}
		})
	}
}

func acceptedByEitherVersion(t *testing.T, tc constraintCase) bool {
	t.Helper()
	accepted := false
	for _, version := range []string{"0.36.2", "0.37.2"} {
		response, present := tc.Responses[version]
		if !present {
			t.Fatalf("missing live response for %s", version)
		}
		success := response.Status >= 200 && response.Status < 300
		if !success && response.Status != 400 && response.Status != 422 {
			t.Fatalf("unexpected live status %d: %s", response.Status, response.Body)
		}
		accepted = accepted || success
	}
	return accepted
}

func TestPasswordPolicyValidate(t *testing.T) {
	t.Parallel()
	n := func(v int32) *int32 { return &v }
	valid := func() rauthy.PasswordPolicy {
		return rauthy.PasswordPolicy{LengthMin: 14, LengthMax: 128}
	}
	cases := []struct {
		name   string
		mutate func(*rauthy.PasswordPolicy)
		ok     bool
	}{
		{"nil optional fields", func(*rauthy.PasswordPolicy) {}, true},
		{"length lower edges", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 8 }, true},
		{"length_min below", func(p *rauthy.PasswordPolicy) { p.LengthMin = 7 }, false},
		{"length_max above", func(p *rauthy.PasswordPolicy) { p.LengthMax = 129 }, false},
		{"length_min above", func(p *rauthy.PasswordPolicy) { p.LengthMin = 129 }, false},
		{"length_max below", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 7 }, false},
		{"length_min equals length_max", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 16, 16 }, true},
		{"length_min one over length_max", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 17, 16 }, false},
		{"include sum equals length_max", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(4)
		}, true},
		{"include sum one over length_max", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(5)
		}, false},
		{"include sum skips nil fields", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 8
			p.IncludeDigits, p.IncludeSpecial = n(4), n(4)
		}, true},
		{"all optional at lower edges", func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(1), n(1), n(1), n(1)
			p.ValidDays, p.NotRecentlyUsed = n(1), n(1)
		}, true},
		{"all optional at upper edges", func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(32), n(32), n(32), n(32)
			p.ValidDays, p.NotRecentlyUsed = n(3650), n(10)
		}, true},
		{"include_lower_case zero", func(p *rauthy.PasswordPolicy) { p.IncludeLowerCase = n(0) }, false},
		{"include_upper_case above", func(p *rauthy.PasswordPolicy) { p.IncludeUpperCase = n(33) }, false},
		{"include_digits zero", func(p *rauthy.PasswordPolicy) { p.IncludeDigits = n(0) }, false},
		{"include_special above", func(p *rauthy.PasswordPolicy) { p.IncludeSpecial = n(33) }, false},
		{"valid_days zero", func(p *rauthy.PasswordPolicy) { p.ValidDays = n(0) }, false},
		{"valid_days above", func(p *rauthy.PasswordPolicy) { p.ValidDays = n(3651) }, false},
		{"not_recently_used zero", func(p *rauthy.PasswordPolicy) { p.NotRecentlyUsed = n(0) }, false},
		{"not_recently_used above", func(p *rauthy.PasswordPolicy) { p.NotRecentlyUsed = n(11) }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := valid()
			tc.mutate(&p)
			if err := p.Validate(); (err == nil) != tc.ok {
				t.Errorf("Validate(%+v) = %v, want ok=%v", p, err, tc.ok)
			}
		})
	}
}
