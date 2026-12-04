// Package contract embeds the JSON Schemas from bms-bridge-evals/contracts
// (copied at the evals pin, see schemas/README.md) and validates documents
// against them. Errors name the failing field as a JSON pointer.
package contract

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

//go:embed schemas/*.schema.json schemas/*.openapi.yaml
var files embed.FS

// The schemas the binaries use.
var (
	DeviceMap    = &Schema{file: "device-map.schema.json"}
	WebhookEvent = &Schema{file: "webhook-event.schema.json"}
)

// StatusAPI returns the schema of one response body in
// bridge-status.openapi.yaml, e.g. StatusAPI("/status", "get", "200").
// OpenAPI 3.1 schemas are JSON Schema 2020-12, so the same validator
// checks them; $refs into components resolve within the document.
func StatusAPI(path, method, code string) *Schema {
	esc := strings.NewReplacer("~", "~0", "/", "~1")
	return &Schema{
		file: "bridge-status.openapi.yaml",
		ptr:  "/paths/" + esc.Replace(path) + "/" + method + "/responses/" + code + "/content/application~1json/schema",
	}
}

// Schema compiles lazily on first use.
type Schema struct {
	file string
	ptr  string // JSON pointer to a schema inside the file ("" = root)
	once sync.Once
	sch  *jsonschema.Schema
	err  error
}

// Violation is one failing location in a document.
type Violation struct {
	Path string // JSON pointer, "" for the document root
	Msg  string
}

func (s *Schema) compile() (*jsonschema.Schema, error) {
	s.once.Do(func() {
		raw, err := files.ReadFile("schemas/" + s.file)
		if err != nil {
			s.err = err
			return
		}
		if strings.HasSuffix(s.file, ".yaml") {
			if raw, err = yamlToJSON(raw); err != nil {
				s.err = fmt.Errorf("embedded %s: %w", s.file, err)
				return
			}
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			s.err = fmt.Errorf("embedded %s: %w", s.file, err)
			return
		}
		c := jsonschema.NewCompiler()
		url := "mem://" + s.file
		if err := c.AddResource(url, doc); err != nil {
			s.err = err
			return
		}
		target := url
		if s.ptr != "" {
			// Status API checks run in tests only; there "format" (uuid,
			// date-time) is asserted too, so a sloppy timestamp fails.
			c.AssertFormat()
			target += "#" + s.ptr
		}
		s.sch, s.err = c.Compile(target)
	})
	return s.sch, s.err
}

func yamlToJSON(raw []byte) ([]byte, error) {
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// ValidateValue checks a decoded Go value (maps, slices, scalars). It is
// round-tripped through JSON so numbers take the validator's shapes.
func (s *Schema) ValidateValue(v any) ([]Violation, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return s.ValidateJSON(raw)
}

// ValidateJSON checks raw JSON. A nil slice means valid. The error is only
// for unparseable input or a broken embedded schema.
func (s *Schema) ValidateJSON(raw []byte) ([]Violation, error) {
	sch, err := s.compile()
	if err != nil {
		return nil, err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	verr, ok := sch.Validate(inst).(*jsonschema.ValidationError)
	if !ok || verr == nil {
		return nil, nil
	}
	return flatten(verr), nil
}

// flatten keeps the deepest failing locations, so the message names the
// field to fix rather than "/points/3 does not match oneOf".
func flatten(verr *jsonschema.ValidationError) []Violation {
	var leaves []Violation
	var walk func(u *jsonschema.OutputUnit)
	walk = func(u *jsonschema.OutputUnit) {
		if len(u.Errors) > 0 {
			for i := range u.Errors {
				walk(&u.Errors[i])
			}
			return
		}
		if u.Error != nil {
			leaves = append(leaves, Violation{u.InstanceLocation, u.Error.String()})
		}
	}
	walk(verr.DetailedOutput())

	seen := map[Violation]bool{}
	var out []Violation
	for _, l := range leaves {
		deeper := false
		for _, o := range leaves {
			if o.Path != l.Path && strings.HasPrefix(o.Path, l.Path+"/") {
				deeper = true
				break
			}
		}
		if deeper || seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Msg < out[j].Msg
	})
	if len(out) == 0 {
		out = append(out, Violation{"", verr.Error()})
	}
	return out
}
