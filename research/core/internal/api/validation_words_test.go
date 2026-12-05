package api

import "testing"

// Operator, 15 Oct 2026: several sections read "The AI's answer was missing
// fields Mandate needs". The cause now names what was wrong. The texts
// are the shapes pydantic writes, as stored on runs.
func TestValidationCauseNamesTheProblem(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"ValidationError: 1 validation error for ScoutVerdict\ncategory\n  Input should be 'defi', 'infra', 'consumer', 'ai', 'rwa', 'meme' or 'other' [type=literal_error, input_value='gaming', input_type=str]\n    For further information visit https://errors.pydantic.dev/2.14/v/literal_error",
			`The AI's answer used "gaming" for category, a word we do not use`},
		{"ValidationError: 1 validation error for ScoutVerdict\nconfidence\n  Field required [type=missing, input_value={'priority': 3}, input_type=dict]",
			"The AI's answer left out confidence"},
		{"ValidationError: 4 validation errors for Report\nscenarios.0.assumption\n  Field required [type=missing, input_value={'name': 'bear'}, input_type=dict]\n    For further information visit https://errors.pydantic.dev/2.14/v/missing\nscenarios.1.assumption\n  Field required [type=missing, input_value={'name': 'base'}, input_type=dict]",
			"The final review's answer left out assumption (in scenarios #1), and 3 more problems"},
		{"ValidationError: 2 validation errors for Report\nsubject\n  Input should be a valid string [type=string_type, input_value={'url': 'https://example.com'}, input_type=dict]",
			"The final review's answer gave subject in a form we cannot read, and 1 more problem"},
		// nothing to name: the general sentence stays
		{"ValidationError: 4 validation errors for Report", "The final review's answer was missing fields the report needs"},
		{"ValidationError: something odd", "The AI's answer was missing fields we need"},
	}
	for _, c := range cases {
		if got, _, _, _ := plainError(c.raw); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.raw[:40], got, c.want)
		}
	}
}
