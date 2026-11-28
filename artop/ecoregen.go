// Package artop provides the ARTop-defined AUTOSAR metamodel as Ecore and
// a registry mapping AUTOSAR schema/releases to EPackages.
package artop

import (
	"fmt"
	"sort"
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
	"github.com/satish-rpr/go-arxml/artop/internal/xsd"
)

const (
	// AUTOSARNamespace is the AUTOSAR 4 / Foundation schema namespace.
	AUTOSARNamespace = "http://autosar.org/schema/r4.0"
	// PackageName is the ARTop Ecore package name.
	PackageName = "autosar"
	// NsPrefix is the ARTop namespace prefix.
	NsPrefix = "ar4"
)

// XSDToEcore converts an AUTOSAR meta-model-generated XSD schema into an
// ARTop-compatible Ecore package by applying the inverse of the AUTOSAR
// "XML Schema Production Rules".
func XSDToEcore(schemaXML []byte, nsURI string) (*ecore.EPackage, error) {
	s, err := xsd.ParseBytes(schemaXML)
	if err != nil {
		return nil, err
	}
	if nsURI == "" {
		nsURI = s.TargetNamespace
	}
	if nsURI == "" {
		nsURI = AUTOSARNamespace
	}
	pkg := ecore.NewEPackage(PackageName, nsURI, NsPrefix)

	// ---- index ----
	groups := map[string]*xsd.Group{}
	attrGroups := map[string]*xsd.AttributeGroup{}
	simpleTypes := map[string]*xsd.SimpleType{}
	complexTypes := map[string]*xsd.ComplexType{}
	classByXML := map[string]string{} // xml type name -> ecore class name
	xmlNameByClass := map[string]string{}

	for _, g := range s.Groups {
		groups[g.Name] = g
	}
	for _, ag := range s.AttributeGroups {
		attrGroups[ag.Name] = ag
	}
	for _, st := range s.SimpleTypes {
		simpleTypes[st.Name] = st
	}
	for _, ct := range s.ComplexTypes {
		complexTypes[ct.Name] = ct
	}

	// ---- create datatypes ----
	addBuiltinDatatypes(pkg)
	for name, st := range simpleTypes {
		if strings.HasSuffix(name, "--SUBTYPES-ENUM") {
			continue // reference subtype enums, not datatypes
		}
		if st.Restriction != nil && len(st.Restriction.Enumeration) > 0 && isEnumSimple(st) {
			e := ecore.NewEEnum(enumName(name))
			for i, lit := range st.Restriction.Enumeration {
				e.AddLiteral(&ecore.EEnumLiteral{Name: enumLiteralName(lit), Literal: lit, Value: i})
			}
			applyAnnotation(e, st.Annotation, "")
			pkg.AddEClassifier(e)
			continue
		}
		// alias to builtin / other simple
		dt := ecore.NewEDataType(datatypeName(name))
		dt.SetInstanceTypeName(instanceTypeFor(name, st.Base, simpleTypes))
		applyAnnotation(dt, st.Annotation, "")
		pkg.AddEClassifier(dt)
	}

	// ---- create classes ----
	for _, ct := range s.ComplexTypes {
		xmlName := ct.Name
		className := classNameFor(ct)
		classByXML[xmlName] = className
		xmlNameByClass[className] = xmlName
		if isPrimitiveDatatype(ct) {
			dt := ecore.NewEDataType(className)
			dt.SetInstanceTypeName(datatypeInstanceType(ct))
			applyAnnotation(dt, ct.Annotation, "")
			pkg.AddEClassifier(dt)
			continue
		}
		c := ecore.NewEClass(className)
		c.SetAbstract(ct.Abstract)
		applyAnnotation(c, ct.Annotation, "")
		c.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": xmlName}})
		pkg.AddEClassifier(c)
	}
	// classes declared only as groups
	for _, g := range s.Groups {
		if _, ok := classByXML[g.Name]; ok {
			continue
		}
		if strings.HasSuffix(g.Name, "--SUBTYPES-ENUM") {
			continue
		}
		className := classNameForGroup(g)
		classByXML[g.Name] = className
		xmlNameByClass[className] = g.Name
		c := ecore.NewEClass(className)
		applyAnnotation(c, g.Annotation, "")
		c.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": g.Name}})
		pkg.AddEClassifier(c)
	}

	// ensure root + base classes exist
	ensureClass(pkg, classByXML, "ARObject", "AR-OBJECT")
	ensureClass(pkg, classByXML, "Autosar", "AUTOSAR")

	resolveClassName := func(xml string) string {
		xml = stripPrefixLocal(xml)
		if n, ok := classByXML[xml]; ok {
			return n
		}
		return camelFromHyphen(xml)
	}

			// ---- inheritance ----
	// Ordered inheritance refs come from CONCRETE complexTypes; abstract
	// classes in AUTOSAR are group-only and inherit via those chains.
	type chain struct{ refs []string }
	var chains []chain
	for _, ct := range s.ComplexTypes {
		var refs []string
		refs = append(refs, ct.GroupRefs...)
		if ct.Sequence != nil {
			refs = append(refs, ct.Sequence.GroupRefs...)
		}
		// normalize + strip prefixes
		var norm []string
		for _, r := range refs {
			norm = append(norm, stripPrefixLocal(r))
		}
		chains = append(chains, chain{refs: norm})
	}
	// set of class source names
	var classNames []string
	for _, cl := range pkg.EClassifiers() {
		if _, ok := cl.(*ecore.EClass); ok {
			classNames = append(classNames, cl.Name())
		}
	}
	// map xml -> ecore name
	xmlToClass := func(xml string) string { return resolveClassName(xml) }
	// find parent for a class
	findParent := func(selfXML string) string {
		// 1) prefer self chain (concrete)
		for _, ch := range chains {
			for i := len(ch.refs) - 1; i >= 0; i-- {
				if ch.refs[i] == selfXML {
					for j := i - 1; j >= 0; j-- {
						if ch.refs[j] != selfXML {
							return xmlToClass(ch.refs[j])
						}
					}
					return ""
				}
			}
		}
		// 2) group-only class: find in any chain
		for _, ch := range chains {
			for i, r := range ch.refs {
				if r == selfXML && i > 0 {
					return xmlToClass(ch.refs[i-1])
				}
			}
		}
		return ""
	}
	// build reverse map xml->className
	for _, cl := range pkg.EClassifiers() {
		c, ok := cl.(*ecore.EClass)
		if !ok {
			continue
		}
		// find xml name annotation
		selfXML := c.Name()
		for _, a := range c.EAnnotations() {
			if a.Source == "http://autosar.org" {
				if v, ok := a.Details["xml.name"]; ok && v != "" {
					selfXML = v
				}
			}
		}
		parent := findParent(selfXML)
		if parent != "" && parent != c.Name() {
			if sup := pkg.EClass(parent); sup != nil {
				c.SetESuperTypes([]*ecore.EClass{sup})
			}
		}
	}
// make everything inherit ARObject if no parent
	if base := pkg.EClass("ARObject"); base != nil {
		for _, cl := range pkg.EClassifiers() {
			c, ok := cl.(*ecore.EClass)
			if !ok || c == base || c.Name() == "ARObject" {
				continue
			}
			if len(c.ESuperTypes()) == 0 {
				c.SetESuperTypes([]*ecore.EClass{base})
			}
		}
	}

	// ---- features ----
	for _, ct := range s.ComplexTypes {
		c := pkg.EClass(classByXML[ct.Name])
		if c == nil {
			continue
		}
		// own features from matching group
		if g, ok := groups[ct.Name]; ok {
			addFeatures(pkg, c, g.Sequence, resolveClassName, simpleTypes)
		}
		// features declared directly in complexType sequence
		if ct.Sequence != nil {
			addFeatures(pkg, c, ct.Sequence.Sequence, resolveClassName, simpleTypes)
		}
		if ct.Choice != nil {
			addFeatures(pkg, c, ct.Choice.Sequence, resolveClassName, simpleTypes)
		}
		// attributes from matching attributeGroup + own
		addAttributes(pkg, c, ownAttributes(ct, attrGroups, ct.Name), simpleTypes)
	}
	// features for group-only classes
	for _, g := range s.Groups {
		name := classByXML[g.Name]
		c := pkg.EClass(name)
		if c == nil {
			continue
		}
		if _, hasCT := complexTypes[g.Name]; hasCT {
			continue
		}
		addFeatures(pkg, c, g.Sequence, resolveClassName, simpleTypes)
		if ag, ok := attrGroups[g.Name]; ok {
			addAttributes(pkg, c, ag.Attributes, simpleTypes)
		}
	}

	// ---- resolve eType for references & containment LCA ----
	resolveReferenceTypes(pkg, resolveClassName)

	return pkg, nil
}

func ensureClass(pkg *ecore.EPackage, classByXML map[string]string, className, xml string) {
	if pkg.EClass(className) != nil {
		return
	}
	pkg.AddEClassifier(ecore.NewEClass(className))
	classByXML[xml] = className
}

func ownAttributes(ct *xsd.ComplexType, attrGroups map[string]*xsd.AttributeGroup, name string) []*xsd.Attribute {
	var out []*xsd.Attribute
	out = append(out, ct.Attributes...)
	// matching attributeGroup
	if ag, ok := attrGroups[name]; ok {
		out = append(out, ag.Attributes...)
		for _, ref := range ag.AttributeGroupRefs {
			if sub, ok := attrGroups[stripPrefixLocal(ref)]; ok {
				out = append(out, sub.Attributes...)
			}
		}
	}
	for _, ref := range ct.AttributeGroupRefs {
		if sub, ok := attrGroups[stripPrefixLocal(ref)]; ok {
			out = append(out, sub.Attributes...)
			for _, r2 := range sub.AttributeGroupRefs {
				if s2, ok := attrGroups[stripPrefixLocal(r2)]; ok {
					out = append(out, s2.Attributes...)
				}
			}
		}
	}
	return out
}

func addAttributes(pkg *ecore.EPackage, c *ecore.EClass, attrs []*xsd.Attribute, simpleTypes map[string]*xsd.SimpleType) {
	seen := existingFeatureNames(c)
	for _, a := range attrs {
		if a.Name == "" || a.Name == "DEST" {
			continue
		}
		tags := a.Annotation.Tags()
		featName := featureNameFromTags(tags, a.Name, c.Name())
		if featName == "" {
			featName = lowerCamel(a.Name)
		}
		if seen[featName] {
			continue
		}
		seen[featName] = true
		dt := pkg.EDataTypeOf(datatypeName(a.Type))
		if dt == nil {
			dt = pkg.EDataTypeOf(stripPrefixLocal(a.Type))
		}
		if dt == nil {
			dt = builtinByName("EString")
		}
		attr := ecore.NewEAttribute(featName, dt)
		attr.SetLowerBound(0)
		if a.Use == "required" {
			attr.SetLowerBound(1)
		}
		if a.Default != "" {
			attr.SetDefaultValueLiteral(a.Default)
		}
		attr.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{
			"xml.attribute": "true", "xml.name": a.Name,
		}})
		applyAnnotation(attr, a.Annotation, c.Name())
		c.AddEStructuralFeature(attr)
	}
}

func addFeatures(pkg *ecore.EPackage, c *ecore.EClass, elems []*xsd.Element, resolveClassName func(string) string, simpleTypes map[string]*xsd.SimpleType) {
	seen := existingFeatureNames(c)
	for _, e := range elems {
		if e.Name == "" {
			continue
		}
		tags := e.Annotation.Tags()
		featName := featureNameFromTags(tags, e.Name, c.Name())
		if featName == "" {
			featName = lowerCamel(stripHyphen(e.Name))
		}
		// reference element? e.g. FOO-REF / FOO-REFS wrapper
		if isReferenceElement(e) { if e.Name=="SHORT-NAME" && c.Name()=="Referrable" { panic("shortName isRef") }
			rfeat := strings.TrimSuffix(featName, "Refs")
			rfeat = strings.TrimSuffix(rfeat, "Ref")
			if rfeat=="" || strings.EqualFold(rfeat, c.Name()) || strings.HasSuffix(strings.ToUpper(rfeat), strings.ToUpper(c.Name())+"REF") { continue }; if !seen[rfeat] {
				seen[rfeat] = true
				ref := ecore.NewEReference(rfeat, nil)
				ref.SetContainment(false)
				applyMultiplicity(ref, e, tags, true)
				target := referenceTarget(e)
				ref.AddAnnotation(&ecore.EAnnotation{Source: "#raw:eType", Details: map[string]string{"ref": target}})
				ref.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": e.Name, "xml.reference": "true"}})
				applyAnnotation(ref, e.Annotation, c.Name())
				c.AddEStructuralFeature(ref)
			}
			continue
		}
		// container element (e.g. PORTS) whose inner choice holds typed children
		inner := innerChoiceTypes(e)
		if len(inner) > 0 && (e.Type == "" || e.ComplexType != nil) {
					if seen[featName] {
				continue
			}
			seen[featName] = true
			ref := ecore.NewEReference(featName, nil); 			ref.SetContainment(true)
			applyMultiplicity(ref, e, tags, false)
			var raw string
			if len(inner) == 1 {
				raw = resolveClassName(inner[0])
			} else {
				raw = "MULTI:" + strings.Join(mapStr(inner, resolveClassName), ",")
			}
			ref.AddAnnotation(&ecore.EAnnotation{Source: "#raw:eType", Details: map[string]string{"ref": raw}})
			ref.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": e.Name, "xml.container": "true"}})
			applyAnnotation(ref, e.Annotation, c.Name())
			c.AddEStructuralFeature(ref)
			continue
		}
		if e.Type != "" && isClassType(pkg, resolveClassName, e.Type) {
			if seen[featName] {
				continue
			}
			seen[featName] = true
			ref := ecore.NewEReference(featName, nil); 			ref.SetContainment(true)
			applyMultiplicity(ref, e, tags, false)
			ref.AddAnnotation(&ecore.EAnnotation{Source: "#raw:eType", Details: map[string]string{"ref": resolveClassName(e.Type)}})
			ref.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": e.Name}})
			applyAnnotation(ref, e.Annotation, c.Name())
			c.AddEStructuralFeature(ref)
			continue
		}
		// simple attribute
		if seen[featName] {
			continue
		}
		seen[featName] = true
		var dt ecore.EClassifier
		if e.Type != "" {
			dt = pkg.EDataTypeOf(datatypeName(e.Type))
			if dt == nil {
				dt = pkg.EDataTypeOf(stripPrefixLocal(e.Type))
			}
		}
		if dt == nil {
			dt = builtinByName("EString")
		}
		attr := ecore.NewEAttribute(featName, dt)
		applyMultiplicity(attr, e, tags, false)
		attr.AddAnnotation(&ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{"xml.name": e.Name}})
		applyAnnotation(attr, e.Annotation, c.Name())
		c.AddEStructuralFeature(attr)
	}
}

func innerChoiceTypes(e *xsd.Element) []string {
	var out []string
	collect := func(els []*xsd.Element) {
		for _, c := range els {
			if c.Name != "" {
				out = append(out, c.Type)
			}
		}
	}
	collect(e.Choice)
	if e.ComplexType != nil {
		if e.ComplexType.Choice != nil {
			collect(e.ComplexType.Choice.Sequence)
		}
		// inner sequence with single typed element
		if e.ComplexType.Sequence != nil {
			for _, c := range e.ComplexType.Sequence.Sequence {
				if c.Type != "" && !isRefType(c.Type) {
					out = append(out, c.Type)
				}
			}
		}
	}
	// dedupe
	seen := map[string]bool{}
	var res []string
	for _, t := range out {
		t = stripPrefixLocal(t)
		if t != "" && !seen[t] {
			seen[t] = true
			res = append(res, t)
		}
	}
	return res
}

func isReferenceElement(e *xsd.Element) bool {
	if strings.HasSuffix(e.Name, "-REF") || strings.HasSuffix(e.Name, "-REFS") {
		return true
	}
	if isRefType(e.Type) {
		return true
	}
	if e.ComplexType != nil && isRefType(e.ComplexType.SimpleContentBase) {
		return true
	}
	return false
}

func isRefType(t string) bool {
	t = stripPrefixLocal(t)
	return t == "REF" || strings.HasSuffix(t, "-REF") || strings.HasSuffix(t, "REF")
}

func referenceTarget(e *xsd.Element) string {
	// DEST attribute type X--SUBTYPES-ENUM
	if e.ComplexType != nil {
		for _, a := range e.ComplexType.SimpleContentExtensionAttrs {
			if a.Name == "DEST" {
				return destToClass(a.Type)
			}
		}
	}
	for _, a := range e.Choice {
		if a.ComplexType != nil {
			for _, sa := range a.ComplexType.SimpleContentExtensionAttrs {
				if sa.Name == "DEST" {
					return destToClass(sa.Type)
				}
			}
		}
	}
	return "ARObject"
}

func destToClass(t string) string {
	t = stripPrefixLocal(t)
	t = strings.TrimSuffix(t, "--SUBTYPES-ENUM")
	t = strings.TrimSuffix(t, "SUBTYPES-ENUM")
	return camelFromHyphen(t)
}

func isClassType(pkg *ecore.EPackage, resolveClassName func(string) string, t string) bool {
	name := resolveClassName(stripPrefixLocal(t))
	return pkg.EClass(name) != nil
}

func applyMultiplicity(f ecore.EStructuralFeature, e *xsd.Element, tags map[string]string, _ bool) {
	min := e.MinOccurs
	max := e.MaxOccurs
	if v, ok := tags["pureMM.minOccurs"]; ok {
		min = v
	}
	if v, ok := tags["pureMM.maxOccurs"]; ok {
		max = v
	}
	f.SetLowerBound(parseOccurs(min, 0))
	f.SetUpperBound(parseOccursMax(max, 1))
}

func parseOccurs(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if s == "unbounded" {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return def
	}
	return n
}

func parseOccursMax(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if s == "unbounded" || s == "-1" {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return def
	}
	return n
}

func resolveReferenceTypes(pkg *ecore.EPackage, resolveClassName func(string) string) {
	for _, cl := range pkg.EClassifiers() {
		c, ok := cl.(*ecore.EClass)
		if !ok {
			continue
		}
		for _, f := range c.EStructuralFeatures() {
			ref, ok := f.(*ecore.EReference)
			if !ok {
				continue
			}
			raw := rawType(ref)
			kept := ref.EAnnotations()[:0]
			for _, a := range ref.EAnnotations() {
				if a.Source == "#raw:eType" {
					continue
				}
				kept = append(kept, a)
			}
			ref.SetAnnotations(kept)
			ref.SetEType(resolveTarget(pkg, resolveClassName, raw))
		}
	}
}

func rawType(ref *ecore.EReference) string {
	for _, a := range ref.EAnnotations() {
		if a.Source == "#raw:eType" {
			return a.Details["ref"]
		}
	}
	return "ARObject"
}

func resolveTarget(pkg *ecore.EPackage, resolveClassName func(string) string, raw string) ecore.EClassifier {
	if strings.HasPrefix(raw, "MULTI:") {
		names := strings.Split(strings.TrimPrefix(raw, "MULTI:"), ",")
		classes := []*ecore.EClass{}
		for _, n := range names {
			if c := pkg.EClass(resolveClassName(n)); c != nil {
				classes = append(classes, c)
			}
		}
		if lca := lowestCommonAncestor(pkg, classes); lca != nil {
			return lca
		}
		if len(classes) > 0 {
			return classes[0]
		}
		if c := pkg.EClass("ARObject"); c != nil {
			return c
		}
		return ecore.EcorePackage().EClassifier("EString")
	}
	name := resolveClassName(raw)
	if c := pkg.EClass(name); c != nil {
		return c
	}
	if c := pkg.EClass(camelFromHyphen(raw)); c != nil {
		return c
	}
	if c := pkg.EClass("ARObject"); c != nil {
		return c
	}
	return ecore.EcorePackage().EClassifier("EString")
}

func lowestCommonAncestor(pkg *ecore.EPackage, classes []*ecore.EClass) *ecore.EClass {
	if len(classes) == 0 {
		return nil
	}
	if len(classes) == 1 {
		return classes[0]
	}
	common := ancestors(classes[0])
	for _, c := range classes[1:] {
		anc := ancestors(c)
		ancSet := map[*ecore.EClass]bool{}
		for _, a := range anc {
			ancSet[a] = true
		}
		var next []*ecore.EClass
		for _, a := range common {
			if ancSet[a] {
				next = append(next, a)
			}
		}
		common = next
	}
	if len(common) > 0 {
		return common[0]
	}
	return pkg.EClass("ARObject")
}

func ancestors(c *ecore.EClass) []*ecore.EClass {
	var out []*ecore.EClass
	var visit func(*ecore.EClass)
	seen := map[*ecore.EClass]bool{}
	visit = func(x *ecore.EClass) {
		if seen[x] {
			return
		}
		seen[x] = true
		out = append(out, x)
		for _, s := range x.ESuperTypes() {
			visit(s)
		}
	}
	visit(c)
	return out
}

func immediateParent(ct *xsd.ComplexType, selfName string, resolveClassName func(string) string) string {
	var refs []string
	for _, r := range ct.GroupRefs {
		refs = append(refs, stripPrefixLocal(r))
	}
	// AUTOSAR puts group refs inside top-level sequence; our parser captures into GroupRefs
	if ct.Sequence != nil {
		for _, r := range ct.Sequence.GroupRefs {
			refs = append(refs, stripPrefixLocal(r))
		}
	}
	self := selfName
	// drop self reference
	var filtered []string
	for _, r := range refs {
		if r == self {
			continue
		}
		// map to class name; skip if unresolved
		filtered = append(filtered, r)
	}
	if len(filtered) == 0 {
		return ""
	}
	// immediate parent = last ref before self; approximate with last filtered
	last := filtered[len(filtered)-1]
	return resolveClassName(last)
}

func classNameFor(ct *xsd.ComplexType) string {
	if n := tagValue(ct.Annotation, "mmt.qualifiedName"); n != "" {
		if i := strings.Index(n, "."); i < 0 {
			return classAlias(n)
		}
	}
	return classAlias(camelFromHyphen(ct.Name))
}

func classNameForGroup(g *xsd.Group) string {
	if n := tagValue(g.Annotation, "mmt.qualifiedName"); n != "" {
		if i := strings.Index(n, "."); i < 0 {
			return n
		}
	}
	return camelFromHyphen(g.Name)
}

func featureNameFromTags(tags map[string]string, xmlName, className string) string {
	if qn, ok := tags["mmt.qualifiedName"]; ok {
		// Class.feature
		if i := strings.Index(qn, "."); i >= 0 {
			return qn[i+1:]
		}
	}
	if xn, ok := tags["xml.name"]; ok {
		return lowerCamel(stripHyphen(xn))
	}
	return ""
}

func tagValue(a xsd.Annotation, key string) string {
	for _, ap := range a.Appinfo {
		if ap.Source != "tags" {
			continue
		}
		for _, kv := range strings.Split(ap.Text, ";") {
			kv = strings.TrimSpace(kv)
			if strings.HasPrefix(kv, key+"=") {
				v := strings.TrimSpace(strings.TrimPrefix(kv, key+"="))
				return strings.Trim(v, `"`)
			}
		}
	}
	return ""
}

func applyAnnotation(m ecore.EModelElement, a xsd.Annotation, _ string) {
	if a.Documentation != "" {
		m.AddAnnotation(&ecore.EAnnotation{Source: "http://www.eclipse.org/emf/2002/GenModel", Details: map[string]string{"documentation": a.Documentation}})
	}
	if len(a.Appinfo) > 0 || len(a.Stereotypes()) > 0 {
		tags := a.Tags()
		ann := &ecore.EAnnotation{Source: "http://autosar.org", Details: map[string]string{}}
		for k, v := range tags {
			ann.Details[k] = v
		}
		for _, st := range a.Stereotypes() {
			ann.Details["stereotype:"+st] = "true"
		}
		m.AddAnnotation(ann)
	}
}

func datatypeName(xml string) string {
	xml = stripPrefixLocal(xml)
	// strip AUTOSAR suffixes
	for _, suf := range []string{"--SIMPLE", "--SUBTYPES-ENUM", "SUBTYPES-ENUM", "-SIMPLE"} {
		if strings.HasSuffix(xml, suf) {
			xml = strings.TrimSuffix(xml, suf)
			break
		}
	}
	if n, ok := autosarDatatypeAlias[xml]; ok {
		return n
	}
	return camelFromHyphen(xml)
}

func instanceTypeFor(name, base string, _ map[string]*xsd.SimpleType) string {
	n := strings.ToUpper(name)
	switch {
	case strings.Contains(n, "BOOLEAN"):
		return "bool"
	case strings.Contains(n, "INTEGER") || strings.HasPrefix(n, "ARINTEGER") || strings.Contains(n, "--INT"):
		return "int64"
	case strings.Contains(n, "FLOAT") || strings.Contains(n, "DOUBLE") || strings.Contains(n, "ARNUMERICAL"):
		return "string" // AUTOSAR numbers are arbitrary precision strings
	default:
		return "string"
	}
}

func isEnumSimple(st *xsd.SimpleType) bool {
	if st.Restriction == nil {
		return false
	}
	// numeric enums with explicit values vs string enums; treat all as string enums
	return true
}

func enumName(xml string) string {
	xml = stripPrefixLocal(xml)
	xml = strings.TrimSuffix(xml, "--SIMPLE")
	xml = strings.TrimSuffix(xml, "--SUBTYPES-ENUM")
	return camelFromHyphen(xml)
}

func enumLiteralName(lit string) string { return lit }

func stripPrefixLocal(s string) string {
	if i := strings.Index(s, ":"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func stripHyphen(s string) string { return strings.TrimSpace(s) }

func lowerCamel(s string) string {
	c := camelFromHyphen(s)
	if c == "" {
		return c
	}
	return strings.ToLower(c[:1]) + c[1:]
}

func camelFromHyphen(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	return b.String()
}

func mapStr(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}

func existingFeatureNames(c *ecore.EClass) map[string]bool {
	out := map[string]bool{}
	for _, f := range c.EStructuralFeatures() {
		out[f.Name()] = true
	}
	return out
}

// addBuiltinDatatypes adds AUTOSAR primitive + EMF built-in datatypes.
func addBuiltinDatatypes(pkg *ecore.EPackage) {
	for _, n := range ecore.EcorePackage().EClassifiers() {
		if dt, ok := n.(*ecore.EDataType); ok {
			cp := ecore.NewEDataType(dt.Name())
			cp.SetInstanceTypeName(dt.InstanceTypeName())
			pkg.AddEClassifier(cp)
		}
	}
	autosar := map[string]string{
		"ARNumerical": "string", "ARBoolean": "bool", "ARString": "string",
		"Identifier": "string", "CategoryString": "string", "UUID": "string",
		"RevisionLabelString": "string", "REGEX": "string", "MIMETYPE": "string",
		"ARFloat": "string", "ARDouble": "string", "ARInteger": "int64",
		"String": "string", "Boolean": "bool", "DateTime": "string", "Date": "string",
		"Numerical": "string", "ByteString": "string", "NmtokenString": "string",
		"QualifiedName": "string", "ReferrableName": "string", "Token": "string",
		"ARXMLMixedString": "string", "MixedString": "string",
	}
	keys := make([]string, 0, len(autosar))
	for k := range autosar {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, name := range keys {
		if pkg.EDataTypeOf(name) != nil {
			continue
		}
		dt := ecore.NewEDataType(name)
		dt.SetInstanceTypeName(autosar[name])
		pkg.AddEClassifier(dt)
	}
}

func builtinByName(n string) ecore.EClassifier { return ecore.EcorePackage().EClassifier(n) }

// autosarDatatypeAlias maps AUTOSAR simple-type XML names to canonical names.
var autosarDatatypeAlias = map[string]string{
	"STRING": "ARString", "STRING--SIMPLE": "ARString",
	"IDENTIFIER": "Identifier", "CATEGORY-STRING": "CategoryString",
	"AR-NUMERICAL": "ARNumerical", "ARNUMERICAL": "ARNumerical",
	"AR-BOOLEAN": "ARBoolean", "ARBOOLEAN": "ARBoolean",
	"AR-STRING": "ARString", "ARSTRING": "ARString",
	"BOOLEAN": "Boolean", "BOOLEAN--SIMPLE": "Boolean",
	"DATE": "Date", "DATE-TIME": "DateTime", "DATETIME": "DateTime",
	"REGEX": "REGEX", "MIMETYPE": "MIMETYPE", "MIME-TYPE": "MIMETYPE",
	"UUID": "UUID", "REVISION-LABEL-STRING": "RevisionLabelString",
	"NMTOKEN-STRING": "NmtokenString", "NMTOKENSTRING": "NmtokenString",
	"STRING--SIMPLE-X": "ARString",
	"xmlSpace": "ARString", "XML-SPACE": "ARString",
}





func immediateParentRefs(refs []string, selfName string, resolveClassName func(string) string) string {
	var filtered []string
	for _, r := range refs {
		r = stripPrefixLocal(r)
		if r == "" || r == selfName {
			continue
		}
		filtered = append(filtered, r)
	}
	if len(filtered) == 0 {
		return ""
	}
	return resolveClassName(filtered[len(filtered)-1])
}









func isPrimitiveDatatype(ct *xsd.ComplexType) bool {
	if ct.SimpleContentBase == "" || ct.SimpleContentBase == "REF" || ct.Mixed {
		return false
	}
	// has no own element features
	if ct.Sequence != nil && len(ct.Sequence.Sequence) > 0 {
		return false
	}
	base := stripPrefixLocal(ct.SimpleContentBase)
	if base == "REF" || strings.HasSuffix(base, "-REF") {
		return false
	}
	st := ct.Annotation.Stereotypes()
	for _, s := range st {
		if strings.Contains(s, "primitive") {
			return true
		}
	}
	tags := ct.Annotation.Tags()
	if _, ok := tags["xml.xsd.type"]; ok {
		return true
	}
	if _, ok := tags["xml.xsd.customType"]; ok {
		return true
	}
	// simpleContent + no element features => datatype
	return true
}

func datatypeInstanceType(ct *xsd.ComplexType) string {
	tags := ct.Annotation.Tags()
	if t := tags["xml.xsd.type"]; t != "" {
		switch t {
		case "boolean":
			return "bool"
		case "integer":
			return "int64"
		}
		return "string"
	}
	return "string"
}





func classAlias(n string) string { if n == "AUTOSAR" { return "Autosar" }; return n }


