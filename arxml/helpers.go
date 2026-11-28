package arxml

import (
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

const artopNS = "http://autosar.org"

// XMLNameOfClass returns the ARXML element name for an EClass.
func XMLNameOfClass(c *ecore.EClass) string {
	if c == nil {
		return ""
	}
	if v := annotationDetail(c.EAnnotations(), artopNS, "xml.name"); v != "" {
		return v
	}
	return upperHyphen(c.Name())
}

// XMLNameOfFeature returns the ARXML element/attribute name for a feature.
func XMLNameOfFeature(f ecore.EStructuralFeature) string {
	if v := annotationDetail(f.EAnnotations(), artopNS, "xml.name"); v != "" {
		return v
	}
	return upperHyphen(f.Name())
}

// MetaclassName returns the ARTop `mmt.qualifiedName` metaclass name.
func MetaclassName(c *ecore.EClass) string { return c.Name() }

func annotationDetail(anns []*ecore.EAnnotation, source, key string) string {
	for _, a := range anns {
		if source != "" && a.Source != source {
			continue
		}
		if v, ok := a.Details[key]; ok {
			return v
		}
	}
	return ""
}

func upperHyphen(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(b.String())
}

func lowerCamel(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	var b strings.Builder
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			b.WriteString(strings.ToLower(p[:1]) + p[1:])
		} else {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}

// FindClassByXML returns an EClass whose xml.name matches (case-insensitive).
func FindClassByXML(pkg *ecore.EPackage, name string) *ecore.EClass {
	if pkg == nil {
		return nil
	}
	if c := pkg.EClass(name); c != nil {
		return c
	}
	lc := lowerCamel(name)
	if c := pkg.EClass(upperHyphenFirst(lc)); c != nil {
		return c
	}
	for _, cl := range pkg.EClassifiers() {
		c, ok := cl.(*ecore.EClass)
		if !ok {
			continue
		}
		if strings.EqualFold(XMLNameOfClass(c), name) || strings.EqualFold(c.Name(), name) {
			return c
		}
	}
	// camelCase match
	for _, cl := range pkg.EClassifiers() {
		c, ok := cl.(*ecore.EClass)
		if !ok {
			continue
		}
		if strings.EqualFold(c.Name(), lc) || strings.EqualFold(c.Name(), strings.ToUpper(lc[:1])+lc[1:]) {
			return c
		}
	}
	return nil
}

func upperHyphenFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// FeatureByXML returns a feature whose xml.name matches.
func FeatureByXML(c *ecore.EClass, name string) ecore.EStructuralFeature {
	if c == nil {
		return nil
	}
	for _, f := range c.EAllStructuralFeatures() {
		if XMLNameOfFeature(f) == name || f.Name() == name {
			return f
		}
	}
	// case-insensitive + camelCase
	lc := lowerCamel(name)
	for _, f := range c.EAllStructuralFeatures() {
		if strings.EqualFold(XMLNameOfFeature(f), name) || strings.EqualFold(f.Name(), lc) {
			return f
		}
	}
	return nil
}

