package ecore

import (
	"encoding/xml"
	"io"
	"sort"
)

// WriteEcore serializes an EPackage as EMF Ecore XMI 2.0.
func WriteEcore(w io.Writer, pkg *EPackage) error {
	bw := &ecoreXML{w: w}
	bw.writeln(`<?xml version="1.0" encoding="UTF-8"?>`)
	bw.writeln(`<ecore:EPackage xmi:version="2.0" xmlns:xmi="http://www.omg.org/XMI" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:ecore="` + ECORE_NS_URI + `" name="` + attrEsc(pkg.Name) + `" nsURI="` + attrEsc(pkg.NsURI) + `" nsPrefix="` + attrEsc(pkg.NsPrefix) + `">`)
	writeAnnotations(bw, pkg.EAnnotations(), 1)
	classifiers := append([]EClassifier{}, pkg.EClassifiers()...)
	sort.Slice(classifiers, func(i, j int) bool { return classifiers[i].Name() < classifiers[j].Name() })
	for _, c := range classifiers {
		writeClassifier(bw, c, pkg, 1)
	}
	for _, s := range pkg.ESubPackages() {
		_ = s
	}
	bw.writeln(`</ecore:EPackage>`)
	return bw.err
}

func writeClassifier(bw *ecoreXML, c EClassifier, pkg *EPackage, depth int) {
	switch t := c.(type) {
	case *EClass:
		attrs := `xsi:type="ecore:EClass" name="` + attrEsc(t.Name()) + `"`
		if t.Abstract() {
			attrs += ` abstract="true"`
		}
		if t.IsInterface() {
			attrs += ` interface="true"`
		}
		if len(t.ESuperTypes()) > 0 {
			var refs []string
			for _, s := range t.ESuperTypes() {
				refs = append(refs, typeRef(s, pkg))
			}
			attrs += ` eSuperTypes="` + attrEsc(joinSpace(refs)) + `"`
		}
		bw.indent(depth)
		bw.write("<eClassifiers " + attrs + ">\n")
		writeAnnotations(bw, t.EAnnotations(), depth+1)
		for _, f := range t.EStructuralFeatures() {
			writeFeature(bw, f, pkg, depth+1)
		}
		for _, op := range t.EOperations() {
			bw.indent(depth + 1)
			bw.write(`<eOperations name="` + attrEsc(op.Name) + `"/>` + "\n")
		}
		bw.indent(depth)
		bw.write("</eClassifiers>\n")
	case *EEnum:
		bw.indent(depth)
		bw.write(`<eClassifiers xsi:type="ecore:EEnum" name="` + attrEsc(t.Name()) + `">` + "\n")
		writeAnnotations(bw, t.EAnnotations(), depth+1)
		for _, l := range t.ELiterals() {
			bw.indent(depth + 1)
			bw.write(`<eLiterals name="` + attrEsc(l.Name) + `" literal="` + attrEsc(l.Literal) + `"/>` + "\n")
		}
		bw.indent(depth)
		bw.write("</eClassifiers>\n")
	case *EDataType:
		bw.indent(depth)
		bw.write(`<eClassifiers xsi:type="ecore:EDataType" name="` + attrEsc(t.Name()) + `"`)
		if t.InstanceTypeName() != "" {
			bw.write(` instanceTypeName="` + attrEsc(t.InstanceTypeName()) + `"`)
		}
		bw.write("/>\n")
	}
}

func writeFeature(bw *ecoreXML, f EStructuralFeature, pkg *EPackage, depth int) {
	common := `name="` + attrEsc(f.Name()) + `" lowerBound="` + itoa(f.LowerBound()) + `" upperBound="` + itoa(f.UpperBound()) + `"`
	if !f.Ordered() {
		common += ` ordered="false"`
	}
	if !f.Unique() {
		common += ` unique="false"`
	}
	if !f.Changeable() {
		common += ` changeable="false"`
	}
	if f.Transient() {
		common += ` transient="true"`
	}
	if f.Volatile() {
		common += ` volatile="true"`
	}
	if f.Unsettable() {
		common += ` unsettable="true"`
	}
	if f.Derived() {
		common += ` derived="true"`
	}
	if f.DefaultValueLiteral() != "" {
		common += ` defaultValueLiteral="` + attrEsc(f.DefaultValueLiteral()) + `"`
	}
	etype := ""
	if f.EType() != nil {
		etype = ` eType="` + attrEsc(typeRef(f.EType(), pkg)) + `"`
	}
	switch feat := f.(type) {
	case *EAttribute:
		bw.indent(depth)
		extra := ""
		if feat.IsID() {
			extra += ` iD="true"`
		}
		bw.write(`<eStructuralFeatures xsi:type="ecore:EAttribute" ` + common + etype + extra + `/>` + "\n")
	case *EReference:
		bw.indent(depth)
		extra := ""
		if feat.Containment() {
			extra += ` containment="true"`
		}
		if feat.IsContainer() {
			extra += ` container="true"`
		}
		if !feat.ResolveProxies() {
			extra += ` resolveProxies="false"`
		}
		if feat.EOpposite() != nil {
			extra += ` eOpposite="` + attrEsc(refToFeature(feat.EOpposite(), pkg)) + `"`
		}
		bw.write(`<eStructuralFeatures xsi:type="ecore:EReference" ` + common + etype + extra + `/>` + "\n")
	}
	_ = f.EAnnotations()
}

func writeAnnotations(bw *ecoreXML, anns []*EAnnotation, depth int) {
	for _, a := range anns {
		bw.indent(depth)
		bw.write(`<eAnnotations source="` + attrEsc(a.Source) + `"`)
		if len(a.Details) == 0 {
			bw.write("/>\n")
			continue
		}
		bw.write(">\n")
		keys := make([]string, 0, len(a.Details))
		for k := range a.Details {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			bw.indent(depth + 1)
			bw.write(`<details key="` + attrEsc(k) + `" value="` + attrEsc(a.Details[k]) + `"/>` + "\n")
		}
		bw.indent(depth)
		bw.write("</eAnnotations>\n")
	}
}

func typeRef(c EClassifier, pkg *EPackage) string {
	if c == nil {
		return ""
	}
	// built-in ecore
	if c.EPackage() != nil && c.EPackage().NsURI == ECORE_NS_URI {
		return "ecore:" + c.Name()
	}
	return "#//" + c.Name()
}

func refToFeature(r *EReference, pkg *EPackage) string {
	if r == nil {
		return ""
	}
	if r.ContainingClass() != nil {
		return "#//" + r.ContainingClass().Name() + "/" + r.Name()
	}
	return "#//" + r.Name()
}

func joinSpace(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += " "
		}
		out += x
	}
	return out
}

func itoa(i int) string {
	return xmlEscapeInt(i)
}

func xmlEscapeInt(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}

func attrEsc(s string) string {
	out := ""
	for _, r := range s {
		switch r {
		case '&':
			out += "&amp;"
		case '<':
			out += "&lt;"
		case '>':
			out += "&gt;"
		case '"':
			out += "&quot;"
		default:
			out += string(r)
		}
	}
	return out
}

type ecoreXML struct {
	w    io.Writer
	err  error
}

func (e *ecoreXML) write(s string) { if e.err == nil { _, e.err = io.WriteString(e.w, s) } }
func (e *ecoreXML) writeln(s string) { e.write(s + "\n") }
func (e *ecoreXML) indent(n int) {
	for i := 0; i < n; i++ {
		e.write("  ")
	}
}

var _ = xml.Name{}
