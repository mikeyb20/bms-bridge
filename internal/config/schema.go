package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// deviceMapSchema is contracts/device-map.schema.json from the evals repo at
// the pinned version (see schema/README.md). Contracts win over prose.
//
//go:embed schema/device-map.schema.json
var deviceMapSchema []byte

var (
	schemaOnce sync.Once
	schema     *jsonschema.Schema
	schemaErr  error
)

func compiledSchema() (*jsonschema.Schema, error) {
	schemaOnce.Do(func() {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(deviceMapSchema))
		if err != nil {
			schemaErr = fmt.Errorf("embedded device-map schema: %w", err)
			return
		}
		c := jsonschema.NewCompiler()
		const url = "mem://device-map.schema.json"
		if err := c.AddResource(url, doc); err != nil {
			schemaErr = err
			return
		}
		schema, schemaErr = c.Compile(url)
	})
	return schema, schemaErr
}

// validateSchema checks one decoded YAML document against the contract and
// returns one FieldError per failing location.
func validateSchema(file string, doc any) []error {
	sch, err := compiledSchema()
	if err != nil {
		return []error{err}
	}
	// Round-trip through JSON so numbers and maps take the exact shapes the
	// validator expects.
	raw, err := json.Marshal(doc)
	if err != nil {
		return []error{&FieldError{File: file, Path: "", Msg: err.Error()}}
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return []error{&FieldError{File: file, Path: "", Msg: err.Error()}}
	}
	verr, ok := sch.Validate(inst).(*jsonschema.ValidationError)
	if !ok || verr == nil {
		return nil
	}
	return schemaErrors(file, verr)
}

// schemaErrors flattens the validator's output to the deepest failing
// locations, so the message names the field a technician has to fix rather
// than "/points/3 does not match oneOf".
func schemaErrors(file string, verr *jsonschema.ValidationError) []error {
	type leaf struct{ loc, msg string }
	var leaves []leaf
	var walk func(u *jsonschema.OutputUnit)
	walk = func(u *jsonschema.OutputUnit) {
		if len(u.Errors) > 0 {
			for i := range u.Errors {
				walk(&u.Errors[i])
			}
			return
		}
		if u.Error != nil {
			leaves = append(leaves, leaf{u.InstanceLocation, u.Error.String()})
		}
	}
	walk(verr.DetailedOutput())

	// When a location has a deeper failing child, the parent's message is
	// noise ("oneOf failed"); keep the deepest ones.
	seen := map[leaf]bool{}
	var out []error
	for _, l := range leaves {
		deeper := false
		for _, o := range leaves {
			if o.loc != l.loc && strings.HasPrefix(o.loc, l.loc+"/") {
				deeper = true
				break
			}
		}
		if deeper || seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, &FieldError{File: file, Path: l.loc, Msg: l.msg})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Error() < out[j].Error() })
	if len(out) == 0 {
		out = append(out, &FieldError{File: file, Path: "", Msg: verr.Error()})
	}
	return out
}
