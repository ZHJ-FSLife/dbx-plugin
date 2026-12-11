package main

import (
	"encoding/json"
	"log"
	"os"
	"sync"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

const pluginID = "com.zhjfs.apiload"

type plugin struct {
	mutex sync.Mutex
	run   *runner
}

func (plugin *plugin) Handle(
	_ dbxpluginsdk.RequestContext,
	method string,
	params json.RawMessage,
	emitter *dbxpluginsdk.Emitter,
) (any, *dbxpluginsdk.PluginError) {
	switch method {
	case "apiload/start":
		return plugin.start(params, emitter)
	case "apiload/stop":
		return plugin.stop()
	case "apiload/status":
		return plugin.status()
	case "apiload/ping":
		return map[string]any{"ok": true, "plugin": pluginID, "language": "go"}, nil
	default:
		return nil, dbxpluginsdk.MethodNotFound(method)
	}
}

func (plugin *plugin) start(params json.RawMessage, emitter *dbxpluginsdk.Emitter) (any, *dbxpluginsdk.PluginError) {
	var start startParams
	if err := json.Unmarshal(params, &start); err != nil {
		return nil, dbxpluginsdk.NewError(-32602, "Invalid start params: "+err.Error())
	}
	var emit func(method string, payload any)
	if emitter != nil {
		emit = func(eventMethod string, payload any) {
			if pluginError := emitter.Event(eventMethod, payload); pluginError != nil {
				log.Printf("emit %s: %s", eventMethod, pluginError.Message)
			}
		}
	}
	runner, err := newRunner(start, emit)
	if err != nil {
		return nil, dbxpluginsdk.NewError(-32602, err.Error())
	}

	plugin.mutex.Lock()
	if plugin.run != nil {
		select {
		case <-plugin.run.done:
			// previous run finished; replace it
		default:
			plugin.mutex.Unlock()
			return nil, dbxpluginsdk.NewError(-32000, "A load test is already running")
		}
	}
	plugin.run = runner
	plugin.mutex.Unlock()

	go runner.run()
	go func() {
		<-runner.done
		plugin.mutex.Lock()
		if plugin.run == runner {
			plugin.run = nil
		}
		plugin.mutex.Unlock()
	}()
	return map[string]any{"runId": runner.runID}, nil
}

func (plugin *plugin) stop() (any, *dbxpluginsdk.PluginError) {
	plugin.mutex.Lock()
	runner := plugin.run
	plugin.mutex.Unlock()
	if runner == nil {
		return nil, dbxpluginsdk.NewError(-32000, "No load test is running")
	}
	runner.cancel()
	return map[string]any{"stopping": true}, nil
}

func (plugin *plugin) status() (any, *dbxpluginsdk.PluginError) {
	plugin.mutex.Lock()
	runner := plugin.run
	plugin.mutex.Unlock()
	if runner == nil {
		return map[string]any{"running": false}, nil
	}
	return map[string]any{"running": true, "runId": runner.runID, "tick": runner.statusSnapshot()}, nil
}

func main() {
	// stdout is reserved for the JSON-RPC protocol; keep diagnostics on stderr.
	log.SetOutput(os.Stderr)
	metadata := dbxpluginsdk.Metadata{
		ID:      pluginID,
		Version: resolveVersion(),
	}
	server := dbxpluginsdk.NewServer(metadata, &plugin{})
	if err := server.Serve(); err != nil {
		log.Fatal(err)
	}
}
