package arxml

import (
	"os"
	"strings"
	"testing"

	"github.com/satish-rpr/go-arxml/artop"
	"github.com/satish-rpr/go-arxml/ecore"
)

const schemaPath = `C:\Users\satis\AppData\Local\Temp\opencode\XSD_R22-11\AUTOSAR_00051.xsd`

func loadPkg(t *testing.T) *ecore.EPackage {
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Skip("schema not present:", err)
	}
	pkg, err := artop.XSDToEcore(data, artop.AUTOSARNamespace)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestReadARXML(t *testing.T) {
	pkg := loadPkg(t)
	arxml := `<?xml version="1.0" encoding="UTF-8"?>
<AUTOSAR xmlns="http://autosar.org/schema/r4.0" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://autosar.org/schema/r4.0 AUTOSAR_00051.xsd">
  <AR-PACKAGES>
    <AR-PACKAGE>
      <SHORT-NAME>Com</SHORT-NAME>
      <ELEMENTS>
        <APPLICATION-SW-COMPONENT-TYPE>
          <SHORT-NAME>MySwc</SHORT-NAME>
          <PORTS>
            <P-PORT-PROTOTYPE>
              <SHORT-NAME>Out</SHORT-NAME>
              <PROVIDED-INTERFACE-TREF DEST="SENDER-RECEIVER-INTERFACE">/Com/If</PROVIDED-INTERFACE-TREF>
            </P-PORT-PROTOTYPE>
          </PORTS>
        </APPLICATION-SW-COMPONENT-TYPE>
        <SENDER-RECEIVER-INTERFACE>
          <SHORT-NAME>If</SHORT-NAME>
        </SENDER-RECEIVER-INTERFACE>
      </ELEMENTS>
    </AR-PACKAGE>
  </AR-PACKAGES>
</AUTOSAR>`
	rs := ecore.NewEResourceSet()
	r := NewReader(pkg, rs, Options{})
	res, err := r.Read(strings.NewReader(arxml), "test.arxml")
	if err != nil {
		t.Fatal(err)
	}
	root := res.Root()
	if root == nil || !strings.EqualFold(root.EClass().Name(), "Autosar") {
		t.Fatalf("root=%v", root)
	}
	swc := rs.FindByPath("/Com/MySwc")
	if swc == nil {
		t.Fatal("MySwc not found")
	}
	if swc.EClass().Name() != "ApplicationSwComponentType" {
		t.Fatalf("MySwc class=%s", swc.EClass().Name())
	}
	if sn := swc.EGet(swc.EClass().EFeature("shortName")); sn != "MySwc" {
		t.Fatalf("shortName=%v", sn)
	}
	ports, _ := swc.EGet(swc.EClass().EFeature("port")).([]ecore.EObject)
	if len(ports) != 1 {
		t.Fatalf("ports=%d", len(ports))
	}
	if ports[0].EClass().Name() != "PPortPrototype" {
		t.Fatalf("port class=%s", ports[0].EClass().Name())
	}
	ref := ports[0].EGet(ports[0].EClass().EFeature("providedInterface"))
	if ref == nil {
		t.Fatal("providedInterface not resolved")
	}
	if ref.(ecore.EObject).EClass().Name() != "SenderReceiverInterface" {
		t.Fatalf("providedInterface class=%s", ref.(ecore.EObject).EClass().Name())
	}
}

func TestDetect(t *testing.T) {
	info, err := Detect(strings.NewReader(`<AUTOSAR xmlns="http://autosar.org/schema/r4.0" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://autosar.org/schema/r4.0 AUTOSAR_00051.xsd"></AUTOSAR>`))
	if err != nil {
		t.Fatal(err)
	}
	if info.Namespace != "http://autosar.org/schema/r4.0" {
		t.Fatalf("ns=%s", info.Namespace)
	}
	if info.SchemaID != "AUTOSAR_00051" {
		t.Fatalf("schemaID=%s file=%s", info.SchemaID, info.SchemaFile)
	}
}
