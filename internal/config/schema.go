package config

import "github.com/mikeyb20/bms-bridge/internal/contract"

// validateSchema checks one decoded YAML document against the device-map
// contract and returns one FieldError per failing location.
func validateSchema(file string, doc any) []error {
	vs, err := contract.DeviceMap.ValidateValue(doc)
	if err != nil {
		return []error{&FieldError{File: file, Msg: err.Error()}}
	}
	out := make([]error, len(vs))
	for i, v := range vs {
		out[i] = &FieldError{File: file, Path: v.Path, Msg: v.Msg}
	}
	return out
}
