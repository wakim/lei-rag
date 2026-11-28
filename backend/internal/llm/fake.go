package llm

import (
	"context"
	"fmt"
)

// FakeChatStreamer is a deterministic ChatStreamer for unit tests. Tokens are
// delivered in order and every call records its request for assertions.
type FakeChatStreamer struct {
	Tokens           []string
	CompleteText     string
	Usage            Usage
	StreamErr        error
	CompleteErr      error
	StreamRequests   []ChatRequest
	CompleteRequests []ChatRequest
}

var _ ChatStreamer = (*FakeChatStreamer)(nil)

// Stream delivers the configured tokens without network or database access.
func (f *FakeChatStreamer) Stream(ctx context.Context, req ChatRequest, onToken func(string) error) (Usage, error) {
	if err := ctx.Err(); err != nil {
		return Usage{}, err
	}
	f.StreamRequests = append(f.StreamRequests, req)
	if f.StreamErr != nil {
		return f.Usage, f.StreamErr
	}
	if onToken == nil {
		return Usage{}, fmt.Errorf("chat token callback is nil")
	}
	for _, token := range f.Tokens {
		if err := ctx.Err(); err != nil {
			return f.Usage, err
		}
		if token == "" {
			continue
		}
		if err := onToken(token); err != nil {
			return f.Usage, err
		}
	}
	return f.Usage, nil
}

// Complete returns the configured text without network or database access.
func (f *FakeChatStreamer) Complete(ctx context.Context, req ChatRequest) (string, Usage, error) {
	if err := ctx.Err(); err != nil {
		return "", Usage{}, err
	}
	f.CompleteRequests = append(f.CompleteRequests, req)
	if f.CompleteErr != nil {
		return "", f.Usage, f.CompleteErr
	}
	return f.CompleteText, f.Usage, nil
}
