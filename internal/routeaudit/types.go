// Package routeaudit inventories HTTP route declarations and statically visible
// local client calls. It is advisory, not a runtime reachability proof.
package routeaudit

import (
	"slices"
	"strconv"
)

type Policy struct {
	UseSpec       bool `json:"use_spec,omitempty"`
	ops           map[string]operation
	Contracts     []string      `json:"contracts,omitempty"`
	BackendRoots  []string      `json:"backend_roots,omitempty"`
	FrontendRoots []string      `json:"frontend_roots,omitempty"`
	ExternalUses  []ExternalUse `json:"external_uses,omitempty"`
}

type ExternalUse struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type Route struct {
	status    string
	response  string
	Method    string `json:"method"`
	Path      string `json:"path"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Framework string `json:"framework"`
	Resolved  bool   `json:"resolved"`
}

// Segment is a constraint proven by a declared type. Empty means any text.
type Segment struct {
	Number bool     `json:"number,omitempty"`
	Values []string `json:"values,omitempty"`
}

func (s Segment) allows(literal string) bool {
	if s.Number {
		_, err := strconv.ParseFloat(literal, 64) // also NaN and Infinity
		return err == nil
	}
	return len(s.Values) == 0 || slices.Contains(s.Values, literal)
}

type Call struct {
	unresolved bool
	facts      *inputFacts
	Shape      string `json:"body_shape,omitempty"`
	// What the source proves about each variable segment, only used to match.
	Variables []Segment `json:"variables,omitempty"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	File      string    `json:"file"`
	Line      int       `json:"line"`
	Evidence  string    `json:"evidence"`
}

type Match struct {
	Route Route  `json:"route"`
	Calls []Call `json:"calls"`
}

// AddressEvidence is a source location with a compatible address shape, not
// proof of an HTTP call or its method. Raw literal contents are not exported.
type AddressEvidence struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}
type AddressReference struct {
	Route           Route             `json:"route"`
	Evidence        []AddressEvidence `json:"evidence"`
	EvidenceOmitted int               `json:"evidence_omitted"`
}
type addressTrace struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}
type ExternalRoute struct {
	Route  Route  `json:"route"`
	Reason string `json:"reason"`
}

type Observation struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Coverage struct {
	BackendFiles     int    `json:"backend_files"`
	FrontendFiles    int    `json:"frontend_files"`
	BackendAnalyzed  int    `json:"backend_analyzed"`
	FrontendAnalyzed int    `json:"frontend_analyzed"`
	UnscopedFiles    int    `json:"unscoped_files"`
	ExcludedDirs     int    `json:"excluded_directories"`
	ResolvedRoutes   int    `json:"resolved_routes"`
	ResolvedCalls    int    `json:"resolved_calls"`
	PythonProvider   string `json:"python_provider"`
	JSProvider       string `json:"js_provider"`
	ScopeStatus      string `json:"scope_status"`
}

type Report struct {
	InputChecks                int                `json:"input_checks,omitempty"`
	AuthChecks                 int                `json:"auth_checks,omitempty"`
	StatusChecks               int                `json:"status_checks,omitempty"`
	SpecOperations             int                `json:"spec_operations,omitempty"`
	ResponseChecks             int                `json:"response_checks,omitempty"`
	APIIssues                  []Observation      `json:"api_issues"`
	ContractCalls              int                `json:"contract_calls"`
	Declared                   []Route            `json:"declared"`
	Calls                      []Call             `json:"calls"`
	Matched                    []Match            `json:"matched"`
	PotentiallyUnused          []Route            `json:"potentially_unused"`
	NoFrontendTrace            []Route            `json:"no_frontend_trace"`
	AddressWithoutResolvedCall []AddressReference `json:"address_without_resolved_call"`
	External                   []ExternalRoute    `json:"external"`
	UnmatchedCalls             []Call             `json:"unmatched_calls"`
	Unresolved                 []Observation      `json:"unresolved"`
	Unsupported                []Observation      `json:"unsupported"`
	Coverage                   Coverage           `json:"coverage"`
	Limitations                []string           `json:"limitations"`
	AdvisoryOnly               bool               `json:"advisory_only"`
}

type source struct {
	Data       []byte `json:"data"`
	Backend    bool   `json:"backend"`
	Frontend   bool   `json:"frontend"`
	ScriptKind string `json:"script_kind,omitempty"`
}

type instance struct {
	ID        string   `json:"id"`
	File      string   `json:"file"`
	Line      int      `json:"line"`
	Name      string   `json:"name"`
	Framework string   `json:"framework"`
	Kind      string   `json:"kind"`
	Prefix    string   `json:"prefix"`
	Known     bool     `json:"known"`
	Exports   []string `json:"exports,omitempty"`
}

type declaration struct {
	Status   string `json:"status,omitempty"`
	Response string `json:"response_shape,omitempty"`
	Instance string `json:"instance"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Known    bool   `json:"known"`
}

type mounting struct {
	Parent   string `json:"parent"`
	Child    string `json:"child"`
	Module   string `json:"module"`
	Symbol   string `json:"symbol"`
	Prefix   string `json:"prefix"`
	Known    bool   `json:"known"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Language string `json:"language"`
}

type parsedFile struct {
	Nodes        []instance     `json:"nodes"`
	Declarations []declaration  `json:"declarations"`
	Mounts       []mounting     `json:"mounts"`
	Calls        []Call         `json:"calls"`
	Traces       []addressTrace `json:"traces"`
	TraceLimited bool           `json:"trace_limited"`
	Unresolved   []Observation  `json:"unresolved"`
	Unsupported  []Observation  `json:"unsupported"`
	Error        bool           `json:"error"`
}
