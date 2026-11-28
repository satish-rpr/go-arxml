package artop

import (
	"os"
	"testing"
)

func TestXSDToEcore_R22_11(t *testing.T) {
	data, err := os.ReadFile(`C:\Users\satis\AppData\Local\Temp\opencode\XSD_R22-11\AUTOSAR_00051.xsd`)
	if err != nil {
		t.Skip("schema not present:", err)
	}
	pkg, err := XSDToEcore(data, AUTOSARNamespace)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Name != PackageName || pkg.NsURI != AUTOSARNamespace {
		t.Fatalf("bad package %+v", pkg)
	}
	// metaclass
	swc := pkg.EClass("ApplicationSwComponentType")
	if swc == nil {
		t.Fatal("ApplicationSwComponentType missing; sample classes:")
	}
	// inheritance
	if !pkg.EClass("ARObject").IsSuperTypeOf(swc) {
		t.Fatal("ARObject not supertype of ApplicationSwComponentType")
	}
	if !pkg.EClass("SwComponentType").IsSuperTypeOf(swc) {
		t.Fatal("SwComponentType not supertype")
	}
	if !pkg.EClass("AtomicSwComponentType").IsSuperTypeOf(swc) {
		t.Fatalf("AtomicSwComponentType not supertype; supers=%v", swc.ESuperTypes())
	}
	// shortName attribute on Referrable
	if pkg.EClass("Referrable").EAttributeByName("shortName") == nil {
		t.Fatal("Referrable.shortName missing")
	}
	// port containment on SwComponentType
	sc := pkg.EClass("SwComponentType")
	port := sc.EReferenceByName("port")
	if port == nil {
		t.Fatal("SwComponentType.port missing")
	}
	if !port.Containment() {
		t.Fatal("port not containment")
	}
	if !port.Many() {
		t.Fatal("port not many")
	}
	// ARPackage element + arPackage
	ar := pkg.EClass("ARPackage")
	if ar == nil {
		t.Fatal("ARPackage missing")
	}
	if ar.EReferenceByName("element") == nil {
		t.Fatal("ARPackage.element missing")
	}
	if ar.EReferenceByName("arPackage") == nil {
		t.Fatal("ARPackage.arPackage missing")
	}
	// Autosar root
	if pkg.EClass("Autosar").EReferenceByName("arPackage") == nil {
		t.Fatal("Autosar.arPackage missing")
	}
	// reference DEST target
	// find a reference e.g. SwComponentType.swcMappingConstraint
	if sc.EReferenceByName("swcMappingConstraint") == nil {
		t.Log("swcMappingConstraint not found (ok)")
	}
	t.Logf("classes=%d", len(pkg.EClassifiers()))
}
