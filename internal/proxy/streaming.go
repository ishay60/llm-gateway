package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/ishaymac/llm-gateway/internal/providers"
)

// StreamWriter handles writing SSE streams
type StreamWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

// NewStreamWriter creates a new stream writer
func NewStreamWriter(w http.ResponseWriter) (*StreamWriter, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming not supported")
	}

	// Set headers for SSE
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	return &StreamWriter{
		w:       w,
		flusher: flusher,
	}, nil
}

// WriteChunk writes a streaming chunk
func (sw *StreamWriter) WriteChunk(chunk *providers.ChatCompletionChunk) error {
	data, err := json.Marshal(chunk)
	if err != nil {
		return err
	}

	// Write SSE format
	_, err = fmt.Fprintf(sw.w, "data: %s\n\n", data)
	if err != nil {
		return err
	}

	sw.flusher.Flush()
	return nil
}

// WriteError writes an error in SSE format
func (sw *StreamWriter) WriteError(err error) error {
	errData := map[string]interface{}{
		"error": map[string]interface{}{
			"message": err.Error(),
			"type":    "gateway_error",
		},
	}

	data, _ := json.Marshal(errData)
	_, writeErr := fmt.Fprintf(sw.w, "data: %s\n\n", data)
	if writeErr != nil {
		return writeErr
	}

	sw.flusher.Flush()
	return nil
}

// WriteDone writes the done marker
func (sw *StreamWriter) WriteDone() error {
	_, err := fmt.Fprintf(sw.w, "data: [DONE]\n\n")
	if err != nil {
		return err
	}
	sw.flusher.Flush()
	return nil
}

// StreamFromProvider streams responses from a provider stream
func StreamFromProvider(stream providers.ChatCompletionStream, sw *StreamWriter) error {
	defer stream.Close()

	for {
		chunk, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				return sw.WriteDone()
			}
			return err
		}

		if err := sw.WriteChunk(chunk); err != nil {
			return err
		}
	}
}

// ConvertToOpenAIFormat converts a chunk to OpenAI streaming format
func ConvertToOpenAIFormat(chunk *providers.ChatCompletionChunk) map[string]interface{} {
	choices := make([]map[string]interface{}, len(chunk.Choices))
	for i, c := range chunk.Choices {
		choice := map[string]interface{}{
			"index": c.Index,
			"delta": map[string]interface{}{},
		}

		if c.Delta.Role != "" {
			choice["delta"].(map[string]interface{})["role"] = c.Delta.Role
		}
		if c.Delta.Content != "" {
			choice["delta"].(map[string]interface{})["content"] = c.Delta.Content
		}
		if c.FinishReason != "" {
			choice["finish_reason"] = c.FinishReason
		}

		choices[i] = choice
	}

	return map[string]interface{}{
		"id":      chunk.ID,
		"object":  "chat.completion.chunk",
		"created": chunk.Created,
		"model":   chunk.Model,
		"choices": choices,
	}
}
