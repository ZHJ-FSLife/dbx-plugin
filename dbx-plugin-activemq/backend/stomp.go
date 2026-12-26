package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// The JMX DestinationView only exposes sendTextMessage — there is no way to
// publish a BytesMessage over Jolokia (apache/activemq#AMQ-3889 is still
// open), so byte payloads take a second path: the broker's STOMP transport
// connector. ActiveMQ's LegacyFrameTranslator turns a SEND frame that carries
// a content-length header into an ActiveMQBytesMessage, which is exactly the
// JMS type consumers that cast to BytesMessage expect.
//
// This file is the minimal STOMP 1.2 subset needed for one publish:
// CONNECT, SEND + receipt, ERROR handling. One connection per send keeps the
// sidecar stateless — no reconnect bookkeeping, matching the per-call Jolokia
// requests used everywhere else.
const (
	stompVersion     = "1.2"
	stompDefaultPort = 61613
	stompDialTimeout = 10 * time.Second
)

// stompFrameTimeout bounds every write+read round trip so a broker that
// accepts the socket but never answers cannot hang the RPC. A var so tests can
// shrink it.
var stompFrameTimeout = 15 * time.Second

type stompConn struct {
	conn net.Conn
	r    *bufio.Reader
}

type stompFrame struct {
	command string
	headers map[string]string
	body    []byte
}

// stompReserved lists the frame fields a user property must never shadow:
// overwriting them would change routing/framing instead of adding a JMS
// property. Matched case-insensitively.
var stompReserved = map[string]bool{
	"destination":    true,
	"content-length": true,
	"receipt":        true,
	"receipt-id":     true,
	"transaction":    true,
	"login":          true,
	"passcode":       true,
	"host":           true,
	"accept-version": true,
	"heart-beat":     true,
	"version":        true,
	"message":        true,
	"subscription":   true,
	"message-id":     true,
	"ack":            true,
	"id":             true,
	"persistent":     true,
	"expires":        true,
}

// ("persistent"/"expires" are reserved: they change delivery semantics rather
// than adding a JMS property, and both send paths must stay equivalent.)

// stompPort reads the STOMP transport port from the connection payload. It
// deliberately does not fall back to the web console port: the two live on
// different connectors and silently publishing to 8161 would fail obscurely.
func stompPort(conn map[string]any) int {
	if port := intField(conn, "stomp_port"); port > 0 {
		return port
	}
	if config, ok := conn["external_config"].(map[string]any); ok {
		if port := intField(config, "stomp_port"); port > 0 {
			return port
		}
	}
	return stompDefaultPort
}

func dialStomp(conn map[string]any) (*stompConn, error) {
	host := connHost(conn)
	if host == "" {
		return nil, fmt.Errorf("connection has no host")
	}
	address := net.JoinHostPort(host, strconv.Itoa(stompPort(conn)))
	dialer := &net.Dialer{Timeout: stompDialTimeout}
	var raw net.Conn
	var err error
	if connBool(conn, "stomp_ssl") {
		raw, err = tls.DialWithDialer(dialer, "tcp", address, &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		})
	} else {
		raw, err = dialer.Dial("tcp", address)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", address, err)
	}
	return &stompConn{conn: raw, r: bufio.NewReader(raw)}, nil
}

func (c *stompConn) close() {
	_ = c.conn.Close()
}

// touch applies the per-round-trip deadline.
func (c *stompConn) touch() error {
	return c.conn.SetDeadline(time.Now().Add(stompFrameTimeout))
}

// escapeStomp applies the STOMP 1.2 header escaping (spec § frame format).
// Iterating bytes is safe: the escaped bytes never appear inside a UTF-8
// multi-byte sequence.
func escapeStomp(value string) string {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			out.WriteString(`\\`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case ':':
			out.WriteString(`\c`)
		default:
			out.WriteByte(value[i])
		}
	}
	return out.String()
}

func (c *stompConn) writeFrame(command string, headers [][2]string, body []byte) error {
	if err := c.touch(); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString(command)
	buf.WriteByte('\n')
	for _, header := range headers {
		buf.WriteString(escapeStomp(header[0]))
		buf.WriteByte(':')
		buf.WriteString(escapeStomp(header[1]))
		buf.WriteByte('\n')
	}
	buf.WriteByte('\n')
	buf.Write(body)
	buf.WriteByte(0)
	_, err := c.conn.Write(buf.Bytes())
	return err
}

func (c *stompConn) readLine() (string, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (c *stompConn) readFrame() (*stompFrame, error) {
	if err := c.touch(); err != nil {
		return nil, err
	}
	// A heart-beat is a bare EOL: skip it where a command line is expected.
	line, err := c.readLine()
	if err != nil {
		return nil, err
	}
	for line == "" {
		if line, err = c.readLine(); err != nil {
			return nil, err
		}
	}
	frame := &stompFrame{command: line, headers: map[string]string{}}
	for {
		if line, err = c.readLine(); err != nil {
			return nil, err
		}
		if line == "" {
			break
		}
		name, value, found := strings.Cut(line, ":")
		if !found {
			return nil, fmt.Errorf("stomp: malformed header %q", line)
		}
		// Spec: first occurrence wins.
		if _, duplicate := frame.headers[name]; !duplicate {
			frame.headers[name] = value
		}
	}
	if raw, ok := frame.headers["content-length"]; ok {
		length, convErr := strconv.Atoi(strings.TrimSpace(raw))
		if convErr != nil || length < 0 {
			return nil, fmt.Errorf("stomp: invalid content-length %q", raw)
		}
		frame.body = make([]byte, length)
		if _, err := io.ReadFull(c.r, frame.body); err != nil {
			return nil, err
		}
		terminator, err := c.r.ReadByte()
		if err != nil {
			return nil, err
		}
		if terminator != 0 {
			return nil, fmt.Errorf("stomp: frame body is not NUL terminated")
		}
		return frame, nil
	}
	body, err := c.r.ReadBytes(0)
	if err != nil {
		return nil, err
	}
	frame.body = body[:len(body)-1]
	return frame, nil
}

func stompErrorDetail(frame *stompFrame) string {
	if message := frame.headers["message"]; message != "" {
		return message
	}
	if detail := strings.TrimSpace(string(frame.body)); detail != "" {
		return detail
	}
	return "broker returned ERROR"
}

func (c *stompConn) connect(username, password string) error {
	headers := [][2]string{
		{"accept-version", stompVersion},
		// Required by the spec; ActiveMQ classic does not virtual-host match.
		{"host", "/"},
	}
	if username != "" {
		headers = append(headers, [2]string{"login", username}, [2]string{"passcode", password})
	}
	if err := c.writeFrame("CONNECT", headers, nil); err != nil {
		return fmt.Errorf("stomp: CONNECT send failed: %w", err)
	}
	frame, err := c.readFrame()
	if err != nil {
		return fmt.Errorf("stomp: no reply to CONNECT: %w", err)
	}
	switch frame.command {
	case "CONNECTED":
		return nil
	case "ERROR":
		return fmt.Errorf("stomp: %s", stompErrorDetail(frame))
	default:
		return fmt.Errorf("stomp: unexpected reply %q to CONNECT", frame.command)
	}
}

// send publishes one message and blocks until the broker acknowledges it with
// a RECEIPT, so a rejected send surfaces as an error instead of vanishing.
func (c *stompConn) send(destination string, properties [][2]string, body []byte) error {
	receipt := fmt.Sprintf("dbx-%d", time.Now().UnixNano())
	headers := [][2]string{
		{"destination", destination},
		// Always present: this header is what makes ActiveMQ build a
		// BytesMessage instead of a TextMessage.
		{"content-length", strconv.Itoa(len(body))},
		// No delivery-mode header on purpose: both send paths then take the
		// broker default (NON-PERSISTENT on ActiveMQ 6.2.0, the same value the
		// JMX sendTextMessage path produces), so a bytes message behaves like a
		// text message in every other respect.
		{"receipt", receipt},
	}
	headers = append(headers, properties...)
	if err := c.writeFrame("SEND", headers, body); err != nil {
		return fmt.Errorf("stomp: SEND failed: %w", err)
	}
	for {
		frame, err := c.readFrame()
		if err != nil {
			return fmt.Errorf("stomp: no receipt for send: %w", err)
		}
		switch frame.command {
		case "RECEIPT":
			if frame.headers["receipt-id"] == receipt {
				return nil
			}
		case "ERROR":
			return fmt.Errorf("stomp: %s", stompErrorDetail(frame))
		case "MESSAGE":
			// We never subscribe; ignore defensively.
		default:
			return fmt.Errorf("stomp: unexpected frame %q while waiting for receipt", frame.command)
		}
	}
}

// stompProperties converts the JMS string properties from the RPC payload into
// STOMP headers, dropping reserved frame fields.
func stompProperties(values map[string]any) [][2]string {
	properties, ok := values["properties"].(map[string]any)
	if !ok {
		return nil
	}
	headers := make([][2]string, 0, len(properties))
	for key, value := range properties {
		text, ok := value.(string)
		if !ok || stompReserved[strings.ToLower(key)] {
			continue
		}
		headers = append(headers, [2]string{key, text})
	}
	return headers
}
