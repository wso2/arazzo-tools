// step_executor.go replicates the Python arazzo-runner's StepExecutor class.
// It orchestrates the execution of a single step: finds the operation, prepares
// parameters/body, resolves the server URL, makes the HTTP request, checks
// success criteria, extracts outputs, and determines the next action.
//
// FLOW: the runner calls ExecuteStep for EVERY step. ExecuteStep branches:
//   - AsyncAPI step (channelPath, or an AsyncAPI operationId) -> executeAsyncStep (async_executor.go)
//   - otherwise                                               -> the HTTP/OpenAPI path in this file
//
// Both paths are methods on the SAME StepExecutor, so they share ParamProcessor / SuccessChecker /
// OutputExtractor / ActionHandler (the async path just feeds them $message instead of $response).
package executor

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/wso2/arazzo-designer-cli/internal/failure"
	"github.com/wso2/arazzo-designer-cli/internal/httpexec"
	"github.com/wso2/arazzo-designer-cli/internal/models"
	"github.com/wso2/arazzo-designer-cli/internal/telemetry"
)

// StepExecutor orchestrates the execution of a single Arazzo step.
type StepExecutor struct {
	ArazzoDoc          map[string]interface{}
	SourceDescriptions map[string]interface{}
	RuntimeParams      *models.RuntimeParams
	ParamProcessor     *ParameterProcessor
	OutputExtractor    *OutputExtractor
	SuccessChecker     *SuccessCriteriaChecker
	ActionHandler      *ActionHandler
	ServerProcessor    *ServerProcessor
	OperationFinder    *OperationFinder
	HTTPExecutor       *httpexec.HTTPExecutor
	AsyncAdapter       Adapter             // default transport when no AsyncAPI servers are declared (Phase 9: in-memory)
	Serializers        *SerializerRegistry // message wire-format encoders/decoders (Phase 10)
	Sink               telemetry.SpanEventSink

	asyncAdapters map[string]Adapter // broker adapters cached per protocol://host (Phase 11)
}

// NewStepExecutor creates a fully initialized StepExecutor.
func NewStepExecutor(
	arazzoDoc map[string]interface{},
	sourceDescs map[string]interface{},
	runtimeParams *models.RuntimeParams,
	sink telemetry.SpanEventSink,
) *StepExecutor {
	return &StepExecutor{
		ArazzoDoc:          arazzoDoc,
		SourceDescriptions: sourceDescs,
		RuntimeParams:      runtimeParams,
		ParamProcessor:     NewParameterProcessor(sourceDescs),
		OutputExtractor:    NewOutputExtractor(sourceDescs),
		SuccessChecker:     NewSuccessCriteriaChecker(sourceDescs),
		ActionHandler:      NewActionHandler(sourceDescs),
		ServerProcessor:    NewServerProcessor(sourceDescs),
		OperationFinder:    NewOperationFinder(sourceDescs),
		HTTPExecutor:       httpexec.NewHTTPExecutor(sink, runtimeParams != nil && runtimeParams.DisableTLSVerification),
		AsyncAdapter:       NewInMemoryAdapter(),           // Phase 9: default in-memory transport (real brokers: Phase 11)
		Serializers:        NewDefaultSerializerRegistry(), // Phase 10: JSON/text serializers (+ Avro/Protobuf stubs)
		Sink:               sink,
	}
}

// emitStepStart opens a step's span and returns its id and start time, for emitStepEnd to close.
func (se *StepExecutor) emitStepStart(state *models.ExecutionState, stepID string) (string, time.Time) {
	spanID := telemetry.GenerateSpanID()
	start := time.Now()
	se.Sink.Send(telemetry.TraceEvent{
		Lifecycle:  telemetry.LifecycleStart,
		Context:    telemetry.SpanContext{TraceID: state.TraceID, SpanID: spanID},
		ParentID:   state.WorkflowSpanID,
		Name:       stepID,
		Kind:       telemetry.OTelSpanKindInternal,
		ArazzoKind: telemetry.SpanKindStep,
		StartTime:  start,
		StatusCode: telemetry.SpanStatusUnset,
		Attributes: map[string]string{
			"step.id":     stepID,
			"workflow.id": state.WorkflowID,
		},
	})
	return spanID, start
}

// ReportBlockedStep records a step that never ran - its dependsOn gate failed - as a span that opens
// and closes at once with the failure. Without it the step sends no span at all, so the graph leaves
// its node untouched and the logs have nothing to say about why the run stopped there.
func (se *StepExecutor) ReportBlockedStep(state *models.ExecutionState, result *models.StepResult) {
	spanID, start := se.emitStepStart(state, result.StepID)
	se.emitStepEnd(state, result.StepID, spanID, start, result)
}

// emitStepEnd closes a step's span with the outcome the result carries. Shared so a nested workflow
// call, whose span cannot be closed inside ExecuteStep, is reported exactly like every other step.
func (se *StepExecutor) emitStepEnd(state *models.ExecutionState, stepID, spanID string, start time.Time, result *models.StepResult) {
	dur := float64(time.Since(start).Milliseconds())
	status := telemetry.SpanStatusOK
	errMsg := ""
	if !result.Success {
		status = telemetry.SpanStatusError
		errMsg = result.Error
	}
	attrs := map[string]string{
		"step.id":     stepID,
		"workflow.id": state.WorkflowID,
	}
	if result.StatusCode > 0 {
		attrs["http.status_code"] = fmt.Sprintf("%d", result.StatusCode)
	}
	if result.ErrorClass != "" {
		attrs["error.type"] = result.ErrorClass // OpenTelemetry's attribute for the class of error a span ended with
	}
	// Include extracted step outputs in the end span
	if stData, ok := state.StepsData[stepID].(map[string]interface{}); ok {
		if outs := stData["outputs"]; outs != nil {
			if b, err := json.Marshal(outs); err == nil {
				attrs["step.outputs"] = string(b)
			}
		}
	}
	stepEnd := time.Now()
	se.Sink.Send(telemetry.TraceEvent{
		Lifecycle:     telemetry.LifecycleEnd,
		Context:       telemetry.SpanContext{TraceID: state.TraceID, SpanID: spanID},
		ParentID:      state.WorkflowSpanID,
		Name:          stepID,
		Kind:          telemetry.OTelSpanKindInternal,
		ArazzoKind:    telemetry.SpanKindStep,
		StartTime:     start,
		EndTime:       &stepEnd,
		DurationMs:    &dur,
		StatusCode:    status,
		StatusMessage: errMsg,
		Attributes:    attrs,
	})
}

// EndNestedWorkflowStep closes the span ExecuteStep left open for a nested workflow call, now that
// the nested run has finished and the step's real outcome - and, on failure, its reason - is known.
// A no-op for every other kind of step, so the runner can call it unconditionally.
func (se *StepExecutor) EndNestedWorkflowStep(state *models.ExecutionState, result *models.StepResult) {
	if result == nil || result.PendingSpanID == "" {
		return
	}
	se.emitStepEnd(state, result.StepID, result.PendingSpanID, result.PendingSpanStart, result)
	result.PendingSpanID = "" // closed once, however many times this is called
}

// ExecuteStep executes a single step and returns the result.
func (se *StepExecutor) ExecuteStep(step map[string]interface{}, workflow map[string]interface{}, state *models.ExecutionState) *models.StepResult {
	stepID, _ := step["stepId"].(string)
	log.Printf("=== Executing step: %s ===", stepID)

	stepSpanID, stepStart := se.emitStepStart(state, stepID)

	// Helper to emit step end span and return the result
	endStep := func(result *models.StepResult) *models.StepResult {
		se.emitStepEnd(state, stepID, stepSpanID, stepStart, result)
		return result
	}

	// Check for nested workflow execution
	if workflowID, ok := step["workflowId"].(string); ok && workflowID != "" {
		log.Printf("Step %s is a nested workflow call to %s", stepID, workflowID)
		// Deliberately NOT ended here. The nested workflow has not run yet - the runner runs it
		// after this returns - so ending the span now would report an outcome nobody knows: every
		// nested call, successful ones included, closed as an error with no reason. The runner
		// closes it with EndNestedWorkflowStep once the nested run is in.
		return &models.StepResult{
			StepID:     stepID,
			Success:    false,
			StatusCode: 0,
			NextAction: &models.NextAction{
				Type:       models.ActionTypeGoto,
				WorkflowID: workflowID,
			},
			IsNestedWorkflow: true,
			PendingSpanID:    stepSpanID,
			PendingSpanStart: stepStart,
		}
	}

	// AsyncAPI step? (a channelPath, or an operationId that resolves to an AsyncAPI operation.)
	// These execute via the message adapter instead of the HTTP path. stepSpanID is passed through
	// as the parent for the messaging span, exactly as it is for the HTTP span below.
	if info, isAsync := se.resolveAsyncTarget(step); isAsync {
		return endStep(se.executeAsyncStep(step, info, state, stepID, stepSpanID))
	}

	// Find the operation
	opInfo := se.findOperation(step)
	if opInfo == nil {
		log.Printf("Could not find operation for step %s", stepID)
		return endStep(se.createFailureResult(stepID, step, state, "Operation not found", failure.TargetUnresolved))
	}

	// Prepare parameters
	params := se.ParamProcessor.PrepareParameters(step, state)

	// Prepare request body
	var body map[string]interface{}
	if reqBody := toMap(step["requestBody"]); reqBody != nil {
		body = se.ParamProcessor.PrepareRequestBody(reqBody, state)
	}

	// Resolve server URL
	serverURL := se.ServerProcessor.ResolveServerURL(opInfo.Source, se.RuntimeParams)
	if serverURL == "" {
		serverURL = se.resolveDefaultServerURL(opInfo)
	}

	// Build the full URL
	path := opInfo.Path
	method := strings.ToUpper(opInfo.Method)
	fullURL := serverURL + path

	log.Printf("Executing %s %s", method, fullURL)

	// Extract auth headers from runtime params
	authHeaders := se.extractAuthHeaders()

	// Merge auth headers into params
	if params["header"] == nil {
		params["header"] = map[string]interface{}{}
	}
	headerMap, _ := params["header"].(map[string]interface{})
	for k, v := range authHeaders {
		headerMap[k] = v
	}

	// Execute HTTP request
	httpResp, err := se.HTTPExecutor.ExecuteRequest(method, fullURL, params, body, state.TraceID, stepSpanID)
	if err != nil {
		log.Printf("HTTP request failed for step %s: %v", stepID, err)
		// A request the document asked for but that cannot be built - a form field holding an object,
		// say - is tagged at the source and keeps its own class. Everything else here is the REST twin
		// of a broker that will not accept a connection: same situation, same advice.
		if class := failure.ClassOf(err); class != "" {
			return endStep(se.createFailureResult(stepID, step, state, err.Error(), class))
		}
		return endStep(se.createFailureResult(stepID, step, state, fmt.Sprintf("HTTP error: %v", err), failure.ConnectFailed))
	}

	// Extract fields from response map
	statusCode := 0
	if sc, ok := httpResp["status_code"]; ok {
		switch v := sc.(type) {
		case int:
			statusCode = v
		case float64:
			statusCode = int(v)
		}
	}
	respBody := httpResp["body"]
	respHeaders := map[string]string{}
	if hdrs, ok := httpResp["headers"].(map[string]string); ok {
		respHeaders = hdrs
	}

	log.Printf("HTTP response: status=%d", statusCode)

	// Store response in state
	state.StepsData[stepID] = map[string]interface{}{
		"statusCode": statusCode,
		"response": map[string]interface{}{
			"statusCode": statusCode,
			"body":       respBody,
			"header":     respHeaders,
		},
	}

	// Check success criteria
	responseForCheck := map[string]interface{}{
		"status_code": statusCode,
		"body":        respBody,
		"headers":     respHeaders,
	}
	success := se.SuccessChecker.CheckSuccessCriteria(step, responseForCheck, state)
	if success {
		log.Printf("Step %s succeeded", stepID)
		state.StepsStatus[stepID] = models.StepStatusSuccess
	} else {
		log.Printf("Step %s failed success criteria", stepID)
		state.StepsStatus[stepID] = models.StepStatusFailure
	}

	// Extract outputs
	outputs := se.OutputExtractor.ExtractOutputs(step, responseForCheck, state)
	if outputs != nil {
		stData, _ := state.StepsData[stepID].(map[string]interface{})
		if stData != nil {
			stData["outputs"] = outputs
		}
	}

	// Determine next action
	nextAction := se.ActionHandler.DetermineNextAction(step, success, state)

	// Build a failure reason string for the span StatusMessage when the step failed
	// due to an HTTP error response (transport errors are handled separately above).
	failureReason := ""
	if !success {
		bodySnippet := ""
		switch b := respBody.(type) {
		case string:
			if len(b) > 200 {
				bodySnippet = b[:200] + "..."
			} else {
				bodySnippet = b
			}
		default:
			if b != nil {
				if bs, err := json.Marshal(b); err == nil {
					s := string(bs)
					if len(s) > 200 {
						s = s[:200] + "..."
					}
					bodySnippet = s
				}
			}
		}
		if bodySnippet != "" {
			failureReason = fmt.Sprintf("HTTP %d: %s", statusCode, bodySnippet)
		} else {
			failureReason = fmt.Sprintf("HTTP %d", statusCode)
		}
	}

	// The request itself worked - it was the ANSWER that was wrong. That is an ordinary assertion
	// failure and must stay distinguishable from an infrastructure one, which is the whole point of
	// the class: a CI run sees this far more often than a broker being down.
	failureClass := ""
	if !success {
		failureClass = string(failure.CriteriaUnmet)
	}

	return endStep(&models.StepResult{
		StepID:       stepID,
		Success:      success,
		StatusCode:   statusCode,
		ResponseBody: respBody,
		Headers:      respHeaders,
		Outputs:      outputs,
		Error:        failureReason,
		ErrorClass:   failureClass,
		NextAction:   nextAction,
	})
}

// findOperation locates the API operation for a step.
func (se *StepExecutor) findOperation(step map[string]interface{}) *OperationInfo {
	// Try operationId first.
	// Supports both plain operationId and the qualified Arazzo spec form
	// "$sourceDescriptions.NAME.operationId" which scopes the search to one source.
	if opID, ok := step["operationId"].(string); ok && opID != "" {
		log.Printf("Looking up operation by ID: %s", opID)
		if sourceName, bareID, ok := parseQualifiedOperationID(opID); ok {
			return se.OperationFinder.FindByIDInSource(sourceName, bareID)
		}
		return se.OperationFinder.FindByID(opID)
	}

	// Try operationPath (e.g. "{$sourceDescriptions.petstore.url}#/paths/~1pets/get")
	if opPath, ok := step["operationPath"].(string); ok && opPath != "" {
		log.Printf("Looking up operation by path: %s", opPath)
		// Parse the operationPath: "{sourceURL}#{jsonPointer}" or "sourceURL#jsonPointer"
		// FindByPath handles brace-stripping and $sourceDescriptions expression resolution.
		parts := strings.SplitN(opPath, "#", 2)
		if len(parts) == 2 {
			return se.OperationFinder.FindByPath(parts[0], parts[1])
		}
	}

	return nil
}

// resolveDefaultServerURL tries to extract a server URL from the operation info.
func (se *StepExecutor) resolveDefaultServerURL(opInfo *OperationInfo) string {
	if opInfo.Source != "" {
		if sourceSpec := se.ServerProcessor.getSourceDescription(opInfo.Source); sourceSpec != nil {
			servers := se.ServerProcessor.getServers(sourceSpec)
			if len(servers) > 0 {
				if url, ok := servers[0]["url"].(string); ok {
					return strings.TrimRight(url, "/")
				}
			}
		}
	}
	return ""
}

// extractAuthHeaders extracts authentication headers from runtime params.
func (se *StepExecutor) extractAuthHeaders() map[string]string {
	headers := map[string]string{}
	if se.RuntimeParams == nil {
		return headers
	}

	if se.RuntimeParams.BearerToken != "" {
		headers["Authorization"] = fmt.Sprintf("Bearer %s", se.RuntimeParams.BearerToken)
	}
	if se.RuntimeParams.APIKey != "" {
		keyHeader := se.RuntimeParams.APIKeyHeader
		if keyHeader == "" {
			keyHeader = "X-API-Key"
		}
		headers[keyHeader] = se.RuntimeParams.APIKey
	}
	for k, v := range se.RuntimeParams.AuthHeaders {
		headers[k] = v
	}

	return headers
}

// createFailureResult creates a StepResult for a failed step.
// The optional class names WHY the step failed (internal/failure). It is variadic so the many call
// sites whose failure is outside that vocabulary stay as they are and report no class, which is the
// honest answer for them.
func (se *StepExecutor) createFailureResult(stepID string, step map[string]interface{}, state *models.ExecutionState, errMsg string, class ...failure.Class) *models.StepResult {
	// Say WHY, in the run log, next to the step that failed. The reason already reaches the step's
	// state, its result and its span - but not the terminal, where the log otherwise jumps straight
	// from the step banner to "success=false" with no explanation. Every success path logs what it
	// did; a failure is the case where that detail matters most.
	log.Printf("Step %s failed: %s", stepID, errMsg)

	state.StepsStatus[stepID] = models.StepStatusFailure
	state.StepsData[stepID] = map[string]interface{}{
		"error": errMsg,
	}
	failureClass := ""
	if len(class) > 0 {
		failureClass = string(class[0])
	}
	nextAction := se.ActionHandler.DetermineNextAction(step, false, state)
	return &models.StepResult{
		StepID:     stepID,
		Success:    false,
		Error:      errMsg,
		ErrorClass: failureClass,
		NextAction: nextAction,
	}
}
