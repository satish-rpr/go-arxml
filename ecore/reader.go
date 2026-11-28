package ecore

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
)

// LoadEcoreFile loads an EMF .ecore (XMI) metamodel file.
func LoadEcoreFile(path string) (*EPackage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return LoadEcore(f)
}

// LoadEcore parses Ecore XMI from r.
func LoadEcore(r io.Reader) (*EPackage, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseEcore(data)
}

// ParseEcore parses Ecore XMI bytes.
func ParseEcore(data []byte) (*EPackage, error) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	root, err := readXMLNode(dec)
	if err != nil {
		return nil, err
	}
	// find EPackage element
	pkgNode := root
	if root.Name.Local != "EPackage" {
		if child := firstChild(root, "EPackage"); child != nil {
			pkgNode = child
		}
	}
	if pkgNode == nil || pkgNode.Name.Local != "EPackage" {
		return nil, fmt.Errorf("ecore: root element is not an EPackage")
	}
	reg := NewEPackageRegistry()
	reg.Register(builtinEcorePackage())
	pkg, err := buildEPackage(pkgNode, reg)
	if err != nil {
		return nil, err
	}
	reg.Register(pkg)
	// two-pass reference resolution
	resolvePackage(pkg, reg, "")
	// third pass: eOpposite
	resolveOpposites(pkg, reg)
	return pkg, nil
}

type xmlNode struct {
	Name     xml.Name
	Attrs    map[string]string
	AttrNS   map[string]string
	Children []*xmlNode
	Text     string
}

func readXMLNode(dec *xml.Decoder) (*xmlNode, error) {
	var root *xmlNode
	var stack []*xmlNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{Name: t.Name, Attrs: map[string]string{}, AttrNS: map[string]string{}}
			for _, a := range t.Attr {
				key := a.Name.Local
				if a.Name.Space != "" {
					n.AttrNS[a.Name.Space+":"+a.Name.Local] = a.Value
					key = a.Name.Space + ":" + a.Name.Local
				}
				n.Attrs[key] = a.Value
				n.Attrs[a.Name.Local] = a.Value
			}
			if len(stack) == 0 {
				root = n
			} else {
				top := stack[len(stack)-1]
				top.Children = append(top.Children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	return root, nil
}

func firstChild(n *xmlNode, local string) *xmlNode {
	for _, c := range n.Children {
		if c.Name.Local == local {
			return c
		}
	}
	return nil
}

func childrenNamed(n *xmlNode, local string) []*xmlNode {
	var out []*xmlNode
	for _, c := range n.Children {
		if c.Name.Local == local {
			out = append(out, c)
		}
	}
	return out
}

func buildEPackage(n *xmlNode, reg *EPackageRegistry) (*EPackage, error) {
	p := NewEPackage(n.Attrs["name"], n.Attrs["nsURI"], n.Attrs["nsPrefix"])
	// annotations
	p.SetAnnotations(readAnnotations(n))
	reg.Register(p)

	// subpackages first (so refs can resolve later)
	for _, sp := range childrenNamed(n, "eSubpackages") {
		sub, err := buildEPackage(sp, reg)
		if err != nil {
			return nil, err
		}
		p.AddESubPackage(sub)
		reg.Register(sub)
	}

	// classifiers: create shells
	for _, cn := range childrenNamed(n, "eClassifiers") {
		typ := typeOf(cn)
		name := cn.Attrs["name"]
		switch typ {
		case "EClass":
			c := NewEClass(name)
			c.SetAbstract(attrBool(cn, "abstract"))
			c.SetInterface(attrBool(cn, "interface"))
			c.SetInstanceTypeName(cn.Attrs["instanceTypeName"])
			c.SetAnnotations(readAnnotations(cn))
			p.AddEClassifier(c)
		case "EEnum":
			e := NewEEnum(name)
			e.SetInstanceTypeName(cn.Attrs["instanceTypeName"])
			e.SetAnnotations(readAnnotations(cn))
			for _, ln := range childrenNamed(cn, "eLiterals") {
				lit := &EEnumLiteral{Name: ln.Attrs["name"], Literal: ln.Attrs["literal"]}
				if lit.Literal == "" {
					lit.Literal = lit.Name
				}
				if v, ok := attrInt(ln, "value"); ok {
					lit.Value = v
				}
				e.AddLiteral(lit)
			}
			p.AddEClassifier(e)
		case "EDataType", "":
			d := NewEDataType(name)
			d.SetInstanceTypeName(cn.Attrs["instanceTypeName"])
			if s, ok := cn.Attrs["serializable"]; ok {
				d.SetSerializable(s != "false")
			}
			d.SetAnnotations(readAnnotations(cn))
			p.AddEClassifier(d)
		default:
			d := NewEDataType(name)
			d.SetInstanceTypeName(cn.Attrs["instanceTypeName"])
			d.SetAnnotations(readAnnotations(cn))
			p.AddEClassifier(d)
		}
	}

	// classifiers: features + supertypes + operations
	for _, cn := range childrenNamed(n, "eClassifiers") {
		if typeOf(cn) != "EClass" {
			continue
		}
		c := p.EClass(cn.Attrs["name"])
		if c == nil {
			continue
		}
		// supertypes (raw refs stored temporarily in annotation; resolved later)
		superRefs := []string{}
		if s := cn.Attrs["eSuperTypes"]; s != "" {
			superRefs = strings.Fields(s)
		}
		for _, sr := range superRefs {
			c.AddAnnotation(&EAnnotation{Source: "#raw:eSuperTypes", Details: map[string]string{"ref": sr}})
		}
		// features
		for _, fn := range childrenNamed(cn, "eStructuralFeatures") {
			typ := typeOf(fn)
			name := fn.Attrs["name"]
			if typ == "EReference" {
				ref := NewEReference(name, nil)
				applyFeatureCommon(ref, fn)
				ref.SetContainment(attrBool(fn, "containment"))
				ref.SetContainer(attrBool(fn, "container"))
				if rp, ok := fn.Attrs["resolveProxies"]; ok {
					ref.SetResolveProxies(rp != "false")
				}
				if ek := fn.Attrs["eKeys"]; ek != "" {
					_ = ek // resolved later if needed
				}
				// stash raw eType / eOpposite
				ref.AddAnnotation(&EAnnotation{Source: "#raw:eType", Details: map[string]string{"ref": fn.Attrs["eType"]}})
				if fn.Attrs["eOpposite"] != "" {
					ref.AddAnnotation(&EAnnotation{Source: "#raw:eOpposite", Details: map[string]string{"ref": fn.Attrs["eOpposite"]}})
				}
				c.AddEStructuralFeature(ref)
			} else { // EAttribute
				a := NewEAttribute(name, nil)
				applyFeatureCommon(a, fn)
				a.SetID(attrBool(fn, "iD"))
				if v, ok := fn.Attrs["defaultValueLiteral"]; ok {
					a.SetDefaultValueLiteral(v)
				}
				a.AddAnnotation(&EAnnotation{Source: "#raw:eType", Details: map[string]string{"ref": fn.Attrs["eType"]}})
				c.AddEStructuralFeature(a)
			}
		}
		// operations
		for _, on := range childrenNamed(cn, "eOperations") {
			op := &EOperation{Name: on.Attrs["name"], ContainingClass: c}
			if t := on.Attrs["eType"]; t != "" {
				op.EType = resolveType(t, p, reg, "")
			}
			if v, ok := attrInt(on, "lowerBound"); ok {
				op.LowerBound = v
			}
			if v, ok := attrInt(on, "upperBound"); ok {
				op.UpperBound = v
			}
			op.EAnnotations_ = readAnnotations(on)
			for _, pn := range childrenNamed(on, "eParameters") {
				prm := &EParameter{Name: pn.Attrs["name"]}
				if t := pn.Attrs["eType"]; t != "" {
					prm.EType = resolveType(t, p, reg, "")
				}
				if v, ok := attrInt(pn, "lowerBound"); ok {
					prm.LowerBound = v
				}
				if v, ok := attrInt(pn, "upperBound"); ok {
					prm.UpperBound = v
				}
				op.EParameters = append(op.EParameters, prm)
			}
			c.SetEOperations(append(c.EOperations(), op))
		}
	}
	return p, nil
}

func applyFeatureCommon(f EStructuralFeature, n *xmlNode) {
	if v, ok := attrInt(n, "lowerBound"); ok {
		f.SetLowerBound(v)
	}
	if v, ok := attrInt(n, "upperBound"); ok {
		f.SetUpperBound(v)
	} else {
		f.SetUpperBound(1)
	}
	if s, ok := n.Attrs["ordered"]; ok {
		f.SetOrdered(s != "false")
	}
	if s, ok := n.Attrs["unique"]; ok {
		f.SetUnique(s != "false")
	}
	if s, ok := n.Attrs["changeable"]; ok {
		f.SetChangeable(s != "false")
	}
	if s, ok := n.Attrs["volatile"]; ok {
		f.SetVolatile(s == "true")
	}
	if s, ok := n.Attrs["transient"]; ok {
		f.SetTransient(s == "true")
	}
	if s, ok := n.Attrs["unsettable"]; ok {
		f.SetUnsettable(s == "true")
	}
	if s, ok := n.Attrs["derived"]; ok {
		f.SetDerived(s == "true")
	}
	f.SetDefaultValueLiteral(n.Attrs["defaultValueLiteral"])
}

func readAnnotations(n *xmlNode) []*EAnnotation {
	var out []*EAnnotation
	for _, an := range childrenNamed(n, "eAnnotations") {
		a := &EAnnotation{Source: an.Attrs["source"], Details: map[string]string{}}
		for _, d := range childrenNamed(an, "details") {
			a.Details[d.Attrs["key"]] = d.Attrs["value"]
		}
		out = append(out, a)
	}
	return out
}

func resolvePackage(p *EPackage, reg *EPackageRegistry, base string) {
	// supertypes
	for _, c := range p.EClassifiers() {
		cl, ok := c.(*EClass)
		if !ok {
			continue
		}
		var supers []*EClass
		kept := cl.EAnnotations()[:0]
		for _, a := range cl.EAnnotations() {
			if a.Source == "#raw:eSuperTypes" {
				if t, ok := resolveType(a.Details["ref"], p, reg, base).(*EClass); ok {
					supers = append(supers, t)
				}
				continue
			}
			kept = append(kept, a)
		}
		cl.SetESuperTypes(supers)
		cl.SetAnnotations(kept)
	}
	// feature eType
	for _, c := range p.EClassifiers() {
		cl, ok := c.(*EClass)
		if !ok {
			continue
		}
		for _, f := range cl.EStructuralFeatures() {
			resolveFeatureType(f, p, reg, base)
		}
	}
	for _, s := range p.ESubPackages() {
		resolvePackage(s, reg, base)
	}
}

func resolveFeatureType(f EStructuralFeature, p *EPackage, reg *EPackageRegistry, base string) {
	var raw string
	kept := f.EAnnotations()[:0]
	for _, a := range f.EAnnotations() {
		if a.Source == "#raw:eType" {
			raw = a.Details["ref"]
			continue
		}
		kept = append(kept, a)
	}
	f.SetAnnotations(kept)
	if raw != "" {
		f.SetEType(resolveType(raw, p, reg, base))
	}
	if f.EType() == nil {
		f.SetEType(builtinType("EString"))
	}
}

func resolveOpposites(p *EPackage, reg *EPackageRegistry) {
	for _, c := range p.EClassifiers() {
		cl, ok := c.(*EClass)
		if !ok {
			continue
		}
		for _, f := range cl.EStructuralFeatures() {
			ref, ok := f.(*EReference)
			if !ok {
				continue
			}
			var raw string
			kept := ref.EAnnotations()[:0]
			for _, a := range ref.EAnnotations() {
				if a.Source == "#raw:eOpposite" {
					raw = a.Details["ref"]
					continue
				}
				kept = append(kept, a)
			}
			ref.SetAnnotations(kept)
			if raw != "" {
				if opp := resolveFeatureRef(raw, p, reg); opp != nil {
					ref.SetEOpposite(opp)
				}
			}
		}
	}
	for _, s := range p.ESubPackages() {
		resolveOpposites(s, reg)
	}
}

func resolveFeatureRef(raw string, p *EPackage, reg *EPackageRegistry) *EReference {
	raw = strings.TrimSpace(raw)
	ns := ""
	path := raw
	if i := strings.Index(raw, "#//"); i >= 0 {
		ns = raw[:i]
		path = raw[i+3:]
	} else if strings.HasPrefix(raw, "#//") {
		path = raw[3:]
	} else if strings.HasPrefix(raw, "//") {
		path = raw[2:]
	} else if strings.HasPrefix(raw, "#") {
		path = raw[1:]
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return nil
	}
	className := parts[len(parts)-2]
	featName := parts[len(parts)-1]
	pkg := p
	if ns != "" {
		if reg.Has(ns) {
			pkg = reg.Package(ns)
		}
	}
	cl := pkg.EClass(className)
	if cl == nil {
		cl = p.EClass(className)
	}
	if cl == nil {
		return nil
	}
	return cl.EReferenceByName(featName)
}

// resolveType resolves an EMF type reference like "ecore:EString", "#//Foo",
// "#//Foo/bar", "http://ns#//Foo", "//Foo".
func resolveType(raw string, p *EPackage, reg *EPackageRegistry, base string) EClassifier {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return builtinType("EString")
	}
	ns := ""
	path := raw
	if i := strings.Index(raw, "#//"); i >= 0 {
		ns = raw[:i]
		path = raw[i+3:]
	} else if strings.HasPrefix(raw, "#//") {
		path = raw[3:]
	} else if strings.HasPrefix(raw, "//") {
		path = raw[2:]
	} else if strings.HasPrefix(raw, "#") {
		path = raw[1:]
	} else if strings.Contains(raw, ":") {
		// "ecore:EString" or "nsPrefix:Name"
		parts := strings.SplitN(raw, ":", 2)
		ns = parts[0]
		path = parts[1]
		if ns == "ecore" {
			if t := builtinType(path); t != nil {
				return t
			}
		}
	}
	// feature reference? (for eOpposite) strip trailing /feature
	if i := strings.Index(path, "/"); i >= 0 {
		// class/feature form
		className := path[:i]
		if cl := lookupClass(className, ns, p, reg); cl != nil {
			return cl
		}
		path = className
	}
	if cl := lookupClass(path, ns, p, reg); cl != nil {
		return cl
	}
	// built-in ecore types
	if t := builtinType(path); t != nil {
		return t
	}
	return builtinType("EString")
}

func lookupClass(name, ns string, p *EPackage, reg *EPackageRegistry) EClassifier {
	pkg := p
	if ns != "" && ns != "ecore" {
		if reg.Has(ns) {
			pkg = reg.Package(ns)
		} else if reg.Has("http://www.eclipse.org/emf/2002/Ecore") {
			pkg = reg.Package("http://www.eclipse.org/emf/2002/Ecore")
		}
	}
	if c := pkg.EClassifier(name); c != nil {
		return c
	}
	if c := p.EClassifier(name); c != nil {
		return c
	}
	// search registry
	for _, uri := range reg.NsURIs() {
		if c := reg.Package(uri).EClassifier(name); c != nil {
			return c
		}
	}
	return nil
}

func typeOf(n *xmlNode) string {
	for _, k := range []string{"xsi:type", "type", "xsi:Type"} {
		if v, ok := n.Attrs[k]; ok && v != "" {
			if i := strings.Index(v, ":"); i >= 0 {
				return v[i+1:]
			}
			return v
		}
	}
	// infer
	switch n.Name.Local {
	case "EPackage":
		return "EPackage"
	}
	return ""
}

func attrBool(n *xmlNode, k string) bool { return n.Attrs[k] == "true" }

func attrInt(n *xmlNode, k string) (int, bool) {
	if v, ok := n.Attrs[k]; ok {
		var i int
		if _, err := fmt.Sscanf(v, "%d", &i); err == nil {
			return i, true
		}
	}
	return 0, false
}
