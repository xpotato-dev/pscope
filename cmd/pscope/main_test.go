package main

import (
	"bytes"
	"testing"
)

func TestStatusAlwaysNonEffect(t *testing.T) {
	var out, stderr bytes.Buffer
	code := run([]string{"status"}, &out, &stderr)
	const want = "{\"schema\":\"permit.status.v1\",\"state\":\"not-configured\",\"issuance_available\":false,\"effect_available\":false}\n"
	if code != 0 || stderr.Len() != 0 || out.String() != want {
		t.Fatalf("status code=%d stdout=%q stderr=%q", code, out.String(), stderr.String())
	}
}

func TestNoIssuanceOrEffectCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"issue"}, {"apply"}, {"status", "--enable"}} {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 2 || out.Len() != 0 || stderr.String() != "usage: pscope status\n" {
			t.Fatalf("unexpected command accepted: %v", args)
		}
	}
}
