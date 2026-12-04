// Package httpexec provides the HTTP client for executing API requests.
// This replicates the Python arazzo-runner's HTTPExecutor class.
package httpexec

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/wso2/arazzo-designer-cli/internal/failure"
	"github.com/wso2/arazzo-designer-cli/internal/telemetry"
)

// HTTPExecutor executes HTTP requests for Arazzo workflows.
type HTTPExecutor struct {
	Client *http.Client
	Sink   telemetry.SpanEventSink
}

// NewHTTPExecutor creates a new HTTPExecutor.
// When disableTLS is true, TLS certificate verification is skipped — use only
// in development environments with self-signed or invalid certificates.
func NewHTTPExecutor(sink telemetry.SpanEventSink, disableTLS bool) *HTTPExecutor {
	var transport http.RoundTripper
	if disableTLS {
		// Clone the default transport to preserve proxy, pooling, and HTTP/2 settings.
		//nolint:gosec // intentionally disabled per user configuration
		cloned := http.DefaultTransport.(*http.Transport).Clone()
		cloned.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
		transport = cloned
	} else {
		transport = http.DefaultTransport
	}
	return &HTTPExecutor{
		Client: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		Sink: sink,
	}
}

// ExecuteRequest executes an HTTP request and returns the response.
// parameters should contain: "path" (map), "query" (map), "header" (map), "cookie" (map)
// requestBody should contain: "contentType" (string), "payload" (interface{})
func (h *HTTPExecutor) ExecuteRequest(method, requestURL string, parameters map[string]interface{}, requestBody map[string]interface{}, traceID, parentSpanID string) (map[string]interface{}, error) {
	// Replace path parameters in the URL. Each value is percent-encoded as ONE path segment: a value
	// holding "/" or ".." would otherwise change the path itself, so `{id}` = "a/b" became two
	// segments and "../admin" walked up a level - a request to an endpoint nobody asked for, with no
	// error anywhere. url.PathEscape leaves an ordinary id untouched.
	pathParams := toStringMap(parameters["path"])
	for name, value := range pathParams {
		requestURL = strings.ReplaceAll(requestURL, "{"+name+"}", url.PathEscape(value))
	}

	// Build query parameters
	queryParams := toStringMap(parameters["query"])
	if len(queryParams) > 0 {
		u, err := url.Parse(requestURL)
		if err != nil {
			return nil, fmt.Errorf("failed to parse URL %s: %w", requestURL, err)
		}
		q := u.Query()
		for k, v := range queryParams {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
		requestURL = u.String()
	}

	// Build request body
	var bodyReader io.Reader
	var contentType string

	if requestBody != nil {
		ct, _ := requestBody["contentType"].(string)
		contentType = ct
		payload := requestBody["payload"]

		if payload != nil {
			var err error
			bodyReader, err = buildRequestBody(payload, contentType)
			if err != nil {
				return nil, err
			}
		}
	}

	// Create the HTTP request
	req, err := http.NewRequest(strings.ToUpper(method), requestURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set content type
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	// Set headers from parameters
	headerParams := toStringMap(parameters["header"])
	for name, value := range headerParams {
		req.Header.Set(name, value)
	}

	// Set cookies from parameters. A value carrying anything a Cookie header cannot hold is
	// percent-encoded first - see encodeCookieValue for why.
	cookieParams := toStringMap(parameters["cookie"])
	for name, value := range cookieParams {
		sendable := encodeCookieValue(value)
		if sendable != value {
			log.Printf("Cookie %q holds characters a Cookie header cannot carry; sending it percent-encoded (the server must decode it)", name)
		}
		req.AddCookie(&http.Cookie{Name: name, Value: sendable})
	}

	// Log request
	log.Printf("Making %s request to %s", strings.ToUpper(method), requestURL)

	// --- Telemetry: HTTP span start ---
	httpSpanID := telemetry.GenerateSpanID()
	httpStart := time.Now()
	httpStartAttrs := map[string]string{
		"http.method": strings.ToUpper(method),
		"http.url":    requestURL,
	}
	if len(pathParams) > 0 {
		if b, err := json.Marshal(pathParams); err == nil {
			httpStartAttrs["http.request.path_params"] = string(b)
		}
	}
	if len(queryParams) > 0 {
		if b, err := json.Marshal(queryParams); err == nil {
			httpStartAttrs["http.request.query_params"] = string(b)
		}
	}
	if requestBody != nil {
		if payload := requestBody["payload"]; payload != nil {
			if b, err := json.Marshal(payload); err == nil {
				httpStartAttrs["http.request.body"] = string(b)
			}
		}
	}
	h.Sink.Send(telemetry.TraceEvent{
		Lifecycle:  telemetry.LifecycleStart,
		Context:    telemetry.SpanContext{TraceID: traceID, SpanID: httpSpanID},
		ParentID:   parentSpanID,
		Name:       strings.ToUpper(method) + " " + requestURL,
		Kind:       telemetry.OTelSpanKindClient,
		ArazzoKind: telemetry.SpanKindHTTP,
		StartTime:  httpStart,
		StatusCode: telemetry.SpanStatusUnset,
		Attributes: httpStartAttrs,
	})

	// Execute the request
	resp, err := h.Client.Do(req)
	if err != nil {
		dur := float64(time.Since(httpStart).Milliseconds())
		httpErrEnd := time.Now()
		h.Sink.Send(telemetry.TraceEvent{
			Lifecycle:     telemetry.LifecycleEnd,
			Context:       telemetry.SpanContext{TraceID: traceID, SpanID: httpSpanID},
			ParentID:      parentSpanID,
			Name:          strings.ToUpper(method) + " " + requestURL,
			Kind:          telemetry.OTelSpanKindClient,
			ArazzoKind:    telemetry.SpanKindHTTP,
			StartTime:     httpStart,
			EndTime:       &httpErrEnd,
			DurationMs:    &dur,
			StatusCode:    telemetry.SpanStatusError,
			StatusMessage: err.Error(),
			Attributes: map[string]string{
				"http.method": strings.ToUpper(method),
				"http.url":    requestURL,
			},
		})
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	respBodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse response body
	var body interface{}
	respContentType := resp.Header.Get("Content-Type")

	if strings.Contains(strings.ToLower(respContentType), "json") {
		var jsonBody interface{}
		if err := json.Unmarshal(respBodyBytes, &jsonBody); err != nil {
			log.Printf("Failed to parse JSON response: %v", err)
			body = string(respBodyBytes)
		} else {
			body = jsonBody
		}
	} else {
		body = string(respBodyBytes)
	}

	// Build response headers map
	headers := make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			headers[k] = v[0]
		}
	}

	// --- Telemetry: HTTP span end ---
	dur := float64(time.Since(httpStart).Milliseconds())
	httpStatus := telemetry.SpanStatusOK
	if resp.StatusCode >= 400 {
		httpStatus = telemetry.SpanStatusError
	}
	httpEnd := time.Now()
	h.Sink.Send(telemetry.TraceEvent{
		Lifecycle:  telemetry.LifecycleEnd,
		Context:    telemetry.SpanContext{TraceID: traceID, SpanID: httpSpanID},
		ParentID:   parentSpanID,
		Name:       strings.ToUpper(method) + " " + requestURL,
		Kind:       telemetry.OTelSpanKindClient,
		ArazzoKind: telemetry.SpanKindHTTP,
		StartTime:  httpStart,
		EndTime:    &httpEnd,
		DurationMs: &dur,
		StatusCode: httpStatus,
		Attributes: map[string]string{
			"http.method":      strings.ToUpper(method),
			"http.url":         requestURL,
			"http.status_code": fmt.Sprintf("%d", resp.StatusCode),
		},
	})

	return map[string]interface{}{
		"status_code": resp.StatusCode,
		"headers":     headers,
		"body":        body,
	}, nil
}

// buildRequestBody turns a payload into the bytes of a request body, chosen by content type. It
// returns an error only for a payload the chosen content type cannot express - see the form branch.
func buildRequestBody(payload interface{}, contentType string) (io.Reader, error) {
	ctLower := strings.ToLower(contentType)

	// JSON content
	if strings.Contains(ctLower, "json") || contentType == "" {
		switch p := payload.(type) {
		case map[string]interface{}, []interface{}:
			data, err := json.Marshal(p)
			if err != nil {
				log.Printf("Failed to marshal JSON payload: %v", err)
				return nil, nil
			}
			return bytes.NewReader(data), nil
		case string:
			return strings.NewReader(p), nil
		default:
			data, err := json.Marshal(p)
			if err != nil {
				return strings.NewReader(fmt.Sprintf("%v", p)), nil
			}
			return bytes.NewReader(data), nil
		}
	}

	// Form-encoded content. A form body is a flat list of name=value text pairs: it has no way to
	// carry an object or an array. Formatting one with %v used to put Go's debug notation on the wire
	// (`map[c:2]`, `[1 2]`), which means nothing to any server, and a null became the text `<nil>` -
	// a value where the server expected none. So:
	//   - a string, number or bool goes as itself;
	//   - a null becomes an empty value (`c=`), the field present but blank, as a browser submits an
	//     empty input. To send no field at all, leave the key out of the payload;
	//   - an object or an array is refused, naming the field, because any encoding this code picked
	//     would be a guess at what the server expects.
	if strings.Contains(ctLower, "form") && !strings.Contains(ctLower, "multipart") {
		if m, ok := payload.(map[string]interface{}); ok {
			form := url.Values{}
			for k, v := range m {
				if v == nil {
					form.Set(k, "")
					continue
				}
				if shape := compositeShape(v); shape != "" {
					return nil, failure.Errorf(failure.DocumentInvalid,
						"form field %q holds %s, which a form-encoded body cannot carry (content type %q): send the body as JSON, or write the field as a single value",
						k, shape, contentType)
				}
				form.Set(k, fmt.Sprintf("%v", v))
			}
			return strings.NewReader(form.Encode()), nil
		}
	}

	// Default: try to convert to string
	switch p := payload.(type) {
	case string:
		return strings.NewReader(p), nil
	case []byte:
		return bytes.NewReader(p), nil
	default:
		data, err := json.Marshal(p)
		if err != nil {
			return strings.NewReader(fmt.Sprintf("%v", p)), nil
		}
		return bytes.NewReader(data), nil
	}
}

// compositeShape names the shape of a value a flat format cannot carry - "an object" or "an array" -
// and returns "" for anything that has a single-value text form (string, number, bool).
func compositeShape(v interface{}) string {
	switch reflect.ValueOf(v).Kind() {
	case reflect.Map, reflect.Struct:
		return "an object"
	case reflect.Slice, reflect.Array:
		return "an array"
	default:
		return ""
	}
}

// encodeCookieValue makes a cookie value safe to put in a Cookie header without dropping bytes.
//
// Cookies share one header, separated by ";", so RFC 6265 bans a few bytes inside a value. Go does
// not refuse them: net/http DELETES them and sends the request anyway, logging one line. A value of
// "abc;def=xyz" arrived as "abcdef=xyz", a non-ASCII value lost those characters, and the step still
// reported success - the server simply received something nobody wrote.
//
// So the bytes Go would drop are percent-encoded instead: control characters, DEL and above (which
// covers every non-ASCII byte), '"', ';' and '\\'. Everything else is left exactly as it was, which
// matters: a value made only of legal characters must reach the server byte-for-byte as it does
// today. Space and comma are NOT encoded either - Go already quotes a value containing them, which
// is lossless and legal.
//
// A value needing no encoding is returned untouched, '%' included. One that does need it has its
// '%' encoded too, so the whole value decodes cleanly on the other side.
//
// The limit of that: a value written as the literal "abc%3Bdef" is sent as-is and so is
// indistinguishable on the wire from "abc;def" after encoding. A server that percent-decodes reads
// both as "abc;def". Encoding every '%' would remove the ambiguity but change values that travel
// correctly today ("100%done" would become "100%25done"), and refusing the value outright was
// considered and rejected: the point here is to carry what the document asked for, not to police it.
// Both alternatives trade a real regression for a corner case, so the ambiguity is accepted.
func encodeCookieValue(v string) string {
	needsEncoding := false
	for i := 0; i < len(v); i++ {
		if mustEncodeInCookie(v[i]) {
			needsEncoding = true
			break
		}
	}
	if !needsEncoding {
		return v
	}

	var b strings.Builder
	b.Grow(len(v) + 8)
	for i := 0; i < len(v); i++ {
		if c := v[i]; mustEncodeInCookie(c) || c == '%' {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// mustEncodeInCookie reports whether net/http would drop this byte from a cookie value.
func mustEncodeInCookie(c byte) bool {
	return c < 0x20 || c >= 0x7f || c == '"' || c == ';' || c == '\\'
}

// toStringMap converts an interface{} to a map[string]string for parameters.
func toStringMap(v interface{}) map[string]string {
	result := make(map[string]string)

	switch m := v.(type) {
	case map[string]interface{}:
		for k, val := range m {
			result[k] = fmt.Sprintf("%v", val)
		}
	case map[string]string:
		return m
	}

	return result
}
