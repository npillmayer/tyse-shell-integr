package tool_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

func TestReportingDiagnostics(t *testing.T) {
	info := tool.Diagnostic{Severity: tool.SeverityInfo, Code: "font.reused", Message: "Reusing approved fonts"}
	warning := tool.Diagnostic{Severity: tool.SeverityWarning, Code: "layout.overflow", Message: "Text overflows the frame"}

	for _, tc := range []struct {
		name       string
		diagnostic tool.Diagnostic
	}{
		{"O3.1_information", info},
		{"O3.3_location", tool.Diagnostic{
			Severity: tool.SeverityWarning, Code: "css.unsupported", Message: "Unsupported property",
			Location: tool.Location{Source: "book.css", Line: 42, Column: 5},
		}},
		{"O3.4_advice", tool.Diagnostic{
			Severity: tool.SeverityError, Code: "font.no-match", Message: "Missing font",
			Advice: "Check the catalog.",
		}},
		{"O3.5_optional_fields_empty", warning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			op := tool.Start(&log, "prepare")
			op.Diagnostic(tc.diagnostic)
			op.Finish(nil)
			log.check(t, tool.Started{Name: "prepare"}, tc.diagnostic, tool.Finished{Outcome: tool.Succeeded})
		})
	}

	t.Run("O3.2_current_phase", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "typeset")
		input := warning
		input.Phase = "stale"
		op.Diagnostic(input)
		op.Phase("paginate", "Paginating")
		op.Diagnostic(input)
		op.Finish(nil)
		during := warning
		during.Phase = "paginate"
		log.check(t, tool.Started{Name: "typeset"}, warning,
			tool.PhaseChanged{Key: "paginate", Message: "Paginating"}, during,
			tool.Finished{Outcome: tool.Succeeded})
		if input.Phase != "stale" {
			t.Fatal("reporting changed the caller's diagnostic")
		}
	})

	t.Run("O3.6_recover_after_error", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "find")
		d := tool.Diagnostic{Severity: tool.SeverityError, Code: "catalog.offline", Message: "Catalog unavailable"}
		op.Diagnostic(d)
		op.Count(1, "local matches")
		op.Finish(nil)
		log.check(t, tool.Started{Name: "find"}, d, tool.Progress{Done: 1, Unit: "local matches"},
			tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O3.7_no_implicit_diagnostic", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "build")
		op.Finish(errors.New("private failure details"))
		log.check(t, tool.Started{Name: "build"}, tool.Finished{Outcome: tool.Failed})
	})
}

var (
	renderedPDF     = tool.Artifact{Role: "rendered-pdf", MediaType: "application/pdf", Path: "book.pdf"}
	selectedPDF     = tool.Artifact{Role: "publication-pdf", MediaType: "application/pdf", ID: "revision-42"}
	previewEndpoint = tool.Endpoint{Name: "preview", URL: "http://127.0.0.1:49173/preview"}
)

// The renderer commits a file. Only the build can select it for preview.
func publishProof(build *tool.Operation, validationErr error) (err error) {
	defer func() { build.Finish(err) }()
	render := build.Child("typeset")
	render.Phase("paint", "Painting pages")
	render.Progress(2, 2, "pages")
	render.Published(renderedPDF)
	render.Finish(nil)

	validate := build.Child("validate")
	if validationErr != nil {
		validate.Diagnostic(tool.Diagnostic{
			Severity: tool.SeverityError, Code: "pdf.invalid", Message: "PDF validation failed",
		})
	}
	validate.Finish(validationErr)
	if validationErr != nil {
		return validationErr
	}
	build.Published(selectedPDF)
	return nil
}

func TestReportingArtifacts(t *testing.T) {
	mapping := tool.Artifact{Role: "font-mapping", MediaType: "application/yaml", Path: "fonts.yaml"}
	for _, tc := range []struct {
		name    string
		outputs []tool.Artifact
		err     error
		outcome tool.Outcome
	}{
		{"O3.8_file", []tool.Artifact{renderedPDF}, nil, tool.Succeeded},
		{"O3.9_revision_without_path", []tool.Artifact{selectedPDF}, nil, tool.Succeeded},
		{"O3.10_several_outputs", []tool.Artifact{mapping, renderedPDF}, nil, tool.Succeeded},
		{"O3.11_failure_before_publication", nil, errors.New("write failed"), tool.Failed},
		{"O3.12_cleanup_failure", []tool.Artifact{mapping}, errors.New("cleanup failed"), tool.Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			op := tool.Start(&log, "prepare")
			for _, output := range tc.outputs {
				op.Published(output)
			}
			op.Finish(tc.err)

			want := []tool.EventData{tool.Started{Name: "prepare"}}
			for _, output := range tc.outputs {
				want = append(want, tool.Published{Artifact: output})
			}
			log.check(t, append(want, tool.Finished{Outcome: tc.outcome})...)
		})
	}

	for _, tc := range []struct {
		name          string
		validationErr error
		want          []tool.EventData
	}{
		{"O3.13_rejected", errors.New("invalid PDF"), []tool.EventData{
			tool.Started{Name: "build"}, tool.Finished{Outcome: tool.Failed},
		}},
		{"O3.14_committed", nil, []tool.EventData{
			tool.Started{Name: "build"}, tool.Published{Artifact: selectedPDF}, tool.Finished{Outcome: tool.Succeeded},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			build := tool.Start(&log, "build")
			if err := publishProof(build, tc.validationErr); err != tc.validationErr {
				t.Fatalf("publishProof returned %v, want %v", err, tc.validationErr)
			}
			log.history(t, build.ID(), 0).check(t, tc.want...)
			log.history(t, log[1].Operation, build.ID()).check(t,
				tool.Started{Name: "typeset"}, tool.PhaseChanged{Key: "paint", Message: "Painting pages"},
				tool.Progress{Phase: "paint", Done: 2, Total: 2, Unit: "pages"},
				tool.Published{Artifact: renderedPDF}, tool.Finished{Outcome: tool.Succeeded})
		})
	}
}

func TestReportingReadiness(t *testing.T) {
	start := tool.Started{Name: "serve"}
	ready := tool.Ready{Endpoint: previewEndpoint}
	done := tool.Finished{Outcome: tool.Succeeded}

	t.Run("O3.15_endpoint", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		server.Ready(previewEndpoint)
		server.Finish(nil)
		log.check(t, start, ready, done)
	})

	t.Run("O3.16_startup_failure", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		server.Finish(errors.New("port in use"))
		log.check(t, start, tool.Finished{Outcome: tool.Failed})
	})

	t.Run("O3.17_ready_without_document", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		server.Ready(previewEndpoint)
		log.check(t, start, ready)
		server.Finish(nil)
	})

	t.Run("O3.18_multiple_endpoints", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		status := tool.Endpoint{Name: "status", URL: "http://127.0.0.1:49173/status"}
		server.Ready(previewEndpoint)
		server.Ready(status)
		server.Finish(nil)
		log.check(t, start, ready, tool.Ready{Endpoint: status}, done)
	})

	t.Run("O3.19_continue_serving", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		server.Ready(previewEndpoint)
		server.Phase("serve", "Serving previews")
		server.Count(3, "requests")
		server.Finish(nil)
		log.check(t, start, ready, tool.PhaseChanged{Key: "serve", Message: "Serving previews"},
			tool.Progress{Phase: "serve", Done: 3, Unit: "requests"}, done)
	})

	t.Run("O3.20_shutdown", func(t *testing.T) {
		var log eventLog
		server := tool.Start(&log, "serve")
		server.Ready(previewEndpoint)
		server.Finish(context.Canceled)
		log.check(t, start, ready, tool.Finished{Outcome: tool.Cancelled})
	})
}

func TestReportingLifecycle(t *testing.T) {
	info := tool.Diagnostic{Severity: tool.SeverityInfo, Code: "preview.loaded", Message: "Proof loaded"}
	report := func(op *tool.Operation) {
		op.Ready(previewEndpoint)
		op.Diagnostic(info)
		op.Published(selectedPDF)
	}

	t.Run("O3.21_all_payloads", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "workspace")
		op.Phase("proof", "Preparing proof")
		op.Count(2, "pages")
		report(op)
		op.Finish(nil)
		want := info
		want.Phase = "proof"
		log.history(t, op.ID(), 0).check(t, tool.Started{Name: "workspace"},
			tool.PhaseChanged{Key: "proof", Message: "Preparing proof"},
			tool.Progress{Phase: "proof", Done: 2, Unit: "pages"},
			tool.Ready{Endpoint: previewEndpoint}, want, tool.Published{Artifact: selectedPDF},
			tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O3.22_nested", func(t *testing.T) {
		var log eventLog
		root := tool.Start(&log, "session")
		root.Phase("launch", "Starting workspace")
		child := root.Child("workspace")
		report(child)
		child.Finish(nil)
		root.Finish(nil)
		log.history(t, child.ID(), root.ID()).check(t, tool.Started{Name: "workspace"},
			tool.Ready{Endpoint: previewEndpoint}, info, tool.Published{Artifact: selectedPDF},
			tool.Finished{Outcome: tool.Succeeded})
		log.history(t, root.ID(), 0).check(t, tool.Started{Name: "session"},
			tool.PhaseChanged{Key: "launch", Message: "Starting workspace"}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O3.23_multi_observer", func(t *testing.T) {
		var first, second eventLog
		op := tool.Start(tool.MultiObserver(&first, &second), "workspace")
		report(op)
		op.Finish(nil)
		if len(first) != 5 || !slices.Equal(first, second) {
			t.Fatalf("expected the same five events, got %#v and %#v", first, second)
		}
	})

	t.Run("O3.24_no_observer", func(t *testing.T) {
		root := tool.Start(nil, "workspace")
		report(root)
		failure := errors.New("validation failed")
		if err := publishProof(root.Child("build"), failure); err != failure {
			t.Fatalf("publishProof returned %v, want %v", err, failure)
		}
		root.Finish(failure)
	})

	t.Run("O3.25_after_finish", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "workspace")
		op.Finish(nil)
		report(op)
		log.check(t, tool.Started{Name: "workspace"}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O3.26_value_snapshots", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "workspace")
		d, a, ep := info, selectedPDF, previewEndpoint
		d.Location = tool.Location{Source: "book.html", Line: 12}
		want := d
		op.Diagnostic(d)
		op.Published(a)
		op.Ready(ep)
		d.Location.Line = 24
		a.ID = "revision-43"
		ep.URL = "http://127.0.0.1:49174/preview"
		op.Finish(nil)
		log.check(t, tool.Started{Name: "workspace"}, want, tool.Published{Artifact: selectedPDF},
			tool.Ready{Endpoint: previewEndpoint}, tool.Finished{Outcome: tool.Succeeded})
	})
}

func TestReportingWorkflow(t *testing.T) {
	t.Run("O3.27_preview_across_builds", func(t *testing.T) {
		var log eventLog
		root := tool.Start(&log, "workspace")
		server := root.Child("serve")
		server.Ready(previewEndpoint)
		if err := publishProof(root.Child("build"), nil); err != nil {
			t.Fatal(err)
		}
		rejected := errors.New("validation failed")
		if err := publishProof(root.Child("build"), rejected); err != rejected {
			t.Fatalf("second build returned %v, want %v", err, rejected)
		}
		server.Finish(nil)
		root.Finish(nil)

		// Replay events as a preview controller. Only the build can select
		// a revision. The renderer can produce a file on either attempt.
		names := make(map[tool.OperationID]string)
		var endpoint tool.Endpoint
		var revisions []string
		var renders int
		var problems []string
		var builds []tool.Outcome
		for _, e := range log {
			switch p := e.Payload.(type) {
			case tool.Started:
				names[e.Operation] = p.Name
			case tool.Ready:
				endpoint = p.Endpoint
			case tool.Diagnostic:
				problems = append(problems, names[e.Operation]+"/"+p.Code)
			case tool.Published:
				if names[e.Operation] == "typeset" && p.Artifact.Role == "rendered-pdf" {
					renders++
				}
				if names[e.Operation] == "build" && p.Artifact.Role == "publication-pdf" {
					revisions = append(revisions, p.Artifact.ID)
				}
			case tool.Finished:
				switch names[e.Operation] {
				case "build":
					builds = append(builds, p.Outcome)
					if !slices.Equal(revisions, []string{selectedPDF.ID}) || endpoint != previewEndpoint {
						t.Fatalf("after build %d: revisions %v, endpoint %#v", len(builds), revisions, endpoint)
					}
				case "serve":
					endpoint = tool.Endpoint{}
				}
			}
		}
		if renders != 2 || !slices.Equal(builds, []tool.Outcome{tool.Succeeded, tool.Failed}) ||
			!slices.Equal(problems, []string{"validate/pdf.invalid"}) {
			t.Fatalf("renders = %d, builds = %v, diagnostics = %v", renders, builds, problems)
		}
		if endpoint != (tool.Endpoint{}) || !slices.Equal(revisions, []string{selectedPDF.ID}) {
			t.Fatalf("after shutdown: revisions %v, endpoint %#v", revisions, endpoint)
		}
	})
}
