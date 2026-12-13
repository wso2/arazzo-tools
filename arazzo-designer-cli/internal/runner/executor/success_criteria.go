// success_criteria.go replicates the Python arazzo-runner's SuccessCriteriaChecker class.
package executor

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"

	"github.com/wso2/arazzo-designer-cli/internal/evaluator"
	"github.com/wso2/arazzo-designer-cli/internal/models"
)

// SuccessCriteriaChecker checks if API responses meet success criteria.
type SuccessCriteriaChecker struct {
	SourceDescriptions map[string]interface{}
}

// NewSuccessCriteriaChecker creates a new SuccessCriteriaChecker.
func NewSuccessCriteriaChecker(sourceDescs map[string]interface{}) *SuccessCriteriaChecker {
	return &SuccessCriteriaChecker{SourceDescriptions: sourceDescs}
}

// CheckSuccessCriteria checks if the response meets the success criteria defined in the step.
func (sc *SuccessCriteriaChecker) CheckSuccessCriteria(step map[string]interface{}, response map[string]interface{}, state *models.ExecutionState) bool {
	criteriaRaw := toSlice(step["successCriteria"])

	if len(criteriaRaw) == 0 {
		// Default: 2xx status code
		statusCode, ok := toIntValue(response["status_code"])
		if !ok {
			return false
		}
		return statusCode >= 200 && statusCode < 300
	}

	// Build context for evaluating expressions. "message" backs $message.* for AsyncAPI receive steps
	// (nil for HTTP steps, which never reference it); everything else backs the HTTP $response roots.
	context := map[string]interface{}{
		"statusCode": response["status_code"],
		"response":   response,
		"headers":    response["headers"],
		"body":       response["body"],
		"message":    response["message"],
	}

	for _, criterionRaw := range criteriaRaw {
		criterion := toMap(criterionRaw)
		if criterion == nil {
			continue
		}

		condition, _ := criterion["condition"].(string)
		var criterionType string
		switch t := criterion["type"].(type) {
		case string:
			criterionType = t
		case map[string]interface{}:
			// ExpressionTypeObject: extract the embedded "type" field (e.g., "jsonpath", "xpath", "jsonpointer")
			if embedded, ok := t["type"].(string); ok {
				criterionType = embedded
			}
		}
		if criterionType == "" {
			criterionType = "simple"
		}

		log.Printf("Evaluating criterion: %s (type: %s)", condition, criterionType)

		// Handle context expression — resolve to raw interface{} for jsonpath,
		// or map[string]interface{} for regex/simple.
		criterionContext := context
		var criterionContextRaw interface{} = context
		ctxExpr, hasContext := criterion["context"].(string)
		hasContext = hasContext && ctxExpr != ""
		if hasContext {
			ctxVal := evaluator.EvaluateExpression(ctxExpr, state, sc.SourceDescriptions, context)
			criterionContextRaw = ctxVal
			if m, ok := ctxVal.(map[string]interface{}); ok {
				criterionContext = m
			}
		}

		switch criterionType {
		case "simple":
			result := evaluator.EvaluateSimpleCondition(condition, state, sc.SourceDescriptions, context)
			if !result {
				log.Printf("Simple criterion failed: %s", condition)
				return false
			}

		case "regex":
			if condition == "" {
				return false
			}
			// The pattern is matched against the value the criterion's `context` expression
			// selects (Criterion Object, Regex Conditions); a context that resolves to
			// nothing fails the criterion. Without a context expression the response body
			// is matched, which is what earlier versions of the runner did.
			var subject string
			switch {
			case hasContext:
				if criterionContextRaw == nil {
					log.Printf("Regex criterion context %q resolved to nothing: %s", ctxExpr, condition)
					return false
				}
				subject = criterionSubjectText(criterionContextRaw)
			default:
				subject = criterionSubjectText(criterionContext["body"])
			}
			re, err := regexp.Compile(condition)
			if err != nil {
				log.Printf("Invalid regex pattern: %s", condition)
				return false
			}
			if !re.MatchString(subject) {
				log.Printf("Regex criterion failed: %s", condition)
				return false
			}

		case "jsonpath":
			if criterionContextRaw == nil {
				log.Printf("JSONPath criterion has nil context")
				return false
			}
			if !evaluator.EvaluateJSONPathCriterion(criterionContextRaw, condition) {
				log.Printf("JSONPath criterion failed: %s", condition)
				return false
			}

		default:
			log.Printf("Unsupported criterion type: %s", criterionType)
			return false
		}
	}

	// All criteria passed
	return true
}

// criterionSubjectText renders a criterion's context value as the text a regex is matched
// against: a string as itself, and anything structured as JSON so a pattern can target the
// document the step returned instead of Go's rendering of a map.
func criterionSubjectText(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprintf("%v", v)
}
