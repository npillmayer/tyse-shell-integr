package stream_test

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/stream"
)

// A font finder keeps its local resources. The supervising Hugo adapter
// sees descriptions and can apply a preference to the current choices.
func ExampleNewPeer() {
	type font struct {
		id, source string
		open       func() string
	}
	fonts := []font{
		{"face-1", "System", func() string { return "system font" }},
		{"face-2", "Project", func() string { return "project font" }},
	}
	policy := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
		q, ok := r.Question.(tool.Selection)
		if ok && q.Key == "font.body" && q.Subject == "book" {
			for _, opt := range q.Options {
				if opt.ID == "face-2" {
					return tool.Selected(opt.ID), nil
				}
			}
		}
		return nil, tool.ErrUnhandled
	})

	a, b := net.Pipe()
	finder := stream.NewPeer(a, nil, stream.PlainJSON)
	defer finder.Close()
	supervisor := stream.NewPeer(b, policy, stream.PlainJSON)
	defer supervisor.Close()

	selected, err := tool.Choose(context.Background(), finder,
		tool.Prompt{Key: "font.body", Text: "Choose the body typeface", Subject: "book"},
		fonts, func(f font) tool.Option {
			return tool.Option{ID: f.id, Label: "Example Serif", Description: f.source}
		})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Opening", selected.open())
	// Output:
	// Opening project font
}

// A remote policy can settle one question and leave another for the
// caller's local picker. An explicit No ends the first delegation.
func ExamplePeer_policy() {
	offline := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
		if _, ok := r.Question.(tool.Confirmation); ok && r.Key() == "font.download" {
			return tool.Confirmed(false), nil
		}
		return nil, tool.ErrUnhandled
	})
	a, b := net.Pipe()
	child := stream.NewPeer(a, nil, stream.JSONRPC)
	defer child.Close()
	parent := stream.NewPeer(b, offline, stream.JSONRPC)
	defer parent.Close()

	picker := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
		fmt.Println("Asked locally", r.Key())
		return tool.Confirmed(true), nil // scripted Yes
	})
	ui := tool.Chain(child, picker)
	for _, q := range []tool.Prompt{
		{Key: "font.download", Text: "Download the font?"},
		{Key: "font.substitute", Text: "Use a substitute?"},
	} {
		yes, err := tool.Confirm(context.Background(), ui, q)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(q.Key, yes)
	}
	// Output:
	// font.download false
	// Asked locally font.substitute
	// font.substitute true
}

// A supervisor can explicitly defer a decision. The originating process
// recovers its own request and decides how to present or retain it.
func ExamplePeer_deferred() {
	reviewer := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
		return nil, &tool.InputRequired{Request: r}
	})
	a, b := net.Pipe()
	preview := stream.NewPeer(a, nil, stream.JSONRPC)
	defer preview.Close()
	supervisor := stream.NewPeer(b, reviewer, stream.JSONRPC)
	defer supervisor.Close()

	_, err := tool.Confirm(context.Background(), preview, tool.Prompt{
		Key: "preview.replace", Text: "Replace the published proof?", Subject: "proof-8.pdf",
	})
	var pending *tool.InputRequired
	if errors.As(err, &pending) {
		q := pending.Request.Question.(tool.Confirmation)
		fmt.Println("Review needed for", q.Subject)
	}
	// Output:
	// Review needed for proof-8.pdf
}
