package executor

import (
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/models"
)

// brandResponse is a Toolshop-style brand response. The name and the slug differ only in case and
// spacing, so a check that reads the wrong one shows up.
func brandResponse() map[string]interface{} {
	return map[string]interface{}{
		"status_code": 200,
		"headers":     map[string]interface{}{"Content-Type": "application/json"},
		"body": map[string]interface{}{
			"id":   "01M98KR1EKRYNJJH80XN4FF8ZX",
			"name": "ForgeFlex Tools",
			"slug": "forgeflex-tools",
		},
	}
}

func regexStep(criterion map[string]interface{}) map[string]interface{} {
	criterion["type"] = "regex"
	return map[string]interface{}{
		"stepId":          "openBrand",
		"successCriteria": []interface{}{criterion},
	}
}

// A regex criterion is matched against the value its context resolves to (spec §5.8.11.4.2), not
// against the whole response.
func TestCheckSuccessCriteria_RegexMatchesContextValue(t *testing.T) {
	sc := NewSuccessCriteriaChecker(nil)
	cases := []struct {
		name      string
		criterion map[string]interface{}
		want      bool
	}{
		// The slug is lower-case letters and dashes from start to end.
		{"anchored pattern on a text value",
			map[string]interface{}{"context": "$response.body#/slug", "condition": "^[a-z-]+$"}, true},
		// "Tools" is in the name but not in the slug, so a check on the slug must fail.
		{"text found elsewhere in the response does not count",
			map[string]interface{}{"context": "$response.body#/slug", "condition": "Tools"}, false},
		// The spec's own example: the context is a number.
		{"status code context",
			map[string]interface{}{"context": "$statusCode", "condition": "^200$"}, true},
		{"status code that does not match",
			map[string]interface{}{"context": "$statusCode", "condition": "^404$"}, false},
		// A context that resolves to nothing fails the check (spec §5.8.11.4.2).
		{"context that resolves to nothing",
			map[string]interface{}{"context": "$response.body#/missing", "condition": ".*"}, false},
		// An object context still matches against its text, as before.
		{"object context",
			map[string]interface{}{"context": "$response.body", "condition": "(?i).*forgeflex.*"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := sc.CheckSuccessCriteria(regexStep(c.criterion), brandResponse(), &models.ExecutionState{})
			if got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

// Without a context, a regex criterion keeps its old behaviour and matches a text body.
func TestCheckSuccessCriteria_RegexWithoutContextUsesTextBody(t *testing.T) {
	sc := NewSuccessCriteriaChecker(nil)
	response := map[string]interface{}{
		"status_code": 200,
		"headers":     map[string]interface{}{},
		"body":        "logged in user session:12345",
	}
	if !sc.CheckSuccessCriteria(regexStep(map[string]interface{}{"condition": "(?i).*logged in.*"}), response, &models.ExecutionState{}) {
		t.Error("a regex with no context should match a text body")
	}
	if sc.CheckSuccessCriteria(regexStep(map[string]interface{}{"condition": "^nothing like this$"}), response, &models.ExecutionState{}) {
		t.Error("a regex with no context should fail when the text body does not match")
	}
}
