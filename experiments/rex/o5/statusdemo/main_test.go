package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// Check the driver's synchronization contract independently of Rex. The
// integration script checks the decoded records in a real terminal.
func TestPublication(t *testing.T) {
	for _, mode := range []string{"off", "flat", "tree"} {
		t.Run(mode, func(t *testing.T) {
			var wire bytes.Buffer
			r, err := reporter(mode, &wire)
			if err != nil {
				t.Fatal(err)
			}
			var observer tool.Observer
			if r != nil {
				observer = r
			}
			var steps []string
			err = demonstrate(observer, "publication", nil, func(id, label string) error {
				steps = append(steps, id)
				if label == "" || strings.ContainsAny(label, "\n\r\x1b") {
					t.Fatalf("unsafe checkpoint %q", label)
				}
				if id == "A0" && wire.Len() != 0 {
					t.Fatal("baseline already contains status")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			const want = "A0 A1 A2 A3 A4 B2 A5 B3 B4 B5 A6 A7 B6 A8 A9 B7 A10"
			if got := strings.Join(steps, " "); got != want {
				t.Fatalf("steps = %q, want %q", got, want)
			}
			text := wire.String()
			if (text == "") != (mode == "off") || strings.Contains(text, ":id=book/") != (mode == "tree") {
				t.Fatalf("unexpected status for %s: %q", mode, text)
			}
			if mode != "off" && strings.Count(text, "state=done") < 1 {
				t.Fatal("missing success report")
			}
		})
	}
}

func TestOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		want tool.Outcome
	}{
		{"success", 0, tool.Succeeded},
		{"failed", 1, tool.Failed},
		{"cancelled", 130, tool.Cancelled},
		{"timeout", 124, tool.TimedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var outcomes []tool.Outcome
			record := tool.ObserverFunc(func(e tool.Event) {
				if f, ok := e.Payload.(tool.Finished); ok && e.Parent == 0 {
					outcomes = append(outcomes, f.Outcome)
				}
			})
			result, code := outcomeFor(tc.name)
			err := demonstrate(record, "publication", result, func(string, string) error { return nil })
			if err != nil || code != tc.code || len(outcomes) != 1 || outcomes[0] != tc.want {
				t.Fatalf("code %d, root outcomes %v, demo error %v", code, outcomes, err)
			}
		})
	}
	if err, code := outcomeFor("invalid"); err == nil || code != 2 {
		t.Fatal("accepted invalid outcome")
	}
	if _, err := reporter("invalid", io.Discard); err == nil {
		t.Fatal("accepted invalid mode")
	}
}

func TestSiblings(t *testing.T) {
	var wire bytes.Buffer
	r, err := reporter("tree", &wire)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	var finished string
	err = demonstrate(r, "siblings", nil, func(id, label string) error {
		steps = append(steps, id)
		if id == "S5" {
			finished = wire.String()
		}
		return nil
	})
	if err != nil || strings.Join(steps, " ") != "A0 A1 S1 S2 S3 S4 S5 A10" {
		t.Fatalf("steps %v, error %v", steps, err)
	}
	if finished == "" || finished != wire.String() {
		t.Fatal("late child reports changed the final status")
	}
}

func TestGate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "A0.release")
	if err := waitForRelease(path, 0); err == nil {
		t.Fatal("missing release did not time out")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := waitForRelease(path, time.Second); err != nil {
		t.Fatal(err)
	}
	abort := errors.New("stop at checkpoint")
	for _, scenario := range []string{"publication", "siblings"} {
		var count int
		err := demonstrate(nil, scenario, nil, func(string, string) error {
			count++
			if count == 3 {
				return abort
			}
			return nil
		})
		if err != abort || count != 3 {
			t.Fatalf("%s: stopped at checkpoint %d with %v", scenario, count, err)
		}
	}
}
