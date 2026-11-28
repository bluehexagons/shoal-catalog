package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"syscall/js"

	"github.com/bluehexagons/shoal-catalog/internal/app"
)

func main() {
	handler, err := app.OpenBrowser("/data", os.Getenv("PUBLIC_URL"))
	if err != nil {
		js.Global().Call("shoalReady", err.Error())
		return
	}
	dispatch := js.FuncOf(func(_ js.Value, args []js.Value) any {
		go serve(handler, args[0], args[1])
		return nil
	})
	defer dispatch.Release()
	js.Global().Call("shoalReady", "", dispatch)
	select {}
}

func serve(handler http.Handler, input, output js.Value) {
	array := input.Get("body")
	body := make([]byte, array.Get("byteLength").Int())
	js.CopyBytesToGo(body, array)
	path := input.Get("path").String()
	method := input.Get("method").String()
	r, err := http.NewRequest(method, path, bytes.NewReader(body))
	response := &workerResponse{header: make(http.Header), output: output}
	if err != nil || !strings.HasPrefix(path, "/api/") || r.URL.IsAbs() || r.URL.Host != "" {
		http.Error(response, "invalid local request", http.StatusBadRequest)
	} else {
		headers := input.Get("headers")
		for i := range headers.Length() {
			pair := headers.Index(i)
			r.Header.Add(pair.Index(0).String(), pair.Index(1).String())
		}
		handler.ServeHTTP(response, r)
	}
	if response.status == 0 {
		response.WriteHeader(http.StatusOK)
	}
	output.Call("finish")
}

type workerResponse struct {
	header http.Header
	status int
	output js.Value
}

func (w *workerResponse) Header() http.Header { return w.header }

func (w *workerResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	headers := make([]any, 0, len(w.header))
	for name, values := range w.header {
		for _, value := range values {
			headers = append(headers, []any{name, value})
		}
	}
	w.output.Call("start", status, headers)
}

func (w *workerResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	buffer := js.Global().Get("Uint8Array").New(len(data))
	n := js.CopyBytesToJS(buffer, data)
	w.output.Call("write", buffer)
	return n, nil
}
