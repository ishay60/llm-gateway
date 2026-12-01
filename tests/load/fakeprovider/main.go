// Command fakeprovider is an OpenAI-compatible stand-in upstream for load tests.
// It never calls any real API. Point providers.openai.base_url at it (see ../config.loadtest.yaml).
//
// Behaviour is controlled by flags so a load run can inject the failure modes the gateway must
// survive: latency, jitter, 429s, 5xx, slow streams, and hangs.
//
//	go run ./tests/load/fakeprovider -addr 127.0.0.1:8099 -latency 300ms -jitter 200ms -p429 0.02 -p5xx 0.01
//
// This file is test harness, not gateway logic; it is complete so the load test is runnable.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync/atomic"
	"time"
)

var (
	addr         = flag.String("addr", "127.0.0.1:8099", "listen address")
	latency      = flag.Duration("latency", 300*time.Millisecond, "base latency before the first byte")
	jitter       = flag.Duration("jitter", 200*time.Millisecond, "uniform random extra latency [0, jitter)")
	p429         = flag.Float64("p429", 0, "probability of answering 429 with Retry-After: 1")
	p5xx         = flag.Float64("p5xx", 0, "probability of answering 503")
	pHang        = flag.Float64("phang", 0, "probability of never answering (until the client gives up)")
	chunks       = flag.Int("chunks", 20, "number of SSE content chunks for stream=true")
	chunkDelay   = flag.Duration("chunk-delay", 50*time.Millisecond, "delay between SSE chunks")
	promptToks   = flag.Int("prompt-tokens", 50, "prompt_tokens reported in usage")
	outputToks   = flag.Int("completion-tokens", 100, "completion_tokens reported in usage")
	requestsSeen atomic.Int64
)

type chatRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

func main() {
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", handleChat)
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"object":"list","data":[{"id":"fake-model","object":"model"}]}`)
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "requests_seen %d\n", requestsSeen.Load())
	})
	log.Printf("fakeprovider listening on %s (no real provider is called)", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	requestsSeen.Add(1)
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	roll := rand.Float64()
	switch {
	case roll < *pHang:
		<-r.Context().Done() // hold the connection until the gateway times out or cancels
		return
	case roll < *pHang+*p429:
		w.Header().Set("Retry-After", "1")
		writeErr(w, http.StatusTooManyRequests, "rate_limit exceeded (fake)")
		return
	case roll < *pHang+*p429+*p5xx:
		writeErr(w, http.StatusServiceUnavailable, "overloaded (fake)")
		return
	}

	d := *latency
	if *jitter > 0 {
		d += time.Duration(rand.Int63n(int64(*jitter)))
	}
	select {
	case <-time.After(d):
	case <-r.Context().Done():
		return
	}

	if req.Stream {
		stream(w, r, req.Model)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "fake-" + fmt.Sprint(time.Now().UnixNano()), "object": "chat.completion",
		"created": time.Now().Unix(), "model": req.Model,
		"choices": []map[string]any{{"index": 0, "finish_reason": "stop",
			"message": map[string]string{"role": "assistant", "content": "fake response"}}},
		"usage": map[string]int{"prompt_tokens": *promptToks, "completion_tokens": *outputToks,
			"total_tokens": *promptToks + *outputToks},
	})
}

func stream(w http.ResponseWriter, r *http.Request, model string) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "no flusher")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	id := "fake-" + fmt.Sprint(time.Now().UnixNano())
	for i := 0; i < *chunks; i++ {
		b, _ := json.Marshal(map[string]any{
			"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model,
			"choices": []map[string]any{{"index": 0, "delta": map[string]string{"content": "tok "}}},
		})
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return
		}
		fl.Flush()
		select {
		case <-time.After(*chunkDelay):
		case <-r.Context().Done():
			return
		}
	}
	// Final chunk with usage, modelled on OpenAI's stream_options.include_usage behaviour.
	// NOT VERIFIED against OpenAI docs in this session; see docs/real-traffic-plan.md "Not verified".
	b, _ := json.Marshal(map[string]any{
		"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model,
		"choices": []any{},
		"usage": map[string]int{"prompt_tokens": *promptToks, "completion_tokens": *chunks,
			"total_tokens": *promptToks + *chunks},
	})
	_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	fl.Flush()
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": msg, "type": "fake_error"}})
}
