package arxml

import (
	"strings"
	"testing"

	"github.com/satish-rpr/go-arxml/ecore"
)

func TestRoundTrip(t *testing.T) {
	pkg := loadPkg(t)
	in := `<AUTOSAR xmlns="http://autosar.org/schema/r4.0" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://autosar.org/schema/r4.0 AUTOSAR_00051.xsd">
  <AR-PACKAGES><AR-PACKAGE><SHORT-NAME>Com</SHORT-NAME><ELEMENTS>
    <APPLICATION-SW-COMPONENT-TYPE><SHORT-NAME>MySwc</SHORT-NAME></APPLICATION-SW-COMPONENT-TYPE>
  </ELEMENTS></AR-PACKAGE></AR-PACKAGES></AUTOSAR>`
	rs := ecore.NewEResourceSet()
	r := NewReader(pkg, rs, Options{})
	res, err := r.Read(strings.NewReader(in), "in.arxml")
	if err != nil {
		t.Fatal(err)
	}
	MergeSplitable(rs)
	var out strings.Builder
	if err := NewWriter().WriteResource(&out, res); err != nil {
		t.Fatal(err)
	}
	// re-parse output
	rs2 := ecore.NewEResourceSet()
	r2 := NewReader(pkg, rs2, Options{})
	if _, err := r2.Read(strings.NewReader(out.String()), "out.arxml"); err != nil {
		t.Fatalf("reparse failed: %v\n%s", err, out.String())
	}
	if rs2.FindByPath("/Com/MySwc") == nil {
		t.Fatalf("MySwc lost in round-trip\n%s", out.String())
	}
	// validation runs
	_ = Validate(rs)
	t.Logf("roundtrip OK:\n%s", out.String())
}
