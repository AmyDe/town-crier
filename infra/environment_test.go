package main

import (
	"os"
	"strings"
	"testing"
)

func TestAPIContainerAppDeclaresIngressTrafficInsteadOfIgnoringIt(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)

	if strings.Contains(text, `"configuration.ingress.traffic"`) {
		t.Error("ignoreChanges on configuration.ingress.traffic fails when the program omits the array; declare Traffic instead")
	}
	if !strings.Contains(text, "Traffic:       apiIngressTraffic(),") {
		t.Error("API ingress must declare Traffic via apiIngressTraffic()")
	}
}
