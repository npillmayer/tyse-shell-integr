// Simulate fontfind selection for the Rex experiments with four local resources.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

//go:embed candidates.json
var candidatesJSON []byte

// The opener stands in for a local font resource that cannot cross the CLI.
type face struct {
	option tool.Option
	open   func() string
}

func candidates() (tool.Prompt, []*face, error) {
	var q question
	if err := json.Unmarshal(candidatesJSON, &q); err != nil {
		return tool.Prompt{}, nil, fmt.Errorf("candidates.json: %w", err)
	}
	faces := make([]*face, len(q.Options))
	for i, opt := range q.Options {
		faces[i] = &face{
			option: tool.Option(opt),
			open:   func() string { return fmt.Sprintf("%s (%s)", opt.Label, opt.Description) },
		}
	}
	return tool.Prompt{Key: q.Key, Text: q.Text, Subject: q.Subject}, faces, nil
}

func choose(ctx context.Context, prompt tool.Prompt, faces []*face, preferred string, ui tool.Interactor) (*face, error) {
	policy := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		q, ok := req.Question.(tool.Selection)
		if ok && q.Key == "font.body" && q.Subject == "book" {
			for _, opt := range q.Options {
				if opt.ID == preferred {
					return tool.Selected(opt.ID), nil
				}
			}
		}
		return nil, tool.ErrUnhandled
	})
	return tool.Choose(ctx, tool.Chain(policy, ui), prompt, faces,
		func(f *face) tool.Option { return f.option })
}

// Keep R1.B's picker when no supervisor is configured. With a supervisor,
// only an explicit delegation decision can lead to the optional picker.
func providers(picker RexPicker, clientID string, fallback bool) tool.Interactor {
	if clientID == "" {
		return picker
	}
	supervisor := picker
	supervisor.ClientID = clientID
	supervisor.Action = fontAction
	if fallback {
		return tool.Chain(supervisor, picker)
	}
	return supervisor
}

func run() error {
	var picker RexPicker
	flag.StringVar(&picker.Executable, "rex", "rex", "Rex executable name or path")
	flag.StringVar(&picker.Server, "server", "", "Rex server address for both actions")
	flag.StringVar(&picker.Action, "action", "tyse_pick_font", "configured native picker action")
	client := flag.String("client", "", "Rex client ID of a running tyse.font.select supervisor")
	fallback := flag.Bool("fallback-picker", false, "ask the native picker if the supervisor returns unhandled")
	preferred := flag.String("prefer", "", "local font ID to try before asking Rex")
	asJSON := flag.Bool("json", false, "write the selected font ID as a JSON object")
	cancelAfter := flag.Duration("cancel-after", 0, "cancel the Go call after this duration, e.g. 3s (0 disables)")
	flag.Parse()
	if flag.NArg() != 0 || *cancelAfter < 0 {
		return fmt.Errorf("expected flags only and a nonnegative -cancel-after duration")
	}

	prompt, faces, err := candidates()
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *cancelAfter > 0 {
		timer := time.AfterFunc(*cancelAfter, cancel)
		defer timer.Stop()
	}
	selected, err := choose(ctx, prompt, faces, *preferred, providers(picker, *client, *fallback))
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(map[string]string{"selected": selected.option.ID})
	}
	_, err = fmt.Printf("%s  %s\n", selected.option.ID, selected.open())
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
