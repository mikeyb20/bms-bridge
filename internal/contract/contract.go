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
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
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
	doc  any // the parsed file, to explain "not" failures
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
		s.doc = doc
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
	return s.flatten(verr), nil
}

// flatten keeps the deepest failing locations, so the message names the
// field to fix rather than "/points/3 does not match oneOf". Where a oneOf
// or anyOf fails, it reports only the branch the document most nearly
// matched: a point that breaks a point rule shouldn't also be told it is
// "missing properties group, points" because it isn't a group.
func (s *Schema) flatten(verr *jsonschema.ValidationError) []Violation {
	var leaves []Violation
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		switch e.ErrorKind.(type) {
		case *kind.Not:
			leaves = append(leaves, Violation{pointer(e.InstanceLocation), s.explainNot(e.SchemaURL)})
			return
		case *kind.OneOf, *kind.AnyOf:
			if len(e.Causes) > 1 {
				walk(closestBranch(e))
				return
			}
		}
		if len(e.Causes) == 0 {
			leaves = append(leaves, Violation{pointer(e.InstanceLocation), e.ErrorKind.LocalizedString(printer)})
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(verr)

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

var printer = message.NewPrinter(language.English)

func pointer(loc []string) string {
	esc := strings.NewReplacer("~", "~0", "/", "~1")
	var b strings.Builder
	for _, t := range loc {
		b.WriteString("/" + esc.Replace(t))
	}
	return b.String()
}

// closestBranch picks the failed oneOf/anyOf branch with the fewest "wrong
// shape" errors (missing or extra properties, wrong type) at the value
// itself, i.e. the branch the author was trying to write.
func closestBranch(e *jsonschema.ValidationError) *jsonschema.ValidationError {
	best, bestScore := e.Causes[0], -1
	for _, c := range e.Causes {
		score := 0
		var count func(x *jsonschema.ValidationError)
		count = func(x *jsonschema.ValidationError) {
			if len(x.InstanceLocation) == len(e.InstanceLocation) {
				switch x.ErrorKind.(type) {
				case *kind.Required, *kind.AdditionalProperties, *kind.Type:
					score++
				}
			}
			for _, y := range x.Causes {
				count(y)
			}
		}
		count(c)
		if bestScore < 0 || score < bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

// explainNot turns "'not' failed" into what the rule forbids, by reading
// the "not" subschema: an enum (reserved names) or required properties
// (keys that can't be combined).
func (s *Schema) explainNot(schemaURL string) string {
	_, frag, _ := strings.Cut(schemaURL, "#")
	node := s.doc
	for _, tok := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
		if tok == "" {
			continue
		}
		tok = strings.NewReplacer("~1", "/", "~0", "~").Replace(tok)
		switch n := node.(type) {
		case map[string]any:
			node = n[tok]
		case []any:
			var i int
			if _, err := fmt.Sscan(tok, &i); err != nil || i >= len(n) {
				return "'not' failed"
			}
			node = n[i]
		default:
			return "'not' failed"
		}
	}
	m, _ := node.(map[string]any)
	not, _ := m["not"].(map[string]any)
	if enum, ok := not["enum"].([]any); ok {
		var names []string
		for _, v := range enum {
			names = append(names, fmt.Sprint(v))
		}
		return "is reserved; must not be one of: " + strings.Join(names, ", ")
	}
	if branches, ok := not["anyOf"].([]any); ok {
		var keys []string
		for _, b := range branches {
			bm, _ := b.(map[string]any)
			req, _ := bm["required"].([]any)
			for _, k := range req {
				keys = append(keys, fmt.Sprint(k))
			}
		}
		if len(keys) > 0 {
			return "must not also set " + strings.Join(keys, " or ")
		}
	}
	return "'not' failed"
}
