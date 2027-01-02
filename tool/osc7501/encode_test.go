package osc7501_test

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

func newReporter(t *testing.T, w io.Writer, app string) *osc7501.Reporter {
	t.Helper()
	r, err := osc7501.NewReporter(w, app)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func check(t *testing.T, out *bytes.Buffer, want ...string) {
	t.Helper()
	if got := reports(out.String()); !slices.Equal(got, want) {
		t.Fatalf("reports = %q, want %q", got, want)
	}
}

func TestEncoding(t *testing.T) {
	t.Run("O4.A1_minimal", func(t *testing.T) {
		var out bytes.Buffer
		r := newReporter(t, &out, "tyse")
		if out.Len() != 0 {
			t.Fatal("constructor wrote to the terminal")
		}
		op := tool.Start(r, "Build")
		const want = "\x1b]7501;state=working:app=tyse:msg=QnVpbGQ=\x1b\\"
		if out.String() != want {
			t.Fatalf("wire = %q, want %q", out.String(), want)
		}
		op.Finish(nil)
	})

	t.Run("O4.A2_unicode", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Überprüfung: 本 📖")
		op.Phase("paint", "Schriftgröße = 12 pt")
		op.Finish(nil)
		check(t, &out, "working:app=tyse Überprüfung: 本 📖",
			"working:app=tyse Schriftgröße = 12 pt", "done:app=tyse Überprüfung: 本 📖 completed")
	})

	t.Run("O4.A3_single_line", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "A\nB\tC\rD")
		op.Phase("unsafe", "x\x00y\x07z\x1b]7501;state=done\x7f!\u009c?\u2028a\u2029b\xff")
		op.Count(1, "page\nprinted")
		op.Finish(nil)
		const phase = "working:app=tyse x y z ]7501;state=done ! ? a b�"
		check(t, &out, "working:app=tyse A B C D", phase, phase+" — 1 page printed",
			"done:app=tyse A B C D completed")
	})

	t.Run("O4.A4_message_limit", func(t *testing.T) {
		var out bytes.Buffer
		app := strings.Repeat("a", 32)
		op := tool.Start(newReporter(t, &out, app), "Test")
		prefix := strings.Repeat("x", 2046)
		op.Phase("exact", prefix+"é")
		op.Progress(1, 1, "page")
		op.Phase("overflow", prefix+"本"+strings.Repeat("y", 4000))
		op.Finish(nil)
		check(t, &out, "working:app="+app+" Test", "working:app="+app+" "+prefix+"é",
			"working:app="+app+":progress=100 "+prefix+"é", "working:app="+app+" "+prefix,
			"done:app="+app+" Test completed")
	})

	t.Run("O4.A4_preserve_count_and_outcome", func(t *testing.T) {
		var out bytes.Buffer
		label := strings.Repeat("本", 682)
		op := tool.Start(newReporter(t, &out, "tyse"), label)
		op.Count(7, "pages")
		op.Count(8, strings.Repeat("x", 3000))
		op.Finish(nil)
		check(t, &out, "working:app=tyse "+label,
			"working:app=tyse "+strings.Repeat("本", 678)+" — 7 pages",
			"working:app=tyse — 8 "+strings.Repeat("x", 2048-len("— 8 ")),
			"done:app=tyse "+strings.Repeat("本", 679)+" completed")
	})

	t.Run("O4.A5_constructor", func(t *testing.T) {
		for _, app := range []string{"", "t:y", "a/b", "ty se", "tysé", "app=tyse", "tyse\n", strings.Repeat("a", 33)} {
			if _, err := osc7501.NewReporter(io.Discard, app); err == nil {
				t.Errorf("accepted app %q", app)
			}
		}
		newReporter(t, io.Discard, "A_z.0+-")
		if _, err := osc7501.NewReporter(nil, "tyse"); err == nil {
			t.Error("accepted a nil writer")
		}
	})

	t.Run("O4.A6_zero_progress", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Paint")
		op.Progress(0, 10, "pages")
		op.Finish(nil)
		check(t, &out, "working:app=tyse Paint", "working:app=tyse:progress=0 Paint", "done:app=tyse Paint completed")
	})

	t.Run("O4.A7_complete_records", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse-hugo"), "Build")
		op.Phase("render", "Rendering")
		op.Progress(1, 2, "pages")
		op.Finish(nil)
		check(t, &out, "working:app=tyse-hugo Build", "working:app=tyse-hugo Rendering",
			"working:app=tyse-hugo:progress=50 Rendering", "done:app=tyse-hugo Build completed")
	})
}
