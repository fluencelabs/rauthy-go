package rauthy_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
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

type policyCase struct {
	name   string
	mutate func(*rauthy.PasswordPolicy)
	// fields are the names the error must contain; nil means the policy is valid.
	fields []string
}

// optionalFieldEdges checks every optional field at both edges of its bounds,
// just inside and just outside.
func optionalFieldEdges() []policyCase {
	fields := []struct {
		name   string
		set    func(*rauthy.PasswordPolicy, *int32)
		lo, hi int32
	}{
		{
			"include_lower_case",
			func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeLowerCase = v },
			rauthy.PasswordIncludeMin, rauthy.PasswordIncludeMax,
		},
		{
			"include_upper_case",
			func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeUpperCase = v },
			rauthy.PasswordIncludeMin, rauthy.PasswordIncludeMax,
		},
		{
			"include_digits",
			func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeDigits = v },
			rauthy.PasswordIncludeMin, rauthy.PasswordIncludeMax,
		},
		{
			"include_special",
			func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeSpecial = v },
			rauthy.PasswordIncludeMin, rauthy.PasswordIncludeMax,
		},
		{
			"valid_days",
			func(p *rauthy.PasswordPolicy, v *int32) { p.ValidDays = v },
			rauthy.PasswordValidDaysMin, rauthy.PasswordValidDaysMax,
		},
		{
			"not_recently_used",
			func(p *rauthy.PasswordPolicy, v *int32) { p.NotRecentlyUsed = v },
			rauthy.PasswordNotRecentlyUsedMin, rauthy.PasswordNotRecentlyUsedMax,
		},
	}
	var cases []policyCase
	for _, f := range fields {
		for _, e := range []struct {
			label string
			value int32
			ok    bool
		}{
			{"below min", f.lo - 1, false},
			{"at min", f.lo, true},
			{"at max", f.hi, true},
			{"above max", f.hi + 1, false},
		} {
			c := policyCase{
				name:   fmt.Sprintf("%s %s", f.name, e.label),
				mutate: func(p *rauthy.PasswordPolicy) { f.set(p, new(e.value)) },
			}
			if !e.ok {
				c.fields = []string{f.name}
			}
			cases = append(cases, c)
		}
	}
	return cases
}

func TestPasswordPolicyValidate(t *testing.T) {
	t.Parallel()
	n := func(v int32) *int32 { return &v }
	valid := func() rauthy.PasswordPolicy {
		return rauthy.PasswordPolicy{LengthMin: 14, LengthMax: 128}
	}
	cases := []policyCase{
		{"nil optional fields", func(*rauthy.PasswordPolicy) {}, nil},
		{"length lower edges", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 8 }, nil},
		{"length upper edges", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 128, 128 }, nil},
		{"length_min below", func(p *rauthy.PasswordPolicy) { p.LengthMin = 7 }, []string{"length_min"}},
		{"length_max above", func(p *rauthy.PasswordPolicy) { p.LengthMax = 129 }, []string{"length_max"}},
		{"length_min above", func(p *rauthy.PasswordPolicy) { p.LengthMin = 129 }, []string{"length_min"}},
		{
			"length_max below",
			func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 7 },
			[]string{"length_max"},
		},
		{"length_min equals length_max", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 16, 16 }, nil},
		{"length_min one over length_max", func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 17, 16 },
			[]string{"length_min", "length_max"}},
		{"include sum equals length_max", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(4)
		}, nil},
		{"include sum one over length_max", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(5)
		}, []string{"include_*", "length_max"}},
		{"include sum skips nil fields", func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 8
			p.IncludeDigits, p.IncludeSpecial = n(4), n(4)
		}, nil},
		{"all optional at lower edges", func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(1), n(1), n(1), n(1)
			p.ValidDays, p.NotRecentlyUsed = n(1), n(1)
		}, nil},
		{"all optional at upper edges", func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(32), n(32), n(32), n(32)
			p.ValidDays, p.NotRecentlyUsed = n(3650), n(10)
		}, nil},
	}
	cases = append(cases, optionalFieldEdges()...)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := valid()
			tc.mutate(&p)
			err := p.Validate()
			if tc.fields == nil {
				if err != nil {
					t.Errorf("Validate(%+v) = %v, want nil", p, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate(%+v) = nil, want an error naming %v", p, tc.fields)
			}
			for _, f := range tc.fields {
				if !strings.Contains(err.Error(), f) {
					t.Errorf("Validate(%+v) = %q, want it to name %s", p, err, f)
				}
			}
		})
	}
}
