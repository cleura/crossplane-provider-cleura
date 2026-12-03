package openstack

import (
	"encoding/json"
	"testing"
)

func TestWithPassword(t *testing.T) {
	got, ok := withPassword(`{"name":"ci","password_wo":"${var.pw}","password_wo_version":"1"}`)
	if !ok {
		t.Fatal("withPassword() = false, want the manifest rewritten")
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatal(err)
	}
	if m["password"] != "${var.pw}" || m["password_wo"] != nil || m["password_wo_version"] != nil || m["name"] != "ci" {
		t.Errorf("withPassword() = %s, want password set and password_wo removed", got)
	}
	if _, ok := withPassword(`{"name":"ci","password":"x"}`); ok {
		t.Error("withPassword() = true for a manifest without password_wo, want false")
	}
	if _, ok := withPassword(`not json`); ok {
		t.Error("withPassword() = true for an unparsable manifest, want false")
	}
}
