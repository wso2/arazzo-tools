// success_criteria.go replicates the Python arazzo-runner's SuccessCriteriaChecker class.
package executor

import (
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

		// Handle context expression — ctxVal is what it resolves to; jsonpath falls back to the
		// whole step context when it resolves to nothing.
		var criterionContextRaw interface{} = context
		ctxExpr, _ := criterion["context"].(string)
		var ctxVal interface{}
		if ctxExpr != "" {
			ctxVal = evaluator.EvaluateExpression(ctxExpr, state, sc.SourceDescriptions, context)
			if ctxVal != nil {
				criterionContextRaw = ctxVal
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
			// The pattern is matched against the value the context resolves to (spec §5.8.11.4.2),
			// e.g. just the slug or just the status code, never the whole response.
			var subject interface{}
			if ctxExpr != "" {
				if ctxVal == nil {
					// The spec says a null or undefined context fails the check.
					log.Printf("Regex criterion context %s evaluated to nil", ctxExpr)
					return false
				}
				subject = ctxVal
			} else if s, ok := context["body"].(string); ok {
				// No context (the spec requires one): match a text body, as before.
				subject = s
			} else {
				subject = context
			}
			ctxStr := fmt.Sprintf("%v", subject)
			re, err := regexp.Compile(condition)
			if err != nil {
				log.Printf("Invalid regex pattern: %s", condition)
				return false
			}
			if !re.MatchString(ctxStr) {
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
