package runner

import (
	"strings"
	"testing"

	"github.com/wso2/arazzo-designer-cli/internal/failure"
	"github.com/wso2/arazzo-designer-cli/internal/models"
	"github.com/wso2/arazzo-designer-cli/internal/telemetry"
)

// A step that runs out of retries ends the run as a failure. The result must say so: which step, that
// its retries ran out, why its last attempt failed, and that attempt's class. It used to carry an
// empty error and no class, so a caller saw a failed run with no reason at all.
func TestRetryExhaustedFailureCarriesAnError(t *testing.T) {
	p := writeFlow(t, `arazzo: 1.1.0
info:
  title: T
  version: "1.0.0"
sourceDescriptions:
  - name: kafkaBus
    url: ./kafka.asyncapi.yaml
    type: asyncapi
workflows:
  # Retries, then ends through an explicit end action.
  - workflowId: retryThenEnd
    steps:
      - stepId: publish
        channelPath: kafkaBus#/channels/events
        action: send
        onFailure:
          - name: tryAgain
            type: retry
            retryAfter: 0
            retryLimit: 2
          - name: giveUp
            type: end
  # Retries with no other failure action, so the run ends once they are used up.
  - workflowId: retryOnly
    steps:
      - stepId: publish
        channelPath: kafkaBus#/channels/events
        action: send
        onFailure:
          - name: tryAgain
            type: retry
            retryAfter: 0
            retryLimit: 1
`)
	r, err := NewArazzoRunner(p, &models.RuntimeParams{}, &telemetry.NoopSink{})
	if err != nil {
		t.Fatal(err)
	}

	for wf, retries := range map[string]string{"retryThenEnd": "2 retries", "retryOnly": "1 retry"} {
		t.Run(wf, func(t *testing.T) {
			got := r.ExecuteWorkflow(wf, nil)
			if got.Status != models.WorkflowStatusError {
				t.Fatalf("status = %v, want error", got.Status)
			}
			for _, want := range []string{"publish", retries, "not yet supported"} {
				if !strings.Contains(got.Error, want) {
					t.Errorf("Error should mention %q, got: %q", want, got.Error)
				}
			}
			if got.ErrorClass != string(failure.AdapterUnsupported) {
				t.Errorf("ErrorClass = %q, want the last attempt's class %q", got.ErrorClass, failure.AdapterUnsupported)
			}
			if got.StepsStatus["publish"] != models.StepStatusFailure {
				t.Errorf("StepsStatus[publish] = %q, want %q", got.StepsStatus["publish"], models.StepStatusFailure)
			}
		})
	}
}
