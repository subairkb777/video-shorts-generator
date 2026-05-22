// Package llm defines the shared LLMClient interface and shared types.
package llm

import "context"

// Client is the interface that every LLM provider must implement.
type Client interface {
	// Complete sends [systemPrompt, userPrompt] to the model and returns the
	// raw text response. The caller is responsible for JSON parsing.
	Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error)
}
