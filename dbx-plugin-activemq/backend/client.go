package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// jolokia is a minimal Jolokia (JMX-over-HTTP) client for the ActiveMQ web
// console endpoint. Verified against ActiveMQ 5.19.9 and 6.2.0 defaults:
//   - endpoint: POST <scheme>://<host>:<port><path> (default /api/jolokia/)
//   - Basic auth when the Jetty realm has users (admin/admin by default)
//   - an Origin header is REQUIRED: jolokia-access.xml enables
//     <cors><strict-checking/></cors> and rejects requests without it (403)
//   - GET is rejected by default (<http><method>post</method></http>), always POST
type jolokia struct {
	base   string // full URL, e.g. http://localhost:8161/api/jolokia/
	origin string // value for the Origin header
	user   string
	pass   string
	http   *http.Client
}

// connField reads a connection field from the host payload. Standard bindings
// (name/host/port/username/password/database) are flattened onto the connection
// object; binding:"secret" fields live in connection_secrets and binding:"config"
// fields in external_config (verified against the dev host lifecyclePayload;
// the real host follows the same contract).
func connField(conn map[string]any, key string) string {
	if value := strField(conn, key); value != "" {
		return value
	}
	if secrets, ok := conn["connection_secrets"].(map[string]any); ok {
		if value := strField(secrets, key); value != "" {
			return value
		}
	}
	if config, ok := conn["external_config"].(map[string]any); ok {
		return strField(config, key)
	}
	return ""
}

// connHost reads the host from the flattened connection payload, falling back
// to the runtime block the dev host injects.
func connHost(conn map[string]any) string {
	host := connField(conn, "host")
	if host == "" {
		if runtime, ok := conn["runtime"].(map[string]any); ok {
			host = strField(runtime, "host")
		}
	}
	return host
}

// connPort reads the web console port (flattened payload first, then the dev
// host runtime block), using fallback when neither yields a value.
func connPort(conn map[string]any, fallback int) int {
	port := intField(conn, "port")
	if port == 0 {
		if runtime, ok := conn["runtime"].(map[string]any); ok {
			port = intField(runtime, "port")
		}
	}
	if port == 0 {
		port = fallback
	}
	return port
}

func newJolokia(conn map[string]any) (*jolokia, error) {
	host := connHost(conn)
	if host == "" {
		return nil, fmt.Errorf("connection has no host")
	}
	port := connPort(conn, 8161)
	scheme := "http"
	if connBool(conn, "ssl") {
		scheme = "https"
	}
	path := connField(conn, "jolokia_path")
	if path == "" {
		path = "/api/jolokia/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	origin := fmt.Sprintf("%s://%s:%d", scheme, host, port)
	return &jolokia{
		base:   fmt.Sprintf("%s://%s:%d%s", scheme, host, port, path),
		origin: origin,
		user:   connField(conn, "username"),
		pass:   connField(conn, "password"),
		http:   &http.Client{Timeout: 20 * time.Second},
	}, nil
}

// call posts one Jolokia request and returns the `value` payload.
func (j *jolokia) call(payload map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, j.base, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	// Required by jolokia-access.xml <cors><strict-checking/></cors>.
	req.Header.Set("Origin", j.origin)
	req.Header.Set("Referer", j.origin+"/")
	if j.user != "" {
		req.SetBasicAuth(j.user, j.pass)
	}
	resp, err := j.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jolokia unreachable at %s: %w", j.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Status    int             `json:"status"`
		Error     string          `json:"error"`
		ErrorType string          `json:"error_type"`
		Value     json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, fmt.Errorf("authentication failed (HTTP 401): check username/password")
		}
		return nil, fmt.Errorf("jolokia HTTP %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	if envelope.Error != "" {
		return nil, fmt.Errorf("jolokia: %s", envelope.Error)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("authentication failed (HTTP 401): check username/password")
	}
	return envelope.Value, nil
}

// exec runs an MBean operation. The operation is always written in qualified
// form "name(type,…)" because ActiveMQ overloads several operations
// (browse, sendTextMessage, …) and Jolokia rejects bare overloaded names.
func (j *jolokia) exec(mbean, operation string, args ...any) (json.RawMessage, error) {
	payload := map[string]any{"type": "exec", "mbean": mbean, "operation": operation, "arguments": args}
	return j.call(payload)
}

func (j *jolokia) read(mbean string, attributes ...string) (json.RawMessage, error) {
	payload := map[string]any{"type": "read", "mbean": mbean, "attribute": attributes}
	return j.call(payload)
}

func (j *jolokia) search(pattern string) ([]string, error) {
	raw, err := j.call(map[string]any{"type": "search", "mbean": pattern})
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, fmt.Errorf("unexpected search response: %w", err)
	}
	return names, nil
}

var (
	brokerNamePattern  = regexp.MustCompile(`(?:^|[:,])brokerName=([^,]+)`)
	destinationPattern = regexp.MustCompile(`(?:^|[:,])destinationName=([^,]+)`)
	kindPattern        = regexp.MustCompile(`(?:^|[:,])destinationType=([^,]+)`)
)

func brokerNameOf(mbean string) string {
	if m := brokerNamePattern.FindStringSubmatch(mbean); m != nil {
		return m[1]
	}
	return ""
}

func destinationOf(mbean string) string {
	if m := destinationPattern.FindStringSubmatch(mbean); m != nil {
		return m[1]
	}
	return ""
}

func kindOf(mbean string) string {
	if m := kindPattern.FindStringSubmatch(mbean); m != nil {
		return m[1]
	}
	return ""
}

// brokerMBean resolves the broker object name once per session.
func (j *jolokia) brokerMBean() (string, error) {
	// Preferred: wildcard read of BrokerName (single broker per Jetty instance).
	raw, err := j.read("org.apache.activemq:type=Broker,brokerName=*", "BrokerName")
	if err == nil {
		var single string
		if json.Unmarshal(raw, &single) == nil && single != "" {
			return fmt.Sprintf("org.apache.activemq:type=Broker,brokerName=%s", single), nil
		}
		var perMBean map[string]struct {
			BrokerName string `json:"BrokerName"`
		}
		if json.Unmarshal(raw, &perMBean) == nil && len(perMBean) > 0 {
			for mbean, value := range perMBean {
				if value.BrokerName != "" {
					return mbean, nil
				}
			}
		}
	}
	// Fallback: scan the MBean registry.
	names, searchErr := j.search("org.apache.activemq:*")
	if searchErr != nil {
		return "", fmt.Errorf("cannot resolve broker MBean: %v (search failed: %v)", err, searchErr)
	}
	for _, name := range names {
		if strings.Contains(name, "type=Broker") &&
			!strings.Contains(name, "destinationName=") &&
			!strings.Contains(name, "connector=") &&
			!strings.Contains(name, "service=") &&
			!strings.Contains(name, "consumerId=") {
			return name, nil
		}
	}
	return "", fmt.Errorf("no ActiveMQ broker MBean found (is Jolokia enabled on this broker?)")
}

func strField(m map[string]any, key string) string {
	value, _ := m[key].(string)
	return value
}

func intField(m map[string]any, key string) int {
	switch value := m[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		fmt.Sscanf(value, "%d", new(int))
		var n int
		if _, err := fmt.Sscanf(value, "%d", &n); err == nil {
			return n
		}
	}
	return 0
}

// connBool reads a boolean connection field from the flattened payload or from
// external_config (binding:"config" booleans land there as JSON booleans).
func connBool(conn map[string]any, key string) bool {
	if value, ok := conn[key].(bool); ok && value {
		return true
	}
	if config, ok := conn["external_config"].(map[string]any); ok {
		value, _ := config[key].(bool)
		return value
	}
	return false
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "…"
}

// isNotFound reports whether Jolokia surfaced a JMX InstanceNotFoundException
// (destination not created yet).
func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "InstanceNotFoundException")
}
