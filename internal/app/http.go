package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func sendRequest(reqCfg RequestConfig, env Environment) ResponseData {
	resolved, missing := resolveRequest(reqCfg, env)
	if len(missing) > 0 {
		return ResponseData{Err: fmt.Errorf("missing env vars: %s", strings.Join(missing, ", "))}
	}

	method := strings.ToUpper(strings.TrimSpace(resolved.Method))
	if method == "" {
		method = http.MethodGet
	}

	body := strings.NewReader(resolved.Body)
	if method == http.MethodGet || method == http.MethodDelete {
		body = strings.NewReader("")
	} else if strings.TrimSpace(resolved.Body) != "" {
		normalizedBody, err := normalizeJSONText(resolved.Body)
		if err != nil {
			return ResponseData{Err: fmt.Errorf("invalid JSON body: %w", err)}
		}
		body = strings.NewReader(normalizedBody)
		if strings.TrimSpace(resolved.Headers) == "" {
			resolved.Headers = "{\n  \"Content-Type\": \"application/json\"\n}"
		}
	}

	httpReq, err := http.NewRequest(method, resolved.URL, body)
	if err != nil {
		return ResponseData{Err: err}
	}

	queryParams, err := parseQueryParams(resolved.QueryParams)
	if err != nil {
		return ResponseData{Err: err}
	}
	if len(queryParams) > 0 {
		q := httpReq.URL.Query()
		for k, v := range queryParams {
			q.Set(k, v)
		}
		httpReq.URL.RawQuery = q.Encode()
	}

	headers, err := parseHeaders(resolved.Headers)
	if err != nil {
		return ResponseData{Err: err}
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}

	applyAuth(httpReq, resolved)

	client := &http.Client{Timeout: 30 * time.Second}
	start := time.Now()
	resp, err := client.Do(httpReq)
	if err != nil {
		return ResponseData{Err: err}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return ResponseData{Err: err}
	}

	headersOut := renderHeaders(resp.Header)
	bodyOut := prettyBody(resp.Header.Get("Content-Type"), respBody)

	return ResponseData{
		StatusLine: fmt.Sprintf("%s %s", resp.Proto, resp.Status),
		Duration:   time.Since(start),
		Size:       len(respBody),
		Headers:    headersOut,
		Body:       bodyOut,
	}
}

func resolveRequest(req RequestConfig, env Environment) (RequestConfig, []string) {
	allMissing := map[string]struct{}{}
	copy := req

	resolve := func(v string) string {
		out, missing := interpolate(v, env.Vars)
		for _, name := range missing {
			allMissing[name] = struct{}{}
		}
		return out
	}

	copy.URL = resolve(req.URL)
	copy.QueryParams = resolve(req.QueryParams)
	copy.Headers = resolve(req.Headers)
	copy.Body = resolve(req.Body)
	copy.BearerToken = resolve(req.BearerToken)
	copy.Username = resolve(req.Username)
	copy.Password = resolve(req.Password)
	copy.APIKeyName = resolve(req.APIKeyName)
	copy.APIKeyValue = resolve(req.APIKeyValue)

	missing := make([]string, 0, len(allMissing))
	for k := range allMissing {
		missing = append(missing, k)
	}

	return copy, missing
}

func parseHeaders(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}, nil
	}

	obj := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &obj); err == nil {
		out := map[string]string{}
		for k, v := range obj {
			out[k] = jsonValueAsString(v)
		}
		return out, nil
	}

	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid header line %q (expected Key: Value)", line)
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		if k == "" {
			return nil, fmt.Errorf("empty header key")
		}
		out[k] = v
	}
	return out, nil
}

func parseQueryParams(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}, nil
	}

	obj := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &obj); err == nil {
		out := map[string]string{}
		for k, v := range obj {
			out[k] = jsonValueAsString(v)
		}
		return out, nil
	}

	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid query line %q (expected key=value)", line)
		}
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		if k == "" {
			return nil, fmt.Errorf("empty query key")
		}
		out[k] = v
	}
	return out, nil
}

func normalizeJSONText(raw string) (string, error) {
	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return "", err
	}

	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}

	return string(b), nil
}

func jsonValueAsString(v any) string {
	s, ok := v.(string)
	if ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func applyAuth(r *http.Request, req RequestConfig) {
	switch strings.ToLower(strings.TrimSpace(req.AuthType)) {
	case "bearer":
		if req.BearerToken != "" {
			r.Header.Set("Authorization", "Bearer "+req.BearerToken)
		}
	case "basic":
		r.SetBasicAuth(req.Username, req.Password)
	case "apikey", "api_key", "api-key":
		if req.APIKeyName == "" {
			return
		}
		if strings.EqualFold(req.APIKeyIn, "query") {
			q := r.URL.Query()
			q.Set(req.APIKeyName, req.APIKeyValue)
			r.URL.RawQuery = q.Encode()
			return
		}
		r.Header.Set(req.APIKeyName, req.APIKeyValue)
	}
}

func renderHeaders(h http.Header) string {
	var b strings.Builder
	for k, vals := range h {
		for _, v := range vals {
			b.WriteString(k)
			b.WriteString(": ")
			b.WriteString(v)
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}

func prettyBody(contentType string, body []byte) string {
	if strings.Contains(strings.ToLower(contentType), "application/json") {
		var tmp any
		if err := json.Unmarshal(body, &tmp); err == nil {
			var out bytes.Buffer
			enc := json.NewEncoder(&out)
			enc.SetIndent("", "  ")
			if err := enc.Encode(tmp); err == nil {
				return strings.TrimSpace(out.String())
			}
		}
	}
	return string(body)
}

func ensureURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	return "http://" + raw
}

func isValidMethod(v string) bool {
	v = strings.ToUpper(strings.TrimSpace(v))
	switch v {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func normalizeURL(raw string) (string, error) {
	withScheme := ensureURL(raw)
	_, err := url.ParseRequestURI(withScheme)
	if err != nil {
		return "", err
	}
	return withScheme, nil
}
