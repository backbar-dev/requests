package app

import (
	"reflect"
	"testing"

	"github.com/backbar-dev/circuit/backbar"
)

func TestEmbeddedManifest(t *testing.T) {
	file, err := backbar.LoadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	want, err := file.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	want.HealthAttestation = "compliance/health-attestation.md"
	t.Chdir(t.TempDir())
	got, err := Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("embedded manifest differs from backbar.yaml")
	}
}
