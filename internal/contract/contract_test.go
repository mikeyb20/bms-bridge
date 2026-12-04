package contract

import "testing"

func TestEmbeddedSchemasCompile(t *testing.T) {
	for _, s := range []*Schema{DeviceMap, WebhookEvent} {
		if _, err := s.compile(); err != nil {
			t.Fatalf("%s: %v", s.file, err)
		}
	}
}

func TestWebhookViolationsNameTheField(t *testing.T) {
	vs, err := WebhookEvent.ValidateJSON([]byte(`{"schema_version":2,"state":"open"}`))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range vs {
		if v.Path == "/state" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no /state violation in %+v", vs)
	}
	if _, err := WebhookEvent.ValidateJSON([]byte(`{`)); err == nil {
		t.Fatal("broken JSON accepted")
	}
}
