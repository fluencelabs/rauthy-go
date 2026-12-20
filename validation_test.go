package rauthy_test

import (
	"encoding/json"
	"fmt"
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

type policyCase struct {
	name   string
	mutate func(*rauthy.PasswordPolicy)
	// want is the whole error message; empty means the policy is valid.
	want string
}

// optionalFieldEdges checks every optional field at both edges of its bounds,
// just inside and just outside. The bounds are literals transcribed from the
// #[validate(range(...))] attributes of PasswordPolicyRequest in Rauthy's
// src/api_types/src/generic.rs (v0.37.2), not the exported constants, so a
// constant that drifts from Rauthy fails here.
func optionalFieldEdges() []policyCase {
	fields := []struct {
		name   string
		set    func(*rauthy.PasswordPolicy, *int32)
		lo, hi int32
	}{
		{"include_lower_case", func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeLowerCase = v }, 1, 32},
		{"include_upper_case", func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeUpperCase = v }, 1, 32},
		{"include_digits", func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeDigits = v }, 1, 32},
		{"include_special", func(p *rauthy.PasswordPolicy, v *int32) { p.IncludeSpecial = v }, 1, 32},
		{"valid_days", func(p *rauthy.PasswordPolicy, v *int32) { p.ValidDays = v }, 1, 3650},
		{"not_recently_used", func(p *rauthy.PasswordPolicy, v *int32) { p.NotRecentlyUsed = v }, 1, 10},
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
				c.want = fmt.Sprintf("%s %d is outside %d..%d", f.name, e.value, f.lo, f.hi)
			}
			cases = append(cases, c)
		}
	}
	return cases
}

// requiredFieldCases checks length_min, length_max and the two cross checks.
// Its bounds are literals for the same reason as optionalFieldEdges.
func requiredFieldCases() []policyCase {
	n := func(v int32) *int32 { return &v }
	return []policyCase{
		{name: "nil optional fields", mutate: func(*rauthy.PasswordPolicy) {}},
		{name: "length lower edges", mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 8 }},
		{name: "length upper edges", mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 128, 128 }},
		{
			name:   "length_min below",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin = 7 },
			want:   "length_min 7 is outside 8..128",
		},
		{
			name:   "length_max above",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMax = 129 },
			want:   "length_max 129 is outside 8..128",
		},
		{
			name:   "length_min above",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin = 129 },
			want:   "length_min 129 is outside 8..128",
		},
		{
			name:   "length_max below",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 7 },
			want:   "length_max 7 is outside 8..128",
		},
		{
			name:   "length_min equals length_max",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 16, 16 },
		},
		{
			name:   "length_min one over length_max",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 17, 16 },
			want:   "length_min 17 is greater than length_max 16",
		},
		{name: "include sum equals length_max", mutate: func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(4)
		}},
		{name: "include sum one over length_max", mutate: func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 16
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(4), n(4), n(4), n(5)
		}, want: "include_* counts sum to 17, greater than length_max 16"},
		{name: "include sum skips nil fields", mutate: func(p *rauthy.PasswordPolicy) {
			p.LengthMin, p.LengthMax = 8, 8
			p.IncludeDigits, p.IncludeSpecial = n(4), n(4)
		}},
		{name: "all optional at lower edges", mutate: func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(1), n(1), n(1), n(1)
			p.ValidDays, p.NotRecentlyUsed = n(1), n(1)
		}},
		{name: "all optional at upper edges", mutate: func(p *rauthy.PasswordPolicy) {
			p.IncludeLowerCase, p.IncludeUpperCase, p.IncludeDigits, p.IncludeSpecial = n(32), n(32), n(32), n(32)
			p.ValidDays, p.NotRecentlyUsed = n(3650), n(10)
		}},
	}
}

// firstFailureCases fail two checks at once: the error reports the first
// failed check only, in the order Validate runs them. The first group fails
// each adjacent pair of that order (length_min range, length_max range, the
// length cross check, the optional ranges in field order, the include sum),
// so swapping or moving any one check fails a case.
func firstFailureCases() []policyCase {
	return []policyCase{
		{
			name:   "length_min range before length_max range",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 7, 129 },
			want:   "length_min 7 is outside 8..128",
		},
		{
			name:   "length_max range before length cross check",
			mutate: func(p *rauthy.PasswordPolicy) { p.LengthMin, p.LengthMax = 8, 7 },
			want:   "length_max 7 is outside 8..128",
		},
		{
			name: "length cross check before include_lower_case range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.LengthMin, p.LengthMax = 17, 16
				p.IncludeLowerCase = new(int32(0))
			},
			want: "length_min 17 is greater than length_max 16",
		},
		{
			name: "include_lower_case range before include_upper_case range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.IncludeLowerCase, p.IncludeUpperCase = new(int32(0)), new(int32(0))
			},
			want: "include_lower_case 0 is outside 1..32",
		},
		{
			name: "include_upper_case range before include_digits range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.IncludeUpperCase, p.IncludeDigits = new(int32(0)), new(int32(0))
			},
			want: "include_upper_case 0 is outside 1..32",
		},
		{
			name: "include_digits range before include_special range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.IncludeDigits, p.IncludeSpecial = new(int32(0)), new(int32(0))
			},
			want: "include_digits 0 is outside 1..32",
		},
		{
			name: "include_special range before valid_days range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.IncludeSpecial, p.ValidDays = new(int32(0)), new(int32(0))
			},
			want: "include_special 0 is outside 1..32",
		},
		{
			name: "valid_days range before not_recently_used range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.ValidDays, p.NotRecentlyUsed = new(int32(0)), new(int32(0))
			},
			want: "valid_days 0 is outside 1..3650",
		},
		{
			name: "not_recently_used range before include sum",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.LengthMin, p.LengthMax = 8, 16
				p.IncludeLowerCase, p.IncludeDigits = new(int32(16)), new(int32(1))
				p.NotRecentlyUsed = new(int32(11))
			},
			want: "not_recently_used 11 is outside 1..10",
		},
		// Pairs that are not adjacent.
		{
			name: "length_min range before valid_days range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.LengthMin = 7
				p.ValidDays = new(int32(0))
			},
			want: "length_min 7 is outside 8..128",
		},
		{
			name: "length cross check before not_recently_used range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.LengthMin, p.LengthMax = 17, 16
				p.NotRecentlyUsed = new(int32(11))
			},
			want: "length_min 17 is greater than length_max 16",
		},
		{
			name: "include_lower_case range before valid_days range",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.IncludeLowerCase, p.ValidDays = new(int32(0)), new(int32(0))
			},
			want: "include_lower_case 0 is outside 1..32",
		},
		{
			name: "include_digits range before include sum",
			mutate: func(p *rauthy.PasswordPolicy) {
				p.LengthMin, p.LengthMax = 8, 16
				p.IncludeLowerCase, p.IncludeDigits = new(int32(4)), new(int32(33))
			},
			want: "include_digits 33 is outside 1..32",
		},
	}
}

func TestPasswordPolicyValidate(t *testing.T) {
	t.Parallel()
	valid := func() rauthy.PasswordPolicy {
		return rauthy.PasswordPolicy{LengthMin: 14, LengthMax: 128}
	}
	cases := requiredFieldCases()
	cases = append(cases, optionalFieldEdges()...)
	cases = append(cases, firstFailureCases()...)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := valid()
			tc.mutate(&p)
			checkPolicyError(t, p, tc)
		})
	}
}

func checkPolicyError(t *testing.T, p rauthy.PasswordPolicy, tc policyCase) {
	t.Helper()
	err := p.Validate()
	if tc.want == "" {
		if err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", p, err)
		}
		return
	}
	if err == nil {
		t.Fatalf("Validate(%+v) = nil, want %q", p, tc.want)
	}
	if err.Error() != tc.want {
		t.Errorf("Validate(%+v) = %q, want %q", p, err, tc.want)
	}
}
