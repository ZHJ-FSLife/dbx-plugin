package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// pipe builds a stompConn whose peer side is driven by script, so the frame
// codec can be exercised without a broker.
func pipe(t *testing.T, script func(net.Conn)) *stompConn {
	t.Helper()
	client, server := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		script(server)
	}()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		<-done
	})
	return &stompConn{conn: client, r: bufio.NewReader(client)}
}

func TestEscapeStomp(t *testing.T) {
	cases := map[string]string{
		"plain":       "plain",
		"with:colon":  `with\ccolon`,
		"back\\slash": `back\\slash`,
		"line\nbreak": `line\nbreak`,
		"carriage\r":  `carriage\r`,
		"中文属性":        "中文属性",
		"a\r\n:b\\c":  `a\r\n\cb\\c`,
	}
	for input, want := range cases {
		if got := escapeStomp(input); got != want {
			t.Errorf("escapeStomp(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestWriteFrameLayout(t *testing.T) {
	want := "SEND\ndestination:/queue/orders\ncontent-length:5\nprop:a\\cb\n\n" + "\x00\x01\x02\x03\xff" + "\x00"
	c := pipe(t, func(server net.Conn) {
		got := make([]byte, len(want))
		if _, err := io.ReadFull(server, got); err != nil {
			t.Errorf("read: %v", err)
			return
		}
		if string(got) != want {
			t.Errorf("frame = %q, want %q", got, want)
		}
	})
	body := []byte{0x00, 0x01, 0x02, 0x03, 0xff}
	err := c.writeFrame("SEND", [][2]string{
		{"destination", "/queue/orders"},
		{"content-length", "5"},
		{"prop", "a:b"},
	}, body)
	if err != nil {
		t.Fatalf("writeFrame: %v", err)
	}
}

func TestReadFrameWithContentLength(t *testing.T) {
	// A BytesMessage body may contain NUL bytes: only content-length can end it.
	raw := "MESSAGE\ndestination:/queue/orders\ncontent-length:6\n\nab\x00cd\x00\x00"
	c := pipe(t, func(server net.Conn) {
		if _, err := server.Write([]byte(raw)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	frame, err := c.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if frame.command != "MESSAGE" {
		t.Errorf("command = %q", frame.command)
	}
	if frame.headers["destination"] != "/queue/orders" {
		t.Errorf("destination = %q", frame.headers["destination"])
	}
	if !bytes.Equal(frame.body, []byte("ab\x00cd\x00")) {
		t.Errorf("body = %q", frame.body)
	}
}

func TestReadFrameWithoutContentLength(t *testing.T) {
	raw := "CONNECTED\nversion:1.2\n\n\x00"
	c := pipe(t, func(server net.Conn) {
		if _, err := server.Write([]byte(raw)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	frame, err := c.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if frame.command != "CONNECTED" || frame.headers["version"] != "1.2" {
		t.Errorf("unexpected frame %+v", frame)
	}
	if len(frame.body) != 0 {
		t.Errorf("body = %q, want empty", frame.body)
	}
}

// Heart-beats are bare EOLs and must not be mistaken for a command line.
func TestReadFrameSkipsHeartbeat(t *testing.T) {
	raw := "\n\nRECEIPT\nreceipt-id:abc\n\n\x00"
	c := pipe(t, func(server net.Conn) {
		if _, err := server.Write([]byte(raw)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	frame, err := c.readFrame()
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if frame.command != "RECEIPT" || frame.headers["receipt-id"] != "abc" {
		t.Errorf("unexpected frame %+v", frame)
	}
}

func TestReadFrameRejectsMalformedHeader(t *testing.T) {
	raw := "ERROR\nno-colon-here\n\n\x00"
	c := pipe(t, func(server net.Conn) {
		if _, err := server.Write([]byte(raw)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	if _, err := c.readFrame(); err == nil || !strings.Contains(err.Error(), "malformed header") {
		t.Errorf("err = %v, want malformed header", err)
	}
}

func TestConnectRepliesConnected(t *testing.T) {
	c := pipe(t, func(server net.Conn) {
		if _, err := readRawFrame(server); err != nil {
			t.Errorf("read: %v", err)
			return
		}
		if _, err := server.Write([]byte("CONNECTED\nversion:1.2\n\n\x00")); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	if err := c.connect("admin", "secret"); err != nil {
		t.Fatalf("connect: %v", err)
	}
}

func TestConnectSurfacesBrokerError(t *testing.T) {
	c := pipe(t, func(server net.Conn) {
		if _, err := readRawFrame(server); err != nil {
			t.Errorf("read: %v", err)
			return
		}
		if _, err := server.Write([]byte("ERROR\nmessage:access denied\n\naccess denied\x00")); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	err := c.connect("admin", "bad")
	if err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("err = %v, want broker message", err)
	}
}

// The SEND must carry content-length (that header is what makes the broker
// build a BytesMessage) and must not resolve until the RECEIPT arrives.
func TestSendWaitsForReceipt(t *testing.T) {
	var request bytes.Buffer
	c := pipe(t, func(server net.Conn) {
		frame, err := readRawFrame(server)
		if err != nil {
			t.Errorf("read: %v", err)
			return
		}
		request.Write(frame)
		receipt := headerValue(frame, "receipt")
		if receipt == "" {
			t.Error("SEND has no receipt header")
		}
		reply := "RECEIPT\nreceipt-id:" + receipt + "\n\n\x00"
		if _, err := server.Write([]byte(reply)); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	err := c.send("/queue/orders", [][2]string{{"k", "v"}}, []byte("hi"))
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !strings.Contains(string(request.Bytes()), "destination:/queue/orders") {
		t.Errorf("request missing destination: %q", request.Bytes())
	}
	if !strings.Contains(string(request.Bytes()), "content-length:2") {
		t.Errorf("request missing content-length: %q", request.Bytes())
	}
}

func TestSendReturnsBrokerError(t *testing.T) {
	c := pipe(t, func(server net.Conn) {
		if _, err := readRawFrame(server); err != nil {
			t.Errorf("read: %v", err)
			return
		}
		if _, err := server.Write([]byte("ERROR\nmessage:destination forbidden\n\n\x00")); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	err := c.send("/queue/orders", nil, []byte("hi"))
	if err == nil || !strings.Contains(err.Error(), "destination forbidden") {
		t.Fatalf("err = %v, want broker message", err)
	}
}

func TestSendTimesOutWithoutReceipt(t *testing.T) {
	original := stompFrameTimeout
	stompFrameTimeout = 100 * time.Millisecond
	defer func() { stompFrameTimeout = original }()
	c := pipe(t, func(server net.Conn) {
		// Read the SEND but never answer.
		if _, err := readRawFrame(server); err != nil {
			t.Errorf("read: %v", err)
		}
	})
	err := c.send("/queue/orders", nil, []byte("hi"))
	if err == nil || !strings.Contains(err.Error(), "no receipt") {
		t.Fatalf("err = %v, want timeout while waiting for receipt", err)
	}
}

func TestStompPropertiesDropsReservedFields(t *testing.T) {
	headers := stompProperties(map[string]any{"properties": map[string]any{
		"priority":       "high",
		"destination":    "/queue/evil",
		"Content-Length": "999",
		"receipt":        "spoofed",
		"not-a-string":   42,
		"中文":             "值",
	}})
	got := map[string]string{}
	for _, header := range headers {
		got[header[0]] = header[1]
	}
	if len(got) != 2 || got["priority"] != "high" || got["中文"] != "值" {
		t.Errorf("headers = %v, want only the two user properties", got)
	}
}

func TestStompPropertiesWithoutProperties(t *testing.T) {
	if headers := stompProperties(map[string]any{}); headers != nil {
		t.Errorf("headers = %v, want nil", headers)
	}
}

// readRawFrame reads one raw frame (headers + NUL body) off the wire, used to
// observe what the client actually wrote.
func readRawFrame(r net.Conn) ([]byte, error) {
	var raw bytes.Buffer
	reader := bufio.NewReader(r)
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	raw.WriteString(line)
	for {
		line, err = reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		raw.WriteString(line)
		if line == "\n" {
			break
		}
	}
	body, err := reader.ReadBytes(0)
	if err != nil {
		return nil, err
	}
	raw.Write(body)
	return raw.Bytes(), nil
}

func headerValue(frame []byte, key string) string {
	for _, line := range strings.Split(string(frame), "\n") {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return value
		}
	}
	return ""
}
