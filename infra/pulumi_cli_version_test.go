package main

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

const pulumiCLIPinPath = "../.github/actions/setup-go-infra/action.yml"

var (
	pulumiCLIPinRe     = regexp.MustCompile(`(?m)^\s*PULUMI_VERSION:\s*(\d+)\.(\d+)\.(\d+)\s*$`)
	pulumiSDKVersionRe = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/pulumi/pulumi/sdk/v3\s+v(\d+)\.(\d+)\.(\d+)`)
)

// An engine older than the SDK can leave invoke results unknown during preview,
// which shows up as changes that do not exist.
func TestPulumiCLIIsNotOlderThanSDK(t *testing.T) {
	t.Parallel()

	cli := readVersion(t, pulumiCLIPinPath, pulumiCLIPinRe)
	sdk := readVersion(t, "go.mod", pulumiSDKVersionRe)

	if slices.Compare(cli[:], sdk[:]) < 0 {
		v := formatVersion(sdk)
		t.Errorf("Pulumi CLI %s is older than the SDK %s in infra/go.mod: set PULUMI_VERSION to %s or newer and PULUMI_SHA256 to match in .github/actions/setup-go-infra/action.yml, taking the linux-x64 SHA256 from https://github.com/pulumi/pulumi/releases/download/v%s/pulumi-%s-checksums.txt",
			formatVersion(cli), v, v, v, v)
	}
}

func readVersion(t *testing.T, path string, re *regexp.Regexp) [3]int {
	t.Helper()

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := re.FindSubmatch(src)
	if m == nil {
		t.Fatalf("no Pulumi version found in %s (pattern %s)", path, re)
	}

	var version [3]int
	for i := range version {
		n, err := strconv.Atoi(string(m[i+1]))
		if err != nil {
			t.Fatalf("parse Pulumi version in %s: %v", path, err)
		}
		version[i] = n
	}
	return version
}

func formatVersion(v [3]int) string {
	return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
}
