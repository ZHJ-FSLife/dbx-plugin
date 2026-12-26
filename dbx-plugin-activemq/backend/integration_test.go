package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// End-to-end check against a real broker (STOMP + Jolokia), off by default so
// `go test ./...` stays hermetic:
//
//	ACTIVEMQ_IT=1 go test -run Integration ./...
//
// It proves the whole point of the bytes path: a message sent as type=bytes
// arrives at a STOMP consumer as a frame with content-length — the marker
// ActiveMQ's LegacyFrameTranslator only writes for ActiveMQBytesMessage —
// while a text message (unchanged Jolokia path) arrives without one.
func itConnection(t *testing.T) map[string]any {
	t.Helper()
	if os.Getenv("ACTIVEMQ_IT") == "" {
		t.Skip("set ACTIVEMQ_IT=1 to run against a live broker")
	}
	port := os.Getenv("ACTIVEMQ_PORT")
	if port == "" {
		port = "8161"
	}
	connection := map[string]any{
		"host":     envOr("ACTIVEMQ_HOST", "127.0.0.1"),
		"port":     port,
		"username": envOr("ACTIVEMQ_USER", "admin"),
		"password": envOr("ACTIVEMQ_PASS", "admin"),
	}
	if stompPort := os.Getenv("ACTIVEMQ_STOMP_PORT"); stompPort != "" {
		connection["stomp_port"] = stompPort
	}
	return connection
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func itSession(t *testing.T) *session {
	t.Helper()
	connection := itConnection(t)
	s, pluginError := buildSession(connection)
	if pluginError != nil {
		t.Fatalf("connect: %s", pluginError.Message)
	}
	return s
}

func itDestination(t *testing.T, kind string) string {
	t.Helper()
	return fmt.Sprintf("dbx.it.%s.%d", kind, time.Now().UnixNano())
}

// consumeOne subscribes once and returns the first delivered message.
func consumeOne(t *testing.T, s *session, destination string) *stompFrame {
	t.Helper()
	client, err := dialStomp(s.conn)
	if err != nil {
		t.Fatalf("stomp dial: %v", err)
	}
	defer client.close()
	if err := client.connect(connField(s.conn, "username"), connField(s.conn, "password")); err != nil {
		t.Fatalf("stomp connect: %v", err)
	}
	subscribe := [][2]string{
		{"id", "dbx-it-1"},
		{"destination", destination},
		{"ack", "auto"},
	}
	if err := client.writeFrame("SUBSCRIBE", subscribe, nil); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	frame, err := client.readFrame()
	if err != nil {
		t.Fatalf("read MESSAGE from %s: %v", destination, err)
	}
	if frame.command != "MESSAGE" {
		t.Fatalf("expected MESSAGE, got %q", frame.command)
	}
	return frame
}

func itBrowse(t *testing.T, s *session, destination string) []map[string]any {
	t.Helper()
	result, pluginError := browse(s, map[string]any{"destination": destination, "kind": "Queue"})
	if pluginError != nil {
		t.Fatalf("browse: %s", pluginError.Message)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Messages
}

func TestSendBytesIntegration(t *testing.T) {
	s := itSession(t)
	queue := itDestination(t, "bytes")
	body := "hello\x00bytes✓\xff"

	result, pluginError := send(s, map[string]any{
		"destination": queue,
		"kind":        "Queue",
		"type":        "bytes",
		"encoding":    "utf8",
		"body":        body,
		"properties":  map[string]any{"src": "it"},
	})
	if pluginError != nil {
		t.Fatalf("send bytes: %s", pluginError.Message)
	}
	if result.(map[string]any)["type"] != "bytes" {
		t.Errorf("result = %v, want type=bytes", result)
	}

	// Auto-created by the STOMP send and visible to the JMX browse the plugin
	// uses for its message list.
	rows := itBrowse(t, s, queue)
	var bytesMode string
	if len(rows) != 1 {
		t.Errorf("browse returned %d messages, want 1 (raw browse may not render BytesMessage)", len(rows))
	} else {
		raw, _ := json.Marshal(rows[0])
		t.Logf("JMX browse row for BytesMessage: %s", raw)
		bytesMode, _ = rows[0]["deliveryMode"].(string)
	}

	// Delivery-mode parity: a bytes message must behave like the text message
	// the plugin has always sent, so compare both on the same broker.
	textQueue := itDestination(t, "parity")
	if _, pluginError := send(s, map[string]any{"destination": textQueue, "kind": "Queue", "body": "parity"}); pluginError != nil {
		t.Fatalf("send text: %s", pluginError.Message)
	}
	textRows := itBrowse(t, s, textQueue)
	if len(textRows) != 1 {
		t.Fatalf("text browse returned %d messages, want 1", len(textRows))
	}
	textMode, _ := textRows[0]["deliveryMode"].(string)
	if bytesMode == "" || bytesMode != textMode {
		t.Errorf("bytes deliveryMode = %q, text deliveryMode = %q — both paths must match", bytesMode, textMode)
	}
	t.Logf("deliveryMode bytes=%s text=%s", bytesMode, textMode)

	frame := consumeOne(t, s, queue)
	// This header is the JMS type marker: LegacyFrameTranslator sets it only
	// for ActiveMQBytesMessage.
	if frame.headers["content-length"] == "" {
		t.Fatalf("consumed frame has no content-length: headers=%v body=%q", frame.headers, frame.body)
	}
	if !bytes.Equal(frame.body, []byte(body)) {
		t.Errorf("body = %q, want %q", frame.body, body)
	}
	if frame.headers["src"] != "it" {
		t.Errorf("property src = %q, want %q (JMS property should map to a STOMP header)", frame.headers["src"], "it")
	}
	t.Logf("BytesMessage consumed: content-length=%s headers=%v", frame.headers["content-length"], frame.headers)
}

// Regression: the JMX text path must keep producing a TextMessage, which a
// STOMP consumer sees WITHOUT content-length.
func TestSendTextIntegration(t *testing.T) {
	s := itSession(t)
	queue := itDestination(t, "text")
	body := "hello-text"

	if _, pluginError := send(s, map[string]any{
		"destination": queue,
		"kind":        "Queue",
		"body":        body,
	}); pluginError != nil {
		t.Fatalf("send text: %s", pluginError.Message)
	}
	rows := itBrowse(t, s, queue)
	if len(rows) != 1 {
		t.Fatalf("browse returned %d messages, want 1", len(rows))
	}
	if text, _ := rows[0]["body"].(string); text != body {
		t.Errorf("browse body = %q, want %q", text, body)
	}

	frame := consumeOne(t, s, queue)
	if frame.headers["content-length"] != "" {
		t.Errorf("text message must not carry content-length: %v", frame.headers)
	}
	if string(frame.body) != body {
		t.Errorf("body = %q, want %q", frame.body, body)
	}
}

// An unreachable STOMP connector must fail loudly instead of silently
// degrading to a TextMessage (that is the bug this feature exists to avoid).
func TestSendBytesWithoutStompFails(t *testing.T) {
	s := itSession(t)
	// Host is fine, the STOMP port is not: dial must fail loudly.
	s.conn = map[string]any{"host": envOr("ACTIVEMQ_HOST", "127.0.0.1"), "stomp_port": 1}
	_, pluginError := send(s, map[string]any{
		"destination": itDestination(t, "nosomp"),
		"kind":        "Queue",
		"type":        "bytes",
		"body":        "x",
	})
	if pluginError == nil {
		t.Fatal("expected an error when the STOMP connector is unreachable")
	}
	if !bytes.Contains([]byte(pluginError.Message), []byte("STOMP")) {
		t.Errorf("error = %q, want STOMP hint", pluginError.Message)
	}
}

// Base64 bodies carry arbitrary binary payloads (protobuf, images, …).
func TestSendBytesBase64Integration(t *testing.T) {
	s := itSession(t)
	queue := itDestination(t, "b64")
	payload := []byte{0x00, 0x01, 0xfe, 0xff, 0x7f, 0x80}
	encoded := base64.StdEncoding.EncodeToString(payload)

	if _, pluginError := send(s, map[string]any{
		"destination": queue,
		"kind":        "Queue",
		"type":        "bytes",
		"encoding":    "base64",
		"body":        encoded,
	}); pluginError != nil {
		t.Fatalf("send base64: %s", pluginError.Message)
	}
	frame := consumeOne(t, s, queue)
	if !bytes.Equal(frame.body, payload) {
		t.Errorf("body = %v, want %v", frame.body, payload)
	}
}
