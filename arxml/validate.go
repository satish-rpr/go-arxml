package arxml

import (
	"fmt"
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

// Validate performs structural + AUTOSAR model-constraint checks on a loaded
// resource set and returns diagnostics (errors + warnings). It does not fail;
// callers decide strictness.
func Validate(rs *ecore.EResourceSet) []ecore.Diagnostic {
	var diags []ecore.Diagnostic
	add := func(sev int, msg, loc string) {
		diags = append(diags, ecore.Diagnostic{Severity: sev, Message: msg, Location: loc})
	}
	for _, res := range rs.Resources() {
		root := res.Root()
		if root == nil {
			continue
		}
		// structural
		for _, o := range root.EAllContents() {
			checkObject(o, add)
		}
		// include root
		checkObject(root, add)
		// cross-reference integrity
		for _, o := range root.EAllContents() {
			checkRefs(o, add)
		}
	}
	// AUTOSAR model constraints
	diags = append(diags, validateAutosarConstraints(rs)...)
	return diags
}

func checkObject(o ecore.EObject, add func(int, string, string)) {
	cls := o.EClass()
	loc := arPath(o)
	// required features
	for _, f := range cls.EAllStructuralFeatures() {
		if !f.Required() {
			continue
		}
		if !o.EIsSet(f) || isEmptyVal(o.EGet(f)) {
			add(ecore.SeverityError, fmt.Sprintf("required feature %s.%s missing", cls.Name(), f.Name()), loc)
		}
	}
	// multiplicity upper bound
	for _, f := range cls.EReferences() {
		if !f.Many() {
			continue
		}
		if v, ok := o.EGet(f).([]ecore.EObject); ok {
			if f.UpperBound() > 0 && len(v) > f.UpperBound() {
				add(ecore.SeverityError, fmt.Sprintf("too many %s.%s (%d > %d)", cls.Name(), f.Name(), len(v), f.UpperBound()), loc)
			}
		}
	}
	// shortName uniqueness within container
	if nameFeat := cls.EAttributeByName("shortName"); nameFeat != nil {
		if parent := o.EContainer(); parent != nil {
			name := scalar(o.EGet(nameFeat))
			siblings := o // count among parent's containment
			_ = siblings
			if name != "" {
				count := 0
				for _, c := range parent.EContents() {
					if c.EClass().EAttributeByName("shortName") != nil && scalar(c.EGet(c.EClass().EAttributeByName("shortName"))) == name {
						count++
					}
				}
				if count > 1 {
					add(ecore.SeverityError, fmt.Sprintf("duplicate shortName %q in %s", name, parent.EClass().Name()), loc)
				}
			}
		}
	}
}

func checkRefs(o ecore.EObject, add func(int, string, string)) {
	for _, f := range o.EClass().EReferences() {
		if f.Containment() {
			continue
		}
		v := o.EGet(f)
		for _, t := range toObjList(v) {
			if t == nil {
				continue
			}
			if proxy, ok := t.(interface{ EIsProxy() bool }); ok && proxy.EIsProxy() {
				add(ecore.SeverityError, fmt.Sprintf("unresolved reference %s.%s -> %s", o.EClass().Name(), f.Name(), proxyURI(t)), arPath(o))
				continue
			}
			// DEST/type compatibility
			if f.EType() != nil {
				if c, ok := f.EType().(*ecore.EClass); ok {
					if !c.IsSuperTypeOf(t.EClass()) {
						add(ecore.SeverityError, fmt.Sprintf("reference %s.%s target %s not a %s", o.EClass().Name(), f.Name(), t.EClass().Name(), c.Name()), arPath(o))
					}
				}
			}
		}
	}
}

func proxyURI(o ecore.EObject) string {
	if d, ok := o.(*ecore.DynamicEObject); ok {
		return d.EURI()
	}
	return ""
}

// validateAutosarConstraints implements a subset of AUTOSAR_TR_AutosarModelConstraints.
func validateAutosarConstraints(rs *ecore.EResourceSet) []ecore.Diagnostic {
	var diags []ecore.Diagnostic
	roots := rs.AllContents()
	// shortName pattern: [a-zA-Z][a-zA-Z0-9_]*
	for _, o := range roots {
		if f := o.EClass().EAttributeByName("shortName"); f != nil {
			s := scalar(o.EGet(f))
			if s != "" && !isValidIdentifier(s) {
				diags = append(diags, ecore.Diagnostic{Severity: ecore.SeverityWarning, Message: fmt.Sprintf("shortName %q is not a valid AUTOSAR Identifier", s), Location: arPath(o)})
			}
		}
	}
	// ARPackage: SHORT-NAME required; nothing else
	// references DEST compatibility handled in checkRefs
	_ = strings.TrimSpace
	return diags
}

func isValidIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
				return false
			}
			continue
		}
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

func scalar(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func isEmptyVal(v any) bool {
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

// XSDValidate validates ARXML structure against the generated Ecore metamodel
// (a structural subset of XSD validation since no external XSD engine is used).
func XSDValidate(schemaXML []byte, arxmlXML []byte, pkg *ecore.EPackage) []ecore.Diagnostic {
	if pkg == nil {
		return nil
	}
	rs := ecore.NewEResourceSet()
	r := NewReader(pkg, rs, Options{Strict: false})
	_, _ = r.Read(strings.NewReader(string(arxmlXML)), "xsd-validate.arxml")
	var out []ecore.Diagnostic
	out = append(out, r.Diagnostics()...)
	out = append(out, Validate(rs)...)
	return out
}
