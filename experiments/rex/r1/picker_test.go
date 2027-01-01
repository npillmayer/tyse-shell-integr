package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

const projectReply = `{"outcome":"answered","answer":{"selected":"face-2"}}`

// Re-execute the test binary as Rex so these tests exercise real argv, pipes,
// exit status and cancellation without a server or a graphical client.
func TestMain(m *testing.M) {
	if log := os.Getenv("TYSE_R1_TEST_CALLS"); log != "" {
		if err := fakeRex(log); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeRex(log string) error {
	want := []string{"--timeout", "60s"}
	server := os.Getenv("TYSE_R2_TEST_SERVER")
	directed := slices.Contains(os.Args, "-C")
	if server != "" || directed {
		want = append(want, "--autostart=false")
	}
	if server != "" {
		want = append(want, "-S", server)
	}
	route, action, reply := "P", "tyse_pick_font", os.Getenv("TYSE_R1_TEST_REPLY")
	if directed {
		want = append(want, "-C", testClient)
		route, action, reply = "S", "tyse.font.select", os.Getenv("TYSE_R2_TEST_REPLY")
	}
	want = append(want, "do", action, "--args", "-", "--json")
	if len(os.Args) == len(want)+1 && os.Args[4] == "tyse_missing_r1" {
		fmt.Println(projectReply) // Even plausible stdout is invalid on failure.
		return errors.New("unknown action tyse_missing_r1")
	}
	if !slices.Equal(os.Args[1:], want) {
		return fmt.Errorf("unexpected arguments %q", os.Args[1:])
	}

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	var got, fixture any
	if json.Unmarshal(input, &got) != nil || json.Unmarshal(candidatesJSON, &fixture) != nil || !reflect.DeepEqual(got, fixture) {
		return fmt.Errorf("unexpected selection %s", input)
	}

	// One byte per request (supervisor or picker), after consuming stdin.
	f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(route)
	if closeErr := f.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}

	if reply == "disconnected" {
		fmt.Println(`{"outcome":"unhandled"}`) // Nonzero exit must win.
		return errors.New("client not found")
	}
	if reply == "wait" {
		time.Sleep(15 * time.Second)
		return errors.New("test CLI was never cancelled")
	}
	fmt.Fprintln(os.Stderr, "Rex diagnostic")
	fmt.Fprintln(os.Stdout, reply)
	return nil
}

func testPicker(t *testing.T, reply string) RexPicker {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TYSE_R1_TEST_CALLS", filepath.Join(t.TempDir(), "calls"))
	t.Setenv("TYSE_R1_TEST_REPLY", reply)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	return RexPicker{Executable: exe, Action: "tyse_pick_font"}
}

func callOrder(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(os.Getenv("TYSE_R1_TEST_CALLS"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

func calls(t *testing.T) int {
	t.Helper()
	return len(callOrder(t))
}

func fixture(t *testing.T) (tool.Prompt, []*face) {
	t.Helper()
	prompt, faces, err := candidates()
	if err != nil {
		t.Fatal(err)
	}
	return prompt, faces
}

func TestR1_11OriginalResource(t *testing.T) {
	prompt, faces := fixture(t)
	picker := testPicker(t, `{
		"answer": {"selected": "face-2"},
		"outcome": "answered"
	}`)
	got, err := choose(t.Context(), prompt, faces, "", picker)
	if err != nil || got != faces[1] || got.open() != "Example Serif (Project)" {
		t.Fatalf("want original Project face, got %p, %v", got, err)
	}
}

func TestR1_12MatchingPreference(t *testing.T) {
	prompt, faces := fixture(t)
	picker := testPicker(t, projectReply)
	got, err := choose(t.Context(), prompt, faces, "face-3", picker)
	if err != nil || got != faces[2] || calls(t) != 0 {
		t.Fatalf("want face-3 without Rex, got %p, %v, %d calls", got, err, calls(t))
	}
}

func TestR1_13UnavailablePreference(t *testing.T) {
	prompt, faces := fixture(t)
	picker := testPicker(t, projectReply)
	got, err := choose(t.Context(), prompt, faces, "face-99", picker)
	if err != nil || got != faces[1] || calls(t) != 1 {
		t.Fatalf("want face-2 via one Rex call, got %p, %v, %d calls", got, err, calls(t))
	}
}

// Use a later handler to detect accidental delegation after an error.
func expectFailure(t *testing.T, picker RexPicker, want error, detail string) {
	t.Helper()
	prompt, faces := fixture(t)
	fallback := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
		t.Fatal("unexpected fallback prompt")
		return nil, tool.ErrUnhandled
	})
	got, err := choose(t.Context(), prompt, faces, "", tool.Chain(picker, fallback))
	if got != nil || !errors.Is(err, want) || !strings.Contains(err.Error(), detail) {
		t.Fatalf("got %v, %v, want no face and %v containing %q", got, err, want, detail)
	}
}

func TestR1_14Dismissed(t *testing.T) {
	expectFailure(t, testPicker(t, `{"outcome":"dismissed"}`), tool.ErrDismissed, "")
	if n := calls(t); n != 1 {
		t.Fatalf("got %d calls, want 1", n)
	}
}

func TestR1_15ProviderFailure(t *testing.T) {
	t.Run("missing executable", func(t *testing.T) {
		picker := RexPicker{Executable: filepath.Join(t.TempDir(), "missing-rex"), Action: "tyse_pick_font"}
		expectFailure(t, picker, errProvider, "missing-rex")
	})
	t.Run("missing action", func(t *testing.T) {
		picker := testPicker(t, projectReply)
		picker.Action = "tyse_missing_r1"
		expectFailure(t, picker, errProvider, "unknown action tyse_missing_r1")
	})
}

func TestR1_16InvalidAnswer(t *testing.T) {
	for name, reply := range map[string]string{
		"malformed":          `{"outcome":`,
		"unknown ID":         `{"outcome":"answered","answer":{"selected":"face-99"}}`,
		"missing answer":     `{"outcome":"answered"}`,
		"empty ID":           `{"outcome":"answered","answer":{"selected":""}}`,
		"duplicate ID":       `{"outcome":"answered","answer":{"selected":"face-1","selected":"face-2"}}`,
		"duplicate outcome":  `{"outcome":"dismissed","outcome":"answered","answer":{"selected":"face-2"}}`,
		"wrong ID type":      `{"outcome":"answered","answer":{"selected":2}}`,
		"null answer":        `{"outcome":"answered","answer":null}`,
		"ambiguous success":  `{"outcome":"answered","answer":{"selected":"face-2"},"reason":"no_client"}`,
		"extra field":        `{"outcome":"answered","answer":{"selected":"face-2","confirmed":false}}`,
		"wrong kind":         `{"outcome":"answered","answer":{"confirmed":true}}`,
		"conflicting fields": `{"outcome":"dismissed","answer":{"selected":"face-2"}}`,
		"unknown outcome":    `{"outcome":"unknown"}`,
		"extra output":       projectReply + "\n" + projectReply,
	} {
		t.Run(name, func(t *testing.T) {
			expectFailure(t, testPicker(t, reply), tool.ErrInvalidAnswer, "")
		})
	}
}

func TestR1_17CancelWhileWaiting(t *testing.T) {
	checkCancellation(t, testPicker(t, "wait"))
}

func checkCancellation(t *testing.T, picker tool.Interactor) {
	t.Helper()
	prompt, faces := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		got, err := choose(ctx, prompt, faces, "", picker)
		if got != nil {
			err = fmt.Errorf("unexpected selection %s", got.option.ID)
		}
		done <- err
	}()

	// Wait until the child has read the complete question before cancelling.
	started := time.After(5 * time.Second)
	for calls(t) == 0 {
		select {
		case err := <-done:
			t.Fatalf("returned before cancellation: %v", err)
		case <-started:
			t.Fatal("test CLI did not receive the question")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("caller still waiting after cancellation")
	}
}

func TestOtherPickerOutcomes(t *testing.T) {
	for _, tc := range []struct {
		reply  string
		want   error
		detail string
	}{
		{`{"outcome":"timeout"}`, context.DeadlineExceeded, "timeout"},
		{`{"outcome":"unavailable","reason":"no_client"}`, errProvider, "no_client"},
		{`{"outcome":"unsupported"}`, errProvider, "unsupported"},
		{`{"outcome":"busy"}`, errProvider, "busy"},
		{`{"outcome":"failed","reason":"ui_error","detail":"no window"}`, errProvider, "no window"},
	} {
		t.Run(tc.detail, func(t *testing.T) {
			expectFailure(t, testPicker(t, tc.reply), tc.want, tc.detail)
		})
	}
}

func TestConfirmationPassesThrough(t *testing.T) {
	picker := testPicker(t, projectReply)
	answer, err := picker.Ask(t.Context(), tool.Request{Question: tool.Confirmation{}})
	if answer != nil || err != tool.ErrUnhandled || calls(t) != 0 {
		t.Fatalf("want unhandled without Rex, got %v, %v, %d calls", answer, err, calls(t))
	}
}
