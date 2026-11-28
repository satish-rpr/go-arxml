package arxml

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

// Writer serializes an ecore model back to ARXML per ARXML Serialization Rules.
type Writer struct {
	ns            string
	schemaID      string
	indent        string
	emitSchemaLoc bool
	schemaFile    string
}

func NewWriter() *Writer {
	return &Writer{ns: "http://autosar.org/schema/r4.0", indent: "  ", emitSchemaLoc: true, schemaFile: "AUTOSAR_00051.xsd"}
}

func (w *Writer) WithSchema(id string) *Writer { w.schemaID = id; return w }
func (w *Writer) WithNamespace(ns string) *Writer { w.ns = ns; return w }

// WriteResource writes an EResource as ARXML.
func (w *Writer) WriteResource(out io.Writer, res *ecore.EResource) error {
	root := res.Root()
	if root == nil {
		return fmt.Errorf("arxml: empty resource")
	}
	return w.Write(out, root)
}

// Write serializes a root EObject.
func (w *Writer) Write(out io.Writer, root ecore.EObject) error {
	bw := &xmlOut{w: out, indent: w.indent}
	bw.println(`<?xml version="1.0" encoding="UTF-8"?>`)
	// root element name
	name := XMLNameOfClass(root.EClass())
	if !strings.EqualFold(name, "AUTOSAR") && !strings.EqualFold(name, "Autosar") {
		name = XMLNameOfClass(root.EClass())
	} else {
		name = "AUTOSAR"
	}
	attrs := ` xmlns="` + w.ns + `" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`
	if w.emitSchemaLoc {
		sf := w.schemaFile
		if w.schemaID != "" {
			sf = w.schemaID + ".xsd"
		}
		attrs += ` xsi:schemaLocation="` + w.ns + ` ` + sf + `"`
	}
	bw.openTag(name, attrs)
	writeChildren(bw, root, 1)
	bw.closeTag(name, 0)
	return bw.err
}

func writeChildren(bw *xmlOut, o ecore.EObject, depth int) {
	cls := o.EClass()
	// attributes as child elements per AUTOSAR (scalars are child elements);
	// XML attributes (S,T,UUID,DEST,xml:*) emitted inline.
	writeXMLAttrsInline := inlineAttrs(o)
	_ = writeXMLAttrsInline
	// ordered scalar + containment emission
	for _, f := range orderedFeatures(cls) {
		if !o.EIsSet(f) {
			// still emit if non-empty
			v := o.EGet(f)
			if isEmpty(v) {
				continue
			}
		}
		v := o.EGet(f)
		if isEmpty(v) {
			continue
		}
		xmlName := XMLNameOfFeature(f)
		switch feat := f.(type) {
		case *ecore.EAttribute:
			s := scalarToString(v)
			if s == "" {
				continue
			}
			bw.indentN(depth)
			bw.write("<" + xmlName + ">" + escapeText(s) + "</" + xmlName + ">\n")
		case *ecore.EReference:
			if !feat.Containment() {
				continue // references emitted separately
			}
			emitContained(bw, xmlName, v, feat, depth)
		}
	}
	// references (non-containment)
	for _, f := range cls.EReferences() {
		if f.Containment() {
			continue
		}
		v := o.EGet(f)
		if isEmpty(v) {
			continue
		}
		emitReference(bw, f, v, depth)
	}
	// retained unknown children
	if d, ok := o.(*ecore.DynamicEObject); ok {
		for _, u := range d.UnknownChildren() {
			emitUnknown(bw, u, depth)
		}
	}
}

func emitContained(bw *xmlOut, xmlName string, v any, feat *ecore.EReference, depth int) {
	children := toObjList(v)
	if len(children) == 0 {
		return
	}
	// many containment -> wrap in a plural container element when original had wrapper
	if feat.Many() {
		container := pluralWrapper(xmlName)
		bw.indentN(depth)
		bw.write("<" + container + ">\n")
		for _, c := range children {
			emitObject(bw, c, depth+1)
		}
		bw.indentN(depth)
		bw.write("</" + container + ">\n")
		return
	}
	emitObject(bw, children[0], depth)
}

func emitObject(bw *xmlOut, o ecore.EObject, depth int) {
	name := XMLNameOfClass(o.EClass())
	attrs := inlineAttrString(o)
	bw.indentN(depth)
	bw.write("<" + name + attrs + ">\n")
	writeChildren(bw, o, depth+1)
	bw.indentN(depth)
	bw.write("</" + name + ">\n")
}

func emitReference(bw *xmlOut, feat *ecore.EReference, v any, depth int) {
	refs := toObjList(v)
	if len(refs) == 0 {
		return
	}
	refXML := XMLNameOfFeature(feat)
	// singular -REF vs plural -REFS
	name := refXML
	if !strings.HasSuffix(strings.ToUpper(name), "-REF") && !strings.HasSuffix(strings.ToUpper(name), "-REFS") {
		name = upperHyphen(feat.Name()) + "-REF"
	}
	container := ""
	if feat.Many() {
		container = strings.TrimSuffix(name, "-REF") + "-REFS"
		if strings.HasSuffix(strings.ToUpper(name), "-REFS") {
			container = name
		}
	}
	if container != "" {
		bw.indentN(depth)
		bw.write("<" + container + ">\n")
	}
	nm := name
	if container != "" && strings.HasSuffix(strings.ToUpper(nm), "-REFS") {
		nm = strings.TrimSuffix(nm, "S") + "" // best effort
		nm = strings.TrimSuffix(nm, "-REFS") + "-REF"
	}
	for _, t := range refs {
		path := modelPath(t)
		dest := XMLNameOfClass(t.EClass())
		emitName := nm
		if container == "" {
			emitName = nm
		}
		bw.indentN(depth + boolToInt(container != ""))
		bw.write("<" + emitName + ` DEST="` + dest + `">` + escapeText(path) + "</" + emitName + ">\n")
	}
	if container != "" {
		bw.indentN(depth)
		bw.write("</" + container + ">\n")
	}
}

func emitUnknown(bw *xmlOut, u ecore.UnknownChild, depth int) {
	bw.indentN(depth)
	var attrs strings.Builder
	keys := sortedKeys(u.Attributes)
	for _, k := range keys {
		attrs.WriteString(` ` + k + `="` + escapeAttr(u.Attributes[k]) + `"`)
	}
	bw.write("<" + u.Name + attrs.String() + ">" + escapeText(u.Text) + "</" + u.Name + ">\n")
}

func orderedFeatures(cls *ecore.EClass) []ecore.EStructuralFeature {
	feats := append([]ecore.EStructuralFeature{}, cls.EAllStructuralFeatures()...)
	sort.SliceStable(feats, func(i, j int) bool {
		return seqOffset(feats[i]) < seqOffset(feats[j])
	})
	return feats
}

func seqOffset(f ecore.EStructuralFeature) int {
	if v := annotationDetail(f.EAnnotations(), artopNS, "xml.sequenceOffset"); v != "" {
		var n int
		fmt.Sscanf(v, "%d", &n)
		return n
	}
	return 0
}

func inlineAttrs(o ecore.EObject) map[string]string { return inlineAttrMap(o) }

func inlineAttrMap(o ecore.EObject) map[string]string {
	out := map[string]string{}
	for _, a := range o.EClass().EAttributes() {
		xmlName := XMLNameOfFeature(a)
		// AUTOSAR emits scalars as child elements; only S/T/UUID + xml:* are inline
		if xmlName == "S" || xmlName == "T" || xmlName == "UUID" || strings.HasPrefix(xmlName, "xml:") {
			if v := o.EGet(a); v != nil {
				out[xmlName] = scalarToString(v)
			}
		}
	}
	if d, ok := o.(*ecore.DynamicEObject); ok {
		for k, v := range d.RawAttributes() {
			if k != "#text" {
				out[k] = v
			}
		}
	}
	return out
}

func inlineAttrString(o ecore.EObject) string {
	m := inlineAttrMap(o)
	keys := sortedKeys(m)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(` ` + k + `="` + escapeAttr(m[k]) + `"`)
	}
	return b.String()
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func pluralWrapper(singular string) string { if strings.HasSuffix(strings.ToUpper(singular), "S") { return singular };
	// AUTOSAR wrapper convention: X-REF -> X-REFS; FOO -> FOOS ; approximations
	if strings.HasSuffix(strings.ToUpper(singular), "-REF") {
		return singular + "S"
	}
	if strings.HasSuffix(singular, "s") {
		return singular + "ES"
	}
	return singular + "S"
}

func modelPath(o ecore.EObject) string {
	var parts []string
	for cur := o; cur != nil; cur = cur.EContainer() {
		if f := cur.EClass().EAttributeByName("shortName"); f != nil {
			if s, ok := cur.EGet(f).(string); ok && s != "" {
				parts = append([]string{s}, parts...)
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}


func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return s == ""
	}
	if l, ok := v.([]ecore.EObject); ok {
		return len(l) == 0
	}
	return false
}

func scalarToString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", v)
	}
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
func escapeAttr(s string) string {
	s = escapeText(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
func boolToInt(b bool) int { if b { return 1 }; return 0 }

type xmlOut struct {
	w      io.Writer
	indent string
	err    error
}

func (x *xmlOut) write(s string) { if x.err == nil { _, x.err = io.WriteString(x.w, s) } }
func (x *xmlOut) println(s string) { x.write(s + "\n") }
func (x *xmlOut) indentN(n int) { if n > 0 { x.write(strings.Repeat(x.indent, n)) } }
func (x *xmlOut) openTag(name, attrs string) { x.println("<" + name + attrs + ">") }
func (x *xmlOut) closeTag(name string, depth int) { x.indentN(depth); x.println("</" + name + ">") }



