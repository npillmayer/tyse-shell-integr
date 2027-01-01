package main

import (
	"errors"
	"reflect"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

const (
	testClient  = "client:project"
	testServer  = "unix:///tmp/r2 test/server.sock"
	systemReply = `{"outcome":"answered","answer":{"selected":"face-1"}}`
	unhandled   = `{"outcome":"unhandled"}`
)

// The real CLI gets one complete question per call. The test binary checks
// it against the R1 fixture on both routes, including any fallback.
func delegated(t *testing.T, reply string, fallback bool) tool.Interactor {
	t.Helper()
	picker := testPicker(t, systemReply)
	picker.Server = testServer
	t.Setenv("TYSE_R2_TEST_SERVER", testServer)
	t.Setenv("TYSE_R2_TEST_REPLY", reply)
	return providers(picker, testClient, fallback)
}

func checkOrder(t *testing.T, want string) {
	t.Helper()
	if got := callOrder(t); got != want {
		t.Fatalf("calls %q, want %q (S = supervisor, P = picker)", got, want)
	}
}

func checkChoice(t *testing.T, ui tool.Interactor, local string, index int, order string) {
	t.Helper()
	prompt, faces := fixture(t)
	want := faces[index]
	resource := want.open()
	got, err := choose(t.Context(), prompt, faces, local, ui)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || got.open() != resource {
		t.Fatalf("got %p, want original %s at %p", got, resource, want)
	}
	checkOrder(t, order)
}

func TestR2_15Project(t *testing.T) {
	checkChoice(t, delegated(t, projectReply, false), "", 1, "S")
}

func TestR2_16System(t *testing.T) {
	checkChoice(t, delegated(t, systemReply, false), "", 0, "S")
}

func TestR2_17LocalPreference(t *testing.T) {
	checkChoice(t, delegated(t, projectReply, true), "face-3", 2, "")
}

func TestR2_18UnavailableLocalPreference(t *testing.T) {
	checkChoice(t, delegated(t, projectReply, false), "face-99", 1, "S")
}

func TestR2_19InputRequired(t *testing.T) {
	prompt, faces := fixture(t)
	got, err := choose(t.Context(), prompt, faces, "", delegated(t, unhandled, false))
	var required *tool.InputRequired
	if got != nil || !errors.As(err, &required) {
		t.Fatalf("got %v, %v, want the unanswered question", got, err)
	}
	want := tool.Selection{Prompt: prompt}
	for _, f := range faces {
		want.Options = append(want.Options, f.option)
	}
	if !reflect.DeepEqual(required.Request.Question, want) {
		t.Fatalf("lost original selection: %#v", required.Request)
	}
	checkOrder(t, "S")
}

func TestR2_20ExplicitFallback(t *testing.T) {
	checkChoice(t, delegated(t, unhandled, true), "", 0, "SP")
	t.Run("dismissed", func(t *testing.T) {
		ui := delegated(t, unhandled, true)
		t.Setenv("TYSE_R1_TEST_REPLY", `{"outcome":"dismissed"}`)
		prompt, faces := fixture(t)
		got, err := choose(t.Context(), prompt, faces, "", ui)
		if got != nil || !errors.Is(err, tool.ErrDismissed) {
			t.Fatalf("got %v, %v, want dismissal", got, err)
		}
		checkOrder(t, "SP")
	})
}

func TestR2_21NoFallbackAfterAnswer(t *testing.T) {
	checkChoice(t, delegated(t, projectReply, true), "", 1, "S")
}

func TestR2_22Disconnected(t *testing.T) {
	checkTerminal(t, "disconnected", errProvider)
}

func TestR2_23UnofferedID(t *testing.T) {
	checkTerminal(t, `{"outcome":"answered","answer":{"selected":"face-99"}}`, tool.ErrInvalidAnswer)
}

func TestR2_24Malformed(t *testing.T) {
	for name, reply := range map[string]string{
		"truncated":           `{"outcome":`,
		"contradiction":       `{"outcome":"unhandled","answer":{"selected":"face-1"}}`,
		"null answer":         `{"outcome":"unhandled","answer":null}`,
		"failure reason":      `{"outcome":"unhandled","reason":"no_client"}`,
		"extra detail":        `{"outcome":"unhandled","detail":""}`,
		"two outcomes":        `{"outcome":"failed","outcome":"unhandled"}`,
		"raw client envelope": `{"performed_by":"client:project","result":{"outcome":"unhandled"}}`,
	} {
		t.Run(name, func(t *testing.T) { checkTerminal(t, reply, tool.ErrInvalidAnswer) })
	}
}

func checkTerminal(t *testing.T, reply string, want error) {
	t.Helper()
	prompt, faces := fixture(t)
	got, err := choose(t.Context(), prompt, faces, "", delegated(t, reply, true))
	if got != nil || !errors.Is(err, want) {
		t.Fatalf("got %v, %v, want no face and %v", got, err, want)
	}
	checkOrder(t, "S")
}

func TestR2_25Cancel(t *testing.T) {
	checkCancellation(t, delegated(t, "wait", true))
	checkOrder(t, "S")
}

func TestR2_26OriginalPicker(t *testing.T) {
	checkChoice(t, providers(testPicker(t, projectReply), "", false), "", 1, "P")
}

func TestDirectedDefaultServer(t *testing.T) {
	picker := testPicker(t, systemReply)
	t.Setenv("TYSE_R2_TEST_REPLY", projectReply)
	checkChoice(t, providers(picker, testClient, false), "", 1, "S")
}

func TestActionNames(t *testing.T) {
	for _, tc := range []struct{ client, action string }{
		{"", "tyse.font.select"}, {testClient, "tyse_pick_font"},
		{testClient, "select.lua"}, {"", "./select.lua"}, {testClient, "-e"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			picker := testPicker(t, systemReply)
			picker.ClientID, picker.Action = tc.client, tc.action
			expectFailure(t, picker, errProvider, "invalid action name")
			checkOrder(t, "")
		})
	}
}
