package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

const pluginID = "com.zhjfs.activemq"

type session struct {
	jmx         *jolokia
	brokerMBean string
	// conn is the raw connection payload: STOMP publishing reads its own
	// transport settings (stomp_port / stomp_ssl) from it.
	conn map[string]any
}

type plugin struct {
	mutex    sync.Mutex
	sessions map[string]*session
}

// ---- RPC method names (UI <-> sidecar contract) ----
const (
	methodOverview      = "activemq/overview"
	methodDestinations  = "activemq/destinations"
	methodBrowse        = "activemq/browse"
	methodSend          = "activemq/send"
	methodPurge         = "activemq/purge"
	methodRemoveMessage = "activemq/removeMessage"
	methodMoveMessage   = "activemq/moveMessage"
	methodCreateDest    = "activemq/createDestination"
	methodDeleteDest    = "activemq/deleteDestination"
)

func (plugin *plugin) Handle(
	_ dbxpluginsdk.RequestContext,
	method string,
	params json.RawMessage,
	_ *dbxpluginsdk.Emitter,
) (any, *dbxpluginsdk.PluginError) {
	var values map[string]any
	if len(params) > 0 {
		if err := json.Unmarshal(params, &values); err != nil {
			return nil, dbxpluginsdk.NewError(-32602, "Invalid request parameters")
		}
	}
	if values == nil {
		values = map[string]any{}
	}

	switch method {
	case "connection/test":
		return plugin.test(values)
	case "connection/connect":
		return plugin.connect(values)
	case "connection/disconnect":
		return plugin.disconnect(values)

	case methodOverview:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return overview(s)
		})
	case methodDestinations:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return destinations(s, values)
		})
	case methodBrowse:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return browse(s, values)
		})
	case methodSend:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return send(s, values)
		})
	case methodPurge:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return purge(s, values)
		})
	case methodRemoveMessage:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return removeMessage(s, values)
		})
	case methodMoveMessage:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return moveMessage(s, values)
		})
	case methodCreateDest:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return createDestination(s, values)
		})
	case methodDeleteDest:
		return plugin.withSession(values, func(s *session) (any, *dbxpluginsdk.PluginError) {
			return deleteDestination(s, values)
		})
	default:
		return nil, dbxpluginsdk.MethodNotFound(method)
	}
}

// ---- connection lifecycle ----

func connectionField(values map[string]any) (map[string]any, *dbxpluginsdk.PluginError) {
	connection, _ := values["connection"].(map[string]any)
	if connection == nil {
		return nil, dbxpluginsdk.NewError(-32602, "Missing connection")
	}
	return connection, nil
}

func connectionID(values map[string]any, connection map[string]any) (string, *dbxpluginsdk.PluginError) {
	id, _ := values["connectionId"].(string)
	if id == "" {
		id, _ = connection["id"].(string)
	}
	if id == "" {
		return "", dbxpluginsdk.NewError(-32602, "Missing connection id")
	}
	return id, nil
}

// buildSession creates a session and resolves the broker MBean (fails fast on
// bad credentials / Jolokia disabled / no broker).
func buildSession(connection map[string]any) (*session, *dbxpluginsdk.PluginError) {
	jmx, err := newJolokia(connection)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	brokerMBean, err := jmx.brokerMBean()
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return &session{jmx: jmx, brokerMBean: brokerMBean, conn: connection}, nil
}

func (plugin *plugin) test(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	connection, pluginError := connectionField(values)
	if pluginError != nil {
		return nil, pluginError
	}
	s, pluginError := buildSession(connection)
	if pluginError != nil {
		return map[string]any{"success": false, "message": pluginError.Message}, nil
	}
	raw, err := s.jmx.read(s.brokerMBean, "BrokerVersion", "Uptime")
	if err != nil {
		return map[string]any{"success": false, "message": err.Error()}, nil
	}
	var info struct {
		BrokerVersion string `json:"BrokerVersion"`
		Uptime        string `json:"Uptime"`
	}
	_ = json.Unmarshal(raw, &info)
	if id, err := connectionID(values, connection); err == nil {
		plugin.storeSession(id, s)
	}
	return map[string]any{
		"success": true,
		"message": fmt.Sprintf("ActiveMQ %s, uptime %s", info.BrokerVersion, info.Uptime),
	}, nil
}

func (plugin *plugin) connect(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	connection, pluginError := connectionField(values)
	if pluginError != nil {
		return nil, pluginError
	}
	id, pluginError := connectionID(values, connection)
	if pluginError != nil {
		return nil, pluginError
	}
	s, pluginError := buildSession(connection)
	if pluginError != nil {
		return nil, pluginError
	}
	plugin.storeSession(id, s)
	return map[string]any{"success": true}, nil
}

func (plugin *plugin) disconnect(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	connection, _ := values["connection"].(map[string]any)
	id, pluginError := connectionID(values, connection)
	if pluginError != nil {
		return nil, pluginError
	}
	plugin.mutex.Lock()
	delete(plugin.sessions, id)
	plugin.mutex.Unlock()
	return map[string]any{"success": true}, nil
}

func (plugin *plugin) storeSession(id string, s *session) {
	plugin.mutex.Lock()
	plugin.sessions[id] = s
	plugin.mutex.Unlock()
}

func (plugin *plugin) withSession(
	values map[string]any,
	fn func(*session) (any, *dbxpluginsdk.PluginError),
) (any, *dbxpluginsdk.PluginError) {
	id, _ := values["connectionId"].(string)
	if id == "" {
		if connection, err := connectionField(values); err == nil {
			id, _ = connection["id"].(string)
		}
	}
	if id == "" {
		return nil, dbxpluginsdk.NewError(-32602, "Missing connection id")
	}
	plugin.mutex.Lock()
	s := plugin.sessions[id]
	plugin.mutex.Unlock()
	if s == nil {
		return nil, dbxpluginsdk.NewError(-32001, "Connection is not open")
	}
	return fn(s)
}

// ---- operations ----

func overview(s *session) (any, *dbxpluginsdk.PluginError) {
	// Core attributes present on both ActiveMQ 5.x and 6.x (verified on 5.19.9
	// and 6.2.0). Queue/topic totals differ by version, so they are read
	// best-effort below instead of failing the whole overview.
	raw, err := s.jmx.read(s.brokerMBean,
		"BrokerName", "BrokerVersion", "Uptime", "UptimeMillis",
		"MemoryPercentUsage", "StorePercentUsage", "TempPercentUsage",
		"TotalEnqueueCount", "TotalDequeueCount", "TotalMessageCount",
		"CurrentConnectionsCount", "TotalConsumerCount", "TotalProducerCount",
	)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	var info map[string]any
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, "Unexpected broker response")
	}
	// Version-dependent extras: 6.x has TotalQueuesCount/TotalTopicsCount,
	// 5.x has TotalManagedQueuesCount/TotalManagedTopicsCount.
	if extra, err := s.jmx.read(s.brokerMBean,
		"TotalQueuesCount", "TotalTopicsCount",
		"TotalManagedQueuesCount", "TotalManagedTopicsCount",
		"TotalTemporaryQueuesCount", "TotalTemporaryTopicsCount",
	); err == nil {
		var values map[string]any
		if json.Unmarshal(extra, &values) == nil {
			for key, value := range values {
				info[key] = value
			}
		}
	}
	result := map[string]any{"broker": info}

	// Health is best-effort: the MBean exists on stock brokers but may be absent
	// on restricted installs.
	if health, err := s.jmx.read(s.brokerMBean+",service=Health", "CurrentStatus"); err == nil {
		var value map[string]any
		if json.Unmarshal(health, &value) == nil {
			result["health"] = value["CurrentStatus"]
		}
	}
	return result, nil
}

func destinations(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	kind, _ := values["kind"].(string)
	if kind != "Topic" {
		kind = "Queue"
	}
	// NOTE: Jolokia search treats the argument as an exact ObjectName unless it
	// contains a wildcard — a trailing ",*" is required to run a pattern search.
	pattern := fmt.Sprintf("org.apache.activemq:brokerName=%s,destinationType=%s,*", brokerNameOf(s.brokerMBean), kind)
	names, err := s.jmx.search(pattern)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	seen := make(map[string]struct{}, len(names))
	items := make([]map[string]any, 0, len(names))
	for _, name := range names {
		// Producer/consumer registrations also carry destinationType= and
		// destinationName= (BrokerMBeanSupport.createProducerName /
		// createSubscriptionName append ",endpoint=…"), so the wildcard
		// search matches them too; they are not listable destinations and
		// would otherwise show up as duplicate rows.
		if strings.Contains(name, "endpoint=") {
			continue
		}
		destination := destinationOf(name)
		if destination == "" {
			continue
		}
		if _, duplicate := seen[destination]; duplicate {
			continue
		}
		seen[destination] = struct{}{}
		item := map[string]any{
			"name": destination,
			"kind": kind,
			"dlq":  strings.HasSuffix(destination, ".DLQ") || destination == "ActiveMQ.DLQ",
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return map[string]any{"items": items}, nil
	}
	// One batched read for the statistics columns (B1-B3, F1). The wildcard
	// pattern also matches producer/consumer MBeans, which lack these
	// attributes and can make the batch read fail; fall back to exact reads
	// for destinations the batch did not cover.
	var stats map[string]map[string]any
	var batchErr error
	if raw, err := s.jmx.read(pattern, "QueueSize", "ConsumerCount", "EnqueueCount", "DequeueCount", "MemoryPercentUsage"); err != nil {
		batchErr = err
	} else if err := json.Unmarshal(raw, &stats); err != nil {
		batchErr = err
	}
	filled := 0
	for _, item := range items {
		mbean := destinationMBean(s, kind, item["name"].(string))
		value := stats[mbean]
		if value == nil {
			raw, err := s.jmx.read(mbean, "QueueSize", "ConsumerCount", "EnqueueCount", "DequeueCount", "MemoryPercentUsage")
			if err != nil {
				continue
			}
			var single map[string]any
			if err := json.Unmarshal(raw, &single); err != nil {
				continue
			}
			value = single
		}
		filled++
		item["pending"] = value["QueueSize"]
		item["consumers"] = value["ConsumerCount"]
		item["enqueued"] = value["EnqueueCount"]
		item["dequeued"] = value["DequeueCount"]
		item["memoryPercent"] = value["MemoryPercentUsage"]
	}
	result := map[string]any{"items": items}
	if filled == 0 && batchErr != nil {
		// Stats are non-critical: expose the batch failure only when nothing
		// could be read at all.
		result["statsError"] = batchErr.Error()
	}
	return result, nil
}

func destinationMBean(s *session, kind, name string) string {
	// Key order must match Jolokia's canonical (alphabetical) ordering so that
	// batch-read result keys line up with per-destination lookups.
	return fmt.Sprintf("org.apache.activemq:brokerName=%s,destinationName=%s,destinationType=%s,type=Broker",
		brokerNameOf(s.brokerMBean), name, kind)
}

func browse(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	selector, _ := values["selector"].(string)
	var raw json.RawMessage
	var err error
	if strings.TrimSpace(selector) != "" {
		// C12: browse with a JMS selector (qualified signature, browse is overloaded).
		raw, err = s.jmx.exec(destinationMBean(s, kind, name), "browse(java.lang.String)", selector)
	} else {
		raw, err = s.jmx.exec(destinationMBean(s, kind, name), "browse()")
	}
	if err != nil {
		if isNotFound(err) {
			// Destination does not exist yet: an empty browse, not an error.
			return map[string]any{"messages": []map[string]any{}, "truncated": false, "total": 0, "exists": false}, nil
		}
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, "Unexpected browse response")
	}
	limit := 200
	if value, ok := values["limit"].(float64); ok && value > 0 {
		limit = int(value)
	}
	total := len(rows)
	truncated := total > limit
	// Newest first: JMSTimestamp is the broker's enqueue order; sorting
	// before the limit means the truncated view keeps the newest messages
	// (the old head-slice kept the oldest 200 instead).
	sortNewestFirst(rows)
	if truncated {
		rows = rows[:limit]
	}
	messages := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, normalizeMessage(row))
	}
	return map[string]any{"messages": messages, "truncated": truncated, "total": total}, nil
}

// sortNewestFirst orders browse rows descending by JMSTimestamp. Stable, so
// rows with equal (or missing) timestamps keep the broker's order.
func sortNewestFirst(rows []map[string]any) {
	sort.SliceStable(rows, func(i, j int) bool {
		return messageTimestamp(rows[i]) > messageTimestamp(rows[j])
	})
}

// messageTimestamp extracts JMSTimestamp as a comparable float. Jolokia
// returns it as a JSON number, but tolerate string and missing values so a
// broker oddity can never panic the sort.
func messageTimestamp(row map[string]any) float64 {
	switch v := row["JMSTimestamp"].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
		// Jolokia serialises JMSTimestamp as an ISO-8601 instant
		// ("2026-12-28T07:36:55.741Z") — the format the broker actually
		// returns; numeric parsing alone sorted every row as 0 (no-op).
		if ts, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return float64(ts.UnixMilli())
		}
		return 0
	default:
		return 0
	}
}

// normalizeMessage flattens the CompositeData returned by QueueView.browse()
// into the shape the workbench renders.
func normalizeMessage(row map[string]any) map[string]any {
	properties := map[string]any{}
	mergeProperties(properties, row["StringProperties"])
	mergeProperties(properties, row["IntProperties"])
	mergeProperties(properties, row["LongProperties"])
	mergeProperties(properties, row["DoubleProperties"])
	mergeProperties(properties, row["BooleanProperties"])
	mergeProperties(properties, row["FloatProperties"])
	mergeProperties(properties, row["ByteProperties"])
	mergeProperties(properties, row["ShortProperties"])
	return map[string]any{
		"messageId":     row["JMSMessageID"],
		"timestamp":     row["JMSTimestamp"],
		"correlationId": row["JMSCorrelationID"],
		"priority":      row["JMSPriority"],
		"expiry":        row["JMSExpiration"],
		"deliveryMode":  row["JMSDeliveryMode"],
		"redelivered":   row["JMSRedelivered"],
		"destination":   row["JMSDestination"],
		"replyTo":       row["JMSReplyTo"],
		"type":          row["JMSType"],
		"groupId":       row["JMSXGroupID"],
		"body":          row["Text"],
		"bodyLength":    row["BodyLength"],
		"bodyPreview":   bodyPreviewBase64(row),
		"properties":    properties,
	}
}

// bodyPreviewBase64 extracts the broker's BodyPreview for a BytesMessage.
// OpenTypeSupport only fills BodyPreview (first 255 bytes) for bytes
// messages — Text is absent there, which is why normalizeMessage needs this
// fallback field. Jolokia renders the Java Byte[] as a JSON number array
// (signed, -128..127); some configs hand back base64 instead, so both are
// accepted. Absent for text/map/stream messages → "".
func bodyPreviewBase64(row map[string]any) string {
	switch v := row["BodyPreview"].(type) {
	case nil:
		return ""
	case string:
		return v
	case []any:
		raw := make([]byte, 0, len(v))
		for _, item := range v {
			n, ok := item.(float64)
			if !ok {
				return "" // mixed/garbled array: fail closed, don't misrender
			}
			raw = append(raw, byte(int(n)&0xff))
		}
		return base64.StdEncoding.EncodeToString(raw)
	default:
		return ""
	}
}

func mergeProperties(target map[string]any, source any) {
	values, ok := source.(map[string]any)
	if !ok {
		return
	}
	for key, value := range values {
		target[key] = value
	}
}

func destinationParams(values map[string]any) (string, string, *dbxpluginsdk.PluginError) {
	name, _ := values["destination"].(string)
	if name == "" {
		return "", "", dbxpluginsdk.NewError(-32602, "Missing destination")
	}
	kind, _ := values["kind"].(string)
	if kind != "Topic" {
		kind = "Queue"
	}
	return name, kind, nil
}

func send(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	if msgType, _ := values["type"].(string); strings.EqualFold(msgType, "bytes") {
		return sendBytes(s, values, name, kind)
	}
	body, _ := values["body"].(string)
	headers := map[string]any{}
	if properties, ok := values["properties"].(map[string]any); ok {
		for key, value := range properties {
			if text, ok := value.(string); ok {
				headers[key] = text
			}
		}
	}
	// QueueView.sendTextMessage(Map, String) — properties only; the delivery
	// mode is whatever ActiveMQ's DestinationView defaults to (NON-PERSISTENT
	// on 6.2.0), and the MBean exposes no switch for it. The bytes path in
	// sendBytes deliberately takes the same broker default.
	var err error
	if len(headers) > 0 {
		_, err = s.jmx.exec(destinationMBean(s, kind, name), "sendTextMessage(java.util.Map,java.lang.String)", headers, body)
	} else {
		_, err = s.jmx.exec(destinationMBean(s, kind, name), "sendTextMessage(java.lang.String)", body)
	}
	if err != nil && isNotFound(err) {
		// Match JMS producer semantics: an absent destination is created on send.
		create := "addQueue(java.lang.String)"
		if kind == "Topic" {
			create = "addTopic(java.lang.String)"
		}
		if _, createErr := s.jmx.exec(s.brokerMBean, create, name); createErr != nil {
			return nil, dbxpluginsdk.NewError(-32001, err.Error())
		}
		if len(headers) > 0 {
			_, err = s.jmx.exec(destinationMBean(s, kind, name), "sendTextMessage(java.util.Map,java.lang.String)", headers, body)
		} else {
			_, err = s.jmx.exec(destinationMBean(s, kind, name), "sendTextMessage(java.lang.String)", body)
		}
	}
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": true}, nil
}

// decodeBody turns the RPC body into payload bytes. "bytes" is what the
// consumer sees (BytesMessage), "text" is the untouched string.
func decodeBody(body, encoding string) ([]byte, *dbxpluginsdk.PluginError) {
	switch encoding {
	case "", "utf8":
		return []byte(body), nil
	case "base64":
		// Whitespace is common in pasted blobs (PEM, wrapped dumps) and never
		// meaningful in base64, so drop it before decoding.
		payload, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
		if err != nil {
			return nil, dbxpluginsdk.NewError(-32602, "Body is not valid base64: "+err.Error())
		}
		return payload, nil
	default:
		return nil, dbxpluginsdk.NewError(-32602, "Unknown body encoding: "+encoding)
	}
}

// sendBytes publishes a BytesMessage. The JMX DestinationView only offers
// sendTextMessage (AMQ-3889), so the payload goes out over the broker's STOMP
// transport connector instead: LegacyFrameTranslator turns a SEND frame that
// carries content-length into an ActiveMQBytesMessage — the JMS type consumers
// that expect a byte message need. Text messages keep using Jolokia.
func sendBytes(s *session, values map[string]any, name, kind string) (any, *dbxpluginsdk.PluginError) {
	body, _ := values["body"].(string)
	encoding, _ := values["encoding"].(string)
	payload, pluginError := decodeBody(body, encoding)
	if pluginError != nil {
		return nil, pluginError
	}
	destination := "/queue/" + name
	if kind == "Topic" {
		destination = "/topic/" + name
	}
	client, err := dialStomp(s.conn)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, fmt.Sprintf(
			"STOMP connect failed: %v — a BytesMessage needs the broker's STOMP transport connector (port %d on stock configs). Check: 1) the connector exists in activemq.xml (stomp://0.0.0.0:61613); 2) the connection's advanced stomp_port/stomp_ssl match it; 3) if the error shows [::1]/IPv6, set the connection host to 127.0.0.1 (IPv4)",
			err, stompPort(s.conn)))
	}
	defer client.close()
	if err := client.connect(connField(s.conn, "username"), connField(s.conn, "password")); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	if err := client.send(destination, stompProperties(values), payload); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": true, "type": "bytes"}, nil
}

func purge(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	raw, err := s.jmx.exec(destinationMBean(s, kind, name), "purge()")
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": true, "removed": numberOrZero(raw)}, nil
}

func removeMessage(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	messageID, _ := values["messageId"].(string)
	if messageID == "" {
		return nil, dbxpluginsdk.NewError(-32602, "Missing message id")
	}
	raw, err := s.jmx.exec(destinationMBean(s, kind, name), "removeMessage(java.lang.String)", messageID)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": boolOrTrue(raw)}, nil
}

func moveMessage(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	messageID, _ := values["messageId"].(string)
	target, _ := values["target"].(string)
	if messageID == "" || target == "" {
		return nil, dbxpluginsdk.NewError(-32602, "Missing message id or target destination")
	}
	raw, err := s.jmx.exec(destinationMBean(s, kind, name), "moveMessageTo(java.lang.String,java.lang.String)", messageID, target)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": boolOrTrue(raw)}, nil
}

func createDestination(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	operation := "addQueue(java.lang.String)"
	if kind == "Topic" {
		operation = "addTopic(java.lang.String)"
	}
	if _, err := s.jmx.exec(s.brokerMBean, operation, name); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": true}, nil
}

func deleteDestination(s *session, values map[string]any) (any, *dbxpluginsdk.PluginError) {
	name, kind, pluginError := destinationParams(values)
	if pluginError != nil {
		return nil, pluginError
	}
	operation := "removeQueue(java.lang.String)"
	if kind == "Topic" {
		operation = "removeTopic(java.lang.String)"
	}
	if _, err := s.jmx.exec(s.brokerMBean, operation, name); err != nil {
		return nil, dbxpluginsdk.NewError(-32001, err.Error())
	}
	return map[string]any{"success": true}, nil
}

func numberOrZero(raw json.RawMessage) any {
	var value any
	if json.Unmarshal(raw, &value) == nil && value != nil {
		return value
	}
	return 0
}

func boolOrTrue(raw json.RawMessage) any {
	var value bool
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	return true
}

func main() {
	// stdout is reserved for the JSON-RPC protocol; keep diagnostics on stderr.
	log.SetOutput(os.Stderr)
	metadata := dbxpluginsdk.Metadata{
		ID:           pluginID,
		Version:      resolveVersion(),
		Capabilities: []string{"connections"},
	}
	server := dbxpluginsdk.NewServer(metadata, &plugin{sessions: map[string]*session{}})
	if err := server.Serve(); err != nil {
		log.Fatal(err)
	}
}
