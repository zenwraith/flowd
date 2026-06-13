// Package pubsub is the Pub/Sub adapter for the async Queue port.
//
// Publisher implements ports.Queue: the webhook pipeline (L4) publishes
// SystemMessage events to a topic. PushHandler is the consumer side: an HTTP
// handler that decodes Pub/Sub push envelopes and runs the auto-reply engine
// (L5–L7). See docs/01-architecture.md §5.
package pubsub

import (
	"context"
	"encoding/json"

	gcppubsub "cloud.google.com/go/pubsub"

	"github.com/zenwraith/flowd/internal/domain"
	"github.com/zenwraith/flowd/internal/ports"
)

// Publisher publishes inbound SystemMessages to a Pub/Sub topic.
type Publisher struct {
	topic *gcppubsub.Topic
}

var _ ports.Queue = (*Publisher)(nil)

// NewPublisher builds a Publisher for the given topic id (not the full
// resource name — just the id; the client knows the project).
func NewPublisher(cli *gcppubsub.Client, topicID string) *Publisher {
	return &Publisher{topic: cli.Topic(topicID)}
}

// PublishInbound serialises the message as JSON and publishes it.
func (p *Publisher) PublishInbound(ctx context.Context, msg domain.SystemMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	res := p.topic.Publish(ctx, &gcppubsub.Message{Data: data})
	_, err = res.Get(ctx)
	return err
}

// Stop flushes pending publishes and releases the topic.
func (p *Publisher) Stop() { p.topic.Stop() }
