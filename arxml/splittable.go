package arxml

import (
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

// MergeSplitable merges <<atpSplitable>> re-declarations of the same element
// across resources. Two elements with the same AUTOSAR path (and concrete
// class) are merged; containment children are concatenated, attributes unioned.
func MergeSplitable(rs *ecore.EResourceSet) {
	// index by path -> object
	byPath := map[string]ecore.EObject{}
	for _, res := range rs.Resources() {
		if root := res.Root(); root != nil {
			for _, o := range root.EAllContents() {
				p := arPath(o)
				if p == "" {
					continue
				}
				key := p + "\x00" + o.EClass().Name()
				if existing, ok := byPath[key]; ok && existing != o {
					mergeInto(existing, o)
					removeFromParent(o)
				} else {
					byPath[key] = o
				}
			}
		}
	}
}

func mergeInto(dst, src ecore.EObject) {
	dc, _ := dst.(*ecore.DynamicEObject)
	sc, _ := src.(*ecore.DynamicEObject)
	for _, f := range src.EClass().EAllStructuralFeatures() {
		if !src.EIsSet(f) {
			continue
		}
		v := src.EGet(f)
		switch feat := f.(type) {
		case *ecore.EReference:
			if feat.Containment() {
				// concatenate children
				children := toObjList(v)
				cur := toObjList(dst.EGet(f))
				for _, c := range children {
					cur = append(cur, c)
				}
				dst.ESet(f, cur)
				for _, c := range children {
					if d, ok := c.(*ecore.DynamicEObject); ok {
						d.SetEContainer(dst, feat)
					}
				}
			} else {
				dst.ESet(f, v)
			}
		case *ecore.EAttribute:
			// don't overwrite set attribute unless unset on dst
			if !dst.EIsSet(f) || isEmptyScalar(dst.EGet(f)) {
				dst.ESet(f, v)
			}
		}
	}
	if sc != nil && dc != nil {
		for k, v := range sc.RawAttributes() {
			dc.SetRawAttribute(k, v)
		}
		for _, u := range sc.UnknownChildren() {
			dc.AddUnknownChild(u)
		}
	}
}

func removeFromParent(o ecore.EObject) {
	parent := o.EContainer()
	if parent == nil {
		return
	}
	f := o.EContainingFeature()
	if f == nil {
		return
	}
	if ref, ok := f.(*ecore.EReference); ok {
		cur := toObjList(parent.EGet(ref))
		var out []ecore.EObject
		for _, c := range cur {
			if c != o {
				out = append(out, c)
			}
		}
		if ref.Many() {
			parent.ESet(ref, out)
		} else if len(out) > 0 {
			parent.ESet(ref, out[0])
		} else {
			parent.EUnset(ref)
		}
	}
}

func arPath(o ecore.EObject) string {
	var parts []string
	for cur := o; cur != nil; cur = cur.EContainer() {
		if cur.EClass().EAttributeByName("shortName") != nil {
			if s, ok := cur.EGet(cur.EClass().EAttributeByName("shortName")).(string); ok && s != "" {
				parts = append([]string{s}, parts...)
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}

func isEmptyScalar(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return s == ""
	}
	return false
}

func toObjList(v any) []ecore.EObject {
	switch t := v.(type) {
	case ecore.EObject:
		return []ecore.EObject{t}
	case []ecore.EObject:
		return t
	}
	return nil
}
