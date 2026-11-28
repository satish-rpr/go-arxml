package artop

import "testing"

func TestLoadShipped(t *testing.T) {
	p, err := LoadShipped("R22-11")
	if err != nil {
		t.Skip("no shipped", err)
	}
	if p.EClass("ApplicationSwComponentType") == nil {
		t.Fatal("ApplicationSwComponentType missing after reload")
	}
	if !p.EClass("ARObject").IsSuperTypeOf(p.EClass("ApplicationSwComponentType")) {
		t.Fatal("ARObject not supertype after reload")
	}
	t.Logf("shipped releases=%v classes=%d", ShippedReleases(), len(p.EClassifiers()))
}
