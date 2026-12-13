package executor

import (
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/models"
)

func checkCriteria(step map[string]interface{}, response map[string]interface{}) bool {
	return NewSuccessCriteriaChecker(map[string]interface{}{}).
		CheckSuccessCriteria(step, response, &models.ExecutionState{Inputs: map[string]interface{}{}})
}

// A regex criterion is matched against the value its `context` expression selects
// (Criterion Object, Regex Conditions). Each case below carries a body that gives the
// opposite answer when the context is ignored, so a checker that matches the whole
// response instead fails the case rather than passing it by accident.
func TestRegexCriterionMatchesTheContextValue(t *testing.T) {
	body := map[string]interface{}{"status": "ok", "count": float64(42)}

	cases := []struct {
		name      string
		criterion map[string]interface{}
		response  map[string]interface{}
		want      bool
	}{
		{
			name:      "status code selected from the response",
			criterion: map[string]interface{}{"type": "regex", "context": "$statusCode", "condition": `^2\d{2}$`},
			response:  map[string]interface{}{"status_code": 200, "body": `{"status":"failed"}`},
			want:      true,
		},
		{
			name:      "field selected from a JSON body",
			criterion: map[string]interface{}{"type": "regex", "context": "$response.body.status", "condition": `^ok$`},
			response:  map[string]interface{}{"status_code": 200, "body": body},
			want:      true,
		},
		{
			name:      "a pattern that only matches elsewhere in the body does not pass",
			criterion: map[string]interface{}{"type": "regex", "context": "$response.body.status", "condition": `ok`},
			response: map[string]interface{}{"status_code": 200, "body": map[string]interface{}{
				"status": "failed", "note": "ok",
			}},
			want: false,
		},
		{
			name:      "number selected from the body",
			criterion: map[string]interface{}{"type": "regex", "context": "$response.body.count", "condition": `^42$`},
			response:  map[string]interface{}{"status_code": 200, "body": body},
			want:      true,
		},
		{
			name:      "a context that resolves to nothing fails the criterion",
			criterion: map[string]interface{}{"type": "regex", "context": "$response.body.missing", "condition": `.*`},
			response:  map[string]interface{}{"status_code": 200, "body": body},
			want:      false,
		},
		{
			name:      "a body selected as a whole is matched as JSON",
			criterion: map[string]interface{}{"type": "regex", "context": "$response.body", "condition": `"status":"ok"`},
			response:  map[string]interface{}{"status_code": 200, "body": body},
			want:      true,
		},
		{
			name:      "no context still matches the body",
			criterion: map[string]interface{}{"type": "regex", "condition": `hello`},
			response:  map[string]interface{}{"status_code": 200, "body": "hello there"},
			want:      true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			step := map[string]interface{}{"successCriteria": []interface{}{tc.criterion}}
			if got := checkCriteria(step, tc.response); got != tc.want {
				t.Fatalf("criterion %v against %v: got pass=%v, want pass=%v", tc.criterion, tc.response, got, tc.want)
			}
		})
	}
}
