package tool

// Severity describes the importance of a [Diagnostic]. The application
// decides whether to continue and which error to pass to [Operation.Finish].
type Severity uint8

const (
	SeverityInfo Severity = iota + 1
	SeverityWarning
	SeverityError
)

// Location identifies a source and an optional position within it.
// Line and Column are one-based. Zero means unknown. The zero value
// of Location omits the source reference entirely.
type Location struct {
	Source string
	Line   int
	Column int
}

// Diagnostic reports a finding. Code is a stable application-defined key.
// Message and optional Advice are for people. Choose text and source names
// suitable for all observers and keep private error details with the caller.
type Diagnostic struct {
	Severity Severity
	Code     string
	Message  string
	Phase    string // supplied by [Operation.Diagnostic]
	Location Location
	Advice   string
}

func (Diagnostic) isEvent() {}
