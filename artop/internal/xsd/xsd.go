// Package xsd is a minimal W3C XML Schema reader sufficient for the
// AUTOSAR "Meta Model-generated XML Schema" (XSD 1.0) structure.
package xsd

import (
	"encoding/xml"
	"io"
	"strings"
)

const XSDNS = "http://www.w3.org/2001/XMLSchema"

type Schema struct {
	TargetNamespace   string
	ElementFormDefault string
	AttributeFormDefault string
	ComplexTypes []*ComplexType
	SimpleTypes  []*SimpleType
	Groups       []*Group
	AttributeGroups []*AttributeGroup
	Elements     []*Element
	Imports      []string
}

type Annotation struct {
	Documentation string
	Appinfo      []Appinfo
}

type Appinfo struct {
	Source string
	Text   string
}

// Tags returns parsed key="value" pairs from appinfo source="tags".
func (a Annotation) Tags() map[string]string {
	out := map[string]string{}
	for _, ap := range a.Appinfo {
		if ap.Source != "tags" {
			continue
		}
		for _, kv := range splitSemicolon(ap.Text) {
			eq := strings.Index(kv, "=")
			if eq < 0 {
				out[strings.TrimSpace(kv)] = ""
				continue
			}
			k := strings.TrimSpace(kv[:eq])
			v := strings.Trim(strings.TrimSpace(kv[eq+1:]), `"`)
			out[k] = v
		}
	}
	return out
}

func (a Annotation) Stereotypes() []string {
	var out []string
	for _, ap := range a.Appinfo {
		if ap.Source == "stereotypes" {
			for _, s := range splitSemicolon(ap.Text) {
				if s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

func splitSemicolon(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ";") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

type ComplexType struct {
	Name     string
	Abstract bool
	Mixed    bool
	Annotation Annotation
	Sequence *Group
	Choice   *Group
	GroupRefs []string
	AttributeGroupRefs []string
	Attributes []*Attribute
	SimpleContentBase string
	SimpleContentExtensionAttrs []*Attribute
	Any      bool
}

type SimpleType struct {
	Name string
	Annotation Annotation
	Base string
	Restriction *Restriction
}

type Restriction struct {
	Base string
	Enumeration []string
	Pattern string
	MinInclusive string
	MaxInclusive string
	MinLength int
	MaxLength int
	Length int
}

type Group struct {
	Name string
	Annotation Annotation
	Sequence []*Element
	Choice []*Element
	GroupRefs []string
	MaxOccurs string
	MinOccurs string
}

type AttributeGroup struct {
	Name string
	Annotation Annotation
	Attributes []*Attribute
	AttributeGroupRefs []string
}

type Element struct {
	Name string
	Type string
	Ref  string
	MinOccurs string
	MaxOccurs string
	Nillable bool
	Annotation Annotation
	ComplexType *ComplexType
	SimpleType *SimpleType
	Choice []*Element   // nested xsd:choice children
	GroupRefs []string
}

type Attribute struct {
	Name string
	Type string
	Use string // required/optional/prohibited
	Default string
	Fixed string
	Annotation Annotation
}

// Parse parses an XSD document.
func Parse(r io.Reader) (*Schema, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseBytes(data)
}

func ParseBytes(data []byte) (*Schema, error) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	root, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	s := &Schema{
		TargetNamespace: attr(root, "targetNamespace"),
		ElementFormDefault: attr(root, "elementFormDefault"),
		AttributeFormDefault: attr(root, "attributeFormDefault"),
	}
	for _, c := range root.Children {
		switch c.Name {
		case "complexType":
			s.ComplexTypes = append(s.ComplexTypes, parseComplexType(c))
		case "simpleType":
			s.SimpleTypes = append(s.SimpleTypes, parseSimpleType(c))
		case "group":
			s.Groups = append(s.Groups, parseGroup(c))
		case "attributeGroup":
			s.AttributeGroups = append(s.AttributeGroups, parseAttributeGroup(c))
		case "element":
			s.Elements = append(s.Elements, parseElement(c))
		case "import":
			s.Imports = append(s.Imports, attr(c, "schemaLocation"))
		}
	}
	return s, nil
}

type node struct {
	Name string
	Space string
	Attrs map[string]string
	Children []*node
	Text string
}

func readNode(dec *xml.Decoder) (*node, error) {
	var root *node
	var stack []*node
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
			n := &node{Name: t.Name.Local, Space: t.Name.Space, Attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.Attrs[a.Name.Local] = a.Value
				n.Attrs[a.Name.Space+":"+a.Name.Local] = a.Value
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

func local(s string) string { return s }

func attr(n *node, k string) string { return n.Attrs[k] }

func parseAnnotation(n *node) Annotation {
	var a Annotation
	for _, c := range n.Children {
		if c.Name == "annotation" {
			for _, cc := range c.Children {
				switch cc.Name {
				case "documentation":
					a.Documentation = strings.TrimSpace(cc.Text)
				case "appinfo":
					a.Appinfo = append(a.Appinfo, Appinfo{Source: attr(cc, "source"), Text: strings.TrimSpace(cc.Text)})
				}
			}
		}
	}
	return a
}

func parseComplexType(n *node) *ComplexType {
	ct := &ComplexType{
		Name: attr(n, "name"),
		Abstract: attr(n, "abstract") == "true",
		Mixed: attr(n, "mixed") == "true",
		Annotation: parseAnnotation(n),
	}
	var walk func(n *node, top bool)
	walk = func(n *node, top bool) {
		for _, c := range n.Children {
			switch c.Name {
			case "sequence":
				if top {
					g := parseGroup(c)
					ct.Sequence = g
				} else {
					walk(c, false)
				}
			case "choice":
				if top {
					g := parseGroup(c)
					ct.Choice = g
				} else {
					walk(c, false)
				}
			case "group":
				if ref := attr(c, "ref"); ref != "" {
					ct.GroupRefs = append(ct.GroupRefs, stripPrefix(ref))
				}
			case "attributeGroup":
				if ref := attr(c, "ref"); ref != "" {
					ct.AttributeGroupRefs = append(ct.AttributeGroupRefs, stripPrefix(ref))
				}
			case "attribute":
				ct.Attributes = append(ct.Attributes, parseAttribute(c))
			case "simpleContent":
				for _, sc := range c.Children {
					if sc.Name == "extension" || sc.Name == "restriction" {
						ct.SimpleContentBase = stripPrefix(attr(sc, "base"))
						for _, a := range sc.Children {
							if a.Name == "attribute" {
								ct.SimpleContentExtensionAttrs = append(ct.SimpleContentExtensionAttrs, parseAttribute(a))
							}
						}
					}
				}
			case "any":
				ct.Any = true
			}
		}
	}
	walk(n, true)
	return ct
}

func parseSimpleType(n *node) *SimpleType {
	st := &SimpleType{Name: attr(n, "name"), Annotation: parseAnnotation(n)}
	for _, c := range n.Children {
		if c.Name == "restriction" {
			r := &Restriction{Base: stripPrefix(attr(c, "base"))}
			for _, cc := range c.Children {
				switch cc.Name {
				case "enumeration":
					r.Enumeration = append(r.Enumeration, attr(cc, "value"))
				case "pattern":
					r.Pattern = attr(cc, "value")
				case "minInclusive":
					r.MinInclusive = attr(cc, "value")
				case "maxInclusive":
					r.MaxInclusive = attr(cc, "value")
				}
			}
			st.Restriction = r
			st.Base = r.Base
		} else if c.Name == "list" {
			st.Base = stripPrefix(attr(c, "itemType"))
		}
	}
	return st
}

func parseGroup(n *node) *Group {
	g := &Group{
		Name: attr(n, "name"),
		Annotation: parseAnnotation(n),
		MaxOccurs: attr(n, "maxOccurs"),
		MinOccurs: attr(n, "minOccurs"),
	}
	var walk func(n *node, intoSeq bool)
	walk = func(n *node, intoSeq bool) {
		for _, c := range n.Children {
			switch c.Name {
			case "element":
				g.Sequence = append(g.Sequence, parseElement(c))
			case "group":
				if ref := attr(c, "ref"); ref != "" {
					g.GroupRefs = append(g.GroupRefs, stripPrefix(ref))
				}
			case "sequence":
				walk(c, true)
			case "choice":
				// collect choice children into Sequence too; parseElement keeps inner choice
				choiceNodes := choiceChildren(c)
				g.Sequence = append(g.Sequence, choiceNodes...)
			}
		}
	}
	walk(n, false)
	return g
}

func choiceChildren(c *node) []*Element {
	var out []*Element
	for _, cc := range c.Children {
		if cc.Name == "element" {
			out = append(out, parseElement(cc))
		}
	}
	return out
}

func parseElement(n *node) *Element {
	e := &Element{
		Name: attr(n, "name"),
		Type: stripPrefix(attr(n, "type")),
		Ref: stripPrefix(attr(n, "ref")),
		MinOccurs: attr(n, "minOccurs"),
		MaxOccurs: attr(n, "maxOccurs"),
		Nillable: attr(n, "nillable") == "true",
		Annotation: parseAnnotation(n),
	}
	for _, c := range n.Children {
		switch c.Name {
		case "complexType":
			e.ComplexType = parseComplexType(c)
		case "simpleType":
			e.SimpleType = parseSimpleType(c)
		case "choice":
			e.Choice = choiceChildren(c)
		}
	}
	return e
}

func parseAttribute(n *node) *Attribute {
	return &Attribute{
		Name: attr(n, "name"),
		Type: stripPrefix(attr(n, "type")),
		Use: attr(n, "use"),
		Default: attr(n, "default"),
		Fixed: attr(n, "fixed"),
		Annotation: parseAnnotation(n),
	}
}

func parseAttributeGroup(n *node) *AttributeGroup {
	ag := &AttributeGroup{Name: attr(n, "name"), Annotation: parseAnnotation(n)}
	for _, c := range n.Children {
		switch c.Name {
		case "attribute":
			ag.Attributes = append(ag.Attributes, parseAttribute(c))
		case "attributeGroup":
			if ref := attr(c, "ref"); ref != "" {
				ag.AttributeGroupRefs = append(ag.AttributeGroupRefs, stripPrefix(ref))
			}
		}
	}
	return ag
}

func stripPrefix(s string) string {
	if i := strings.Index(s, ":"); i >= 0 {
		return s[i+1:]
	}
	return s
}

