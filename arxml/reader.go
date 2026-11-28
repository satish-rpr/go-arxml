package arxml

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

// Options controls parsing.
type Options struct {
	Strict      bool
	KeepUnknown bool
	ResolveRefs bool
	Schema      string
	Namespace   string
	Metamodel   *ecore.EPackage
}

// Reader parses ARXML into an ecore.EResourceSet.
type Reader struct {
	pkg     *ecore.EPackage
	rs      *ecore.EResourceSet
	diags   []ecore.Diagnostic
	pending []*refJob
	opts    Options
}

type refJob struct {
	src      *ecore.DynamicEObject
	feature  *ecore.EReference
	raw      string
	dest     string
	location string
}

func NewReader(pkg *ecore.EPackage, rs *ecore.EResourceSet, opts Options) *Reader {
	if rs == nil {
		rs = ecore.NewEResourceSet()
	}
	if !opts.Strict {
		opts.KeepUnknown = true
	}
	return &Reader{pkg: pkg, rs: rs, opts: opts}
}

func (r *Reader) ResourceSet() *ecore.EResourceSet { return r.rs }
func (r *Reader) Diagnostics() []ecore.Diagnostic  { return r.diags }

func (r *Reader) add(sev int, msg, loc string) {
	r.diags = append(r.diags, ecore.Diagnostic{Severity: sev, Message: msg, Location: loc})
}

type frame struct {
	obj      *ecore.DynamicEObject
	feat     ecore.EStructuralFeature
	name     string
	isRef    bool
	job      *refJob
	text     strings.Builder
	hadChild bool
	scalar   bool
	wrapper  bool
}

func (r *Reader) Read(src io.Reader, uri string) (*ecore.EResource, error) {
	res := ecore.NewEResource(uri)
	dec := xml.NewDecoder(src)
	var stack []*frame

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			r.add(ecore.SeverityError, err.Error(), uri)
			if r.opts.Strict {
				return res, err
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if len(stack) == 0 {
				captureRoot(res, t)
			}
			var parent *frame
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			var feat ecore.EStructuralFeature
			if parent != nil && parent.obj != nil {
				feat = FeatureByXML(parent.obj.EClass(), name)
			}
			if parent != nil {
				parent.hadChild = true
			}

			// 1) non-containment reference element (e.g. <FOO-REF DEST=...>path</FOO-REF>)
			if ref, ok := feat.(*ecore.EReference); ok && !ref.Containment() {
				job := &refJob{src: parent.obj, feature: ref, location: uri + "#" + name}
				for _, a := range t.Attr {
					if a.Name.Local == "DEST" {
						job.dest = a.Value
					}
				}
				r.pending = append(r.pending, job)
				stack = append(stack, &frame{name: name, isRef: true, job: job})
				continue
			}

			// 2) scalar attribute element (e.g. <SHORT-NAME>) -> EAttribute on parent
			if attr, ok := feat.(*ecore.EAttribute); ok {
				stack = append(stack, &frame{name: name, feat: attr, scalar: true})
				continue
			}

			// 3) container wrapper (e.g. <PORTS>, <ELEMENTS>, <AR-PACKAGES>)
			if FindClassByXML(r.pkg, name) == nil && !xsiTypeSet(t) && parent != nil {
				if ref, ok := feat.(*ecore.EReference); ok && ref.Containment() {
					stack = append(stack, &frame{name: name, feat: ref, obj: parent.obj, wrapper: true, hadChild: true})
					continue
				}
			}

			// 4) concrete child object
			eClass := r.classForElement(parentObj(parent), feat, name, t)
			obj := ecore.NewDynamicEObject(eClass)
			applyAttributes(obj, t)
			retainUnknownAttrs(obj, t)

			attachTarget := parentObj(parent)
			var attachFeature ecore.EStructuralFeature
			if parent != nil && parent.wrapper {
				attachFeature = parent.feat
			} else {
				attachFeature = feat
				if attachFeature == nil {
					attachFeature = findFeatureOnParent(parent, name)
				}
			}
			if ref, ok := attachFeature.(*ecore.EReference); ok && ref.Containment() && attachTarget != nil {
				addContained(attachTarget, ref, obj)
			}

			if len(stack) == 0 {
				res.Contents = append(res.Contents, obj)
				obj.SetEResource(res)
			}
			stack = append(stack, &frame{obj: obj, feat: feat, name: name})

		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			f := stack[len(stack)-1]
			txt := strings.TrimSpace(f.text.String())

			// reference element end
			if f.isRef {
				if f.job != nil {
					f.job.raw = txt
				}
				stack = stack[:len(stack)-1]
				continue
			}
			// scalar attribute element end
			if f.scalar {
				if len(stack) >= 2 {
					p := stack[len(stack)-2]
					if attr, ok := f.feat.(*ecore.EAttribute); ok && p.obj != nil {
						p.obj.ESet(attr, coerceScalar(attr, txt))
					}
				}
				stack = stack[:len(stack)-1]
				continue
			}
			// wrapper end
			if f.wrapper {
				stack = stack[:len(stack)-1]
				continue
			}
			// unknown scalar child retention on synthesized objects
			if f.obj != nil && !f.hadChild && txt != "" && f.feat == nil && isSynthesizedKnown(f.obj) {
				f.obj.SetRawAttribute("#text", txt)
			}
			stack = stack[:len(stack)-1]

		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}

	res.EPackage = r.pkg
	r.rs.Add(res)
	r.resolveReferences(res)
	return res, nil
}

func parentObj(f *frame) *ecore.DynamicEObject {
	if f == nil {
		return nil
	}
	return f.obj
}

func findFeatureOnParent(parent *frame, name string) ecore.EStructuralFeature {
	if parent == nil || parent.obj == nil {
		return nil
	}
	return FeatureByXML(parent.obj.EClass(), name)
}

func xsiTypeSet(t xml.StartElement) bool {
	for _, a := range t.Attr {
		if a.Name.Local == "type" {
			return true
		}
	}
	return false
}

func captureRoot(res *ecore.EResource, t xml.StartElement) {
	res.Metadata["rootElement"] = t.Name.Local
	res.Metadata["rootNamespace"] = t.Name.Space
	for _, a := range t.Attr {
		if a.Name.Local == "schemaLocation" {
			res.SchemaLocation = a.Value
			res.Metadata["xsi:schemaLocation"] = a.Value
		}
		if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" {
			res.Metadata["xmlns"] = a.Value
		}
	}
}

func (r *Reader) classForElement(parent *ecore.DynamicEObject, parentFeat ecore.EStructuralFeature, name string, t xml.StartElement) *ecore.EClass {
	for _, a := range t.Attr {
		if a.Name.Local == "type" && (a.Name.Space == "http://www.w3.org/2001/XMLSchema-instance" || strings.HasPrefix(a.Name.Local, "xsi")) {
			tn := a.Value
			if i := strings.Index(tn, ":"); i >= 0 {
				tn = tn[i+1:]
			}
			if c := FindClassByXML(r.pkg, tn); c != nil {
				return c
			}
		}
	}
	if c := FindClassByXML(r.pkg, name); c != nil {
		return c
	}
	if parentFeat != nil {
		if ref, ok := parentFeat.(*ecore.EReference); ok {
			if c, ok := ref.EType().(*ecore.EClass); ok && !c.Abstract() {
				return c
			}
		}
	}
	c := ecore.NewEClass(lowerCamel(name))
	c.AddAnnotation(&ecore.EAnnotation{Source: artopNS, Details: map[string]string{"xml.name": name, "synthesized": "true"}})
	return c
}

func applyAttributes(obj *ecore.DynamicEObject, t xml.StartElement) {
	for _, a := range t.Attr {
		f := FeatureByXML(obj.EClass(), a.Name.Local)
		if attr, ok := f.(*ecore.EAttribute); ok {
			obj.ESet(attr, coerceScalar(attr, a.Value))
		}
	}
}

func retainUnknownAttrs(obj *ecore.DynamicEObject, t xml.StartElement) {
	for _, a := range t.Attr {
		if a.Name.Local == "type" || a.Name.Local == "schemaLocation" || strings.HasPrefix(a.Name.Local, "xmlns") {
			continue
		}
		if FeatureByXML(obj.EClass(), a.Name.Local) == nil {
			obj.SetRawAttribute(a.Name.Local, a.Value)
		}
	}
}

func addContained(parent *ecore.DynamicEObject, ref *ecore.EReference, child *ecore.DynamicEObject) {
	child.SetEContainer(parent, ref)
	if ref.Many() {
		cur, _ := parent.EGet(ref).([]ecore.EObject)
		cur = append(cur, child)
		parent.ESet(ref, cur)
	} else {
		parent.ESet(ref, child)
	}
}

func isSynthesizedKnown(o *ecore.DynamicEObject) bool {
	if o.EClass() == nil {
		return false
	}
	return annotationDetail(o.EClass().EAnnotations(), artopNS, "synthesized") == "true"
}

func (r *Reader) resolveReferences(res *ecore.EResource) {
	for _, job := range r.pending {
		raw := strings.TrimSpace(job.raw)
		if raw == "" {
			continue
		}
		target := r.rs.FindByPath(raw)
		if target == nil {
			r.add(ecore.SeverityWarning, fmt.Sprintf("unresolved reference %q (DEST=%s)", raw, job.dest), job.location)
			proxy := ecore.NewDynamicEObject(targetClass(job.feature))
			proxy.SetProxy(true)
			proxy.SetEURI(raw)
			setReference(job.src, job.feature, proxy)
			continue
		}
		setReference(job.src, job.feature, target)
	}
}

func targetClass(ref *ecore.EReference) *ecore.EClass {
	if c, ok := ref.EType().(*ecore.EClass); ok {
		return c
	}
	return ecore.NewEClass("ARObject")
}

func setReference(src *ecore.DynamicEObject, ref *ecore.EReference, target ecore.EObject) {
	if ref.Many() {
		cur, _ := src.EGet(ref).([]ecore.EObject)
		cur = append(cur, target)
		src.ESet(ref, cur)
	} else {
		src.ESet(ref, target)
	}
}
