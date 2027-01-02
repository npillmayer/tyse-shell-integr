package tool

// Artifact describes a completed output. Role identifies its purpose in
// the producing application. ID and Path are independently optional.
// Include a path only when it may be shared with all observers.
type Artifact struct {
	Role      string
	MediaType string // content type, when applicable
	ID        string // artifact or revision identity
	Path      string // filesystem locator on the producer's machine
}

// Published records that the producer made an artifact available.
// A child may publish a rendered PDF before its parent validates and
// selects a revision. A later failure leaves this observation intact.
type Published struct {
	Artifact Artifact
}

// Endpoint describes a service address in the producer's environment.
// The consumer decides whether and how to connect to it.
type Endpoint struct {
	Name string
	URL  string
}

// Ready reports that a service can accept requests at an endpoint.
// The operation continues running. A preview service may be ready even
// before the first document is published.
type Ready struct {
	Endpoint Endpoint
}

func (Published) isEvent() {}
func (Ready) isEvent()     {}
