package tool_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// A font finder keeps its resources while the picker sees only descriptions.
func ExampleChoose() {
	type font struct {
		id, family, source string
		open               func() string
	}
	fonts := []font{
		{"face-1", "Example Serif", "System", func() string { return "system resource" }},
		{"face-2", "Example Serif", "Project", func() string { return "project resource" }},
	}

	// Stand in for a user selecting the second row.
	picker := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		q, ok := req.Question.(tool.Selection)
		if !ok || len(q.Options) < 2 {
			return nil, tool.ErrUnhandled
		}
		fmt.Println(q.Text)
		for _, row := range q.Options {
			fmt.Printf("%s (%s)\n", row.Label, row.Description)
		}
		return tool.Selected(q.Options[1].ID), nil
	})

	selected, err := tool.Choose(context.Background(), picker,
		tool.Prompt{Key: "font.body", Text: "Choose the body typeface"},
		fonts, func(f font) tool.Option {
			return tool.Option{ID: f.id, Label: f.family, Description: f.source}
		})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("Opening", selected.open())
	// Output:
	// Choose the body typeface
	// Example Serif (System)
	// Example Serif (Project)
	// Opening project resource
}

// A project forbids font downloads. The user can still decide whether to
// use a local substitute. Only the second question reaches the user.
func ExampleChain() {
	offline := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		if _, ok := req.Question.(tool.Confirmation); ok && req.Key() == "font.download" {
			return tool.Confirmed(false), nil
		}
		return nil, tool.ErrUnhandled
	})
	user := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		q, ok := req.Question.(tool.Confirmation)
		if !ok {
			return nil, tool.ErrUnhandled
		}
		fmt.Println(q.Text)
		return tool.Confirmed(true), nil // scripted Yes
	})

	ui := tool.Chain(offline, user)
	for _, prompt := range []tool.Prompt{
		{Key: "font.download", Text: "Download the requested font?", Subject: "face-2"},
		{Key: "font.substitute", Text: "Use the local substitute?", Subject: "face-1"},
	} {
		yes, err := tool.Confirm(context.Background(), ui, prompt)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(prompt.Key, yes)
	}
	// Output:
	// font.download false
	// Use the local substitute?
	// font.substitute true
}

// TySE can distinguish a dismissed overwrite prompt from an explicit No.
func ExampleConfirm() {
	ui := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
		return nil, tool.ErrDismissed // the user closed the dialog
	})
	replace, err := tool.Confirm(context.Background(), ui, tool.Prompt{
		Key: "pdf.replace", Text: "Replace the existing proof?", Subject: "proof.pdf",
	})
	switch {
	case errors.Is(err, tool.ErrDismissed):
		fmt.Println("Prompt dismissed. Leaving the proof untouched.")
	case err != nil:
		fmt.Println(err)
	case replace:
		fmt.Println("Replace the proof.")
	default:
		fmt.Println("Keep the existing proof.")
	}
	// Output:
	// Prompt dismissed. Leaving the proof untouched.
}

// A preview controller running without a UI can tell its caller exactly
// which decision is pending, without choosing a default revision.
func ExampleInputRequired() {
	revision, err := tool.Choose(context.Background(), nil,
		tool.Prompt{Key: "preview.revision", Text: "Which proof should open?", Subject: "book"},
		[]string{"proof-7", "proof-8"}, func(id string) tool.Option {
			return tool.Option{ID: id, Label: id + ".pdf"}
		})

	var pending *tool.InputRequired
	switch {
	case errors.As(err, &pending):
		fmt.Println(pending.Request.Key())
		q := pending.Request.Question.(tool.Selection)
		fmt.Println(q.Text)
		for _, opt := range q.Options {
			fmt.Println(opt.Label)
		}
	case err != nil:
		fmt.Println(err)
	default:
		fmt.Println("Opening", revision)
	}
	// Output:
	// preview.revision
	// Which proof should open?
	// proof-7.pdf
	// proof-8.pdf
}
