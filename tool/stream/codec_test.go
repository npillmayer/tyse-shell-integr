package stream

import (
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// Compare just the envelopes with the same payload and ID. Include both
// newline delimiters in the wire sizes. No pipe or goroutine scheduling.
func BenchmarkCodec(b *testing.B) {
	for _, c := range []struct {
		name  string
		codec codec
	}{{"plain", plainJSON{}}, {"rpc", jsonRPC{}}} {
		for _, tc := range []struct {
			name string
			q    tool.Question
			a    tool.Answer
		}{
			{"confirmation", tool.Confirmation{Prompt: tool.Prompt{Key: "font.download", Text: "Download this face?", Subject: "face-2"}}, tool.Confirmed(false)},
			{"selection", tool.Selection{
				Prompt: tool.Prompt{Key: "font.body", Text: "Choose the body typeface", Subject: "book"},
				Options: []tool.Option{
					{ID: "face-1", Label: "Example Serif", Description: "System"},
					{ID: "face-2", Label: "Example Serif", Description: "Project"},
				},
			}, tool.Selected("face-2")},
		} {
			b.Run(c.name+"/"+tc.name, func(b *testing.B) {
				ask := message{id: "q-1", ask: true, req: tool.Request{Question: tc.q}}
				reply := message{id: "q-1", answer: tc.a}
				var requestBytes, replyBytes int
				for b.Loop() {
					req, err := c.codec.encode(ask)
					if err != nil {
						b.Fatal(err)
					}
					m, err := c.codec.decode(req)
					if err != nil || m.err != nil || !m.ask {
						b.Fatal("bad request", err, m.err)
					}
					res, err := c.codec.encode(reply)
					if err != nil {
						b.Fatal(err)
					}
					r, err := c.codec.decode(res)
					if err != nil || r.err != nil || r.answer != tc.a {
						b.Fatal("bad reply", err, r.err)
					}
					requestBytes, replyBytes = len(req)+1, len(res)+1
				}
				b.ReportMetric(float64(requestBytes), "request-B")
				b.ReportMetric(float64(replyBytes), "reply-B")
			})
		}
	}
}
