// Command ecoregen converts an AUTOSAR XML Schema (AUTOSAR_MMOD_XMLSchema)
// into an ARTop-compatible Ecore package (.ecore, EMF XMI 2.0).
//
//	go run ./tools/ecoregen -in AUTOSAR_00051.xsd -out metamodel/R22-11/AUTOSAR.ecore
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/satish-rpr/go-arxml/artop"
	"github.com/satish-rpr/go-arxml/ecore"
)

func main() {
	in := flag.String("in", "", "input AUTOSAR XSD schema")
	out := flag.String("out", "", "output .ecore file")
	ns := flag.String("ns", artop.AUTOSARNamespace, "namespace URI")
	flag.Parse()
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: ecoregen -in schema.xsd -out AUTOSAR.ecore")
		os.Exit(2)
	}
	data, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	pkg, err := artop.XSDToEcore(data, *ns)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := ecore.WriteEcore(f, pkg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d classifiers)\n", *out, len(pkg.EClassifiers()))
}
