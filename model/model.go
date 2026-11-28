// Package model provides a metamodel-style API on top of the ARTop
// Ecore metamodel. All types are thin wrappers over ecore.EObject; raw
// EMF-style reflection remains available.
package model

import (
	"io"
	"os"
	"strings"

	"github.com/satish-rpr/go-arxml/arxml"
	"github.com/satish-rpr/go-arxml/ecore"
)

// EObject is the base model instance.
type EObject = ecore.EObject

// ---- helpers ----

func shortName(o EObject) string {
	if o == nil {
		return ""
	}
	if f := o.EClass().EAttributeByName("shortName"); f != nil {
		if s, ok := o.EGet(f).(string); ok {
			return s
		}
	}
	return ""
}

func getObj(o EObject, feature string) EObject {
	if o == nil {
		return nil
	}
	f := o.EClass().EFeature(feature)
	if f == nil {
		return nil
	}
	if v, ok := o.EGet(f).(EObject); ok {
		return v
	}
	return nil
}

func getList(o EObject, feature string) []EObject {
	if o == nil {
		return nil
	}
	f := o.EClass().EFeature(feature)
	if f == nil {
		return nil
	}
	if v, ok := o.EGet(f).([]EObject); ok {
		return v
	}
	if v, ok := o.EGet(f).(EObject); ok && v != nil {
		return []EObject{v}
	}
	return nil
}

func getStr(o EObject, feature string) string {
	if o == nil {
		return ""
	}
	f := o.EClass().EFeature(feature)
	if f == nil {
		return ""
	}
	if s, ok := o.EGet(f).(string); ok {
		return s
	}
	return ""
}

func setStr(o EObject, feature, val string) {
	if o == nil {
		return
	}
	if f := o.EClass().EAttributeByName(feature); f != nil {
		o.ESet(f, val)
	}
}

// ---- wrapped types ----

// Referrable base.
type Referrable struct{ EObject }

func (r Referrable) ShortName() string { return shortName(r.EObject) }
func (r Referrable) SetShortName(s string) { setStr(r.EObject, "shortName", s) }
func (r Referrable) Category() string    { return getStr(r.EObject, "category") }
func (r Referrable) SetCategory(s string) { setStr(r.EObject, "category", s) }

// Identifiable.
type Identifiable struct{ Referrable }

func (i Identifiable) UUID() string { return getStr(i.EObject, "uuid") }
func (i Identifiable) AdminData() EObject { return getObj(i.EObject, "adminData") }
func (i Identifiable) Annotations() []EObject { return getList(i.EObject, "annotation") }

// ARElement.
type ARElement struct{ Identifiable }

// Autosar is the ARXML root.
type Autosar struct{ EObject }

func (a Autosar) ARPackage() []*ARPackage { return wrapPkgs(getList(a.EObject, "arPackage")) }
func (a Autosar) ArPackages() []*ARPackage { return a.ARPackage() }
func (a Autosar) AdminData() EObject      { return getObj(a.EObject, "adminData") }

// ARPackage.
type ARPackage struct{ EObject }

func wrapPkgs(in []EObject) []*ARPackage {
	out := make([]*ARPackage, 0, len(in))
	for _, o := range in {
		out = append(out, &ARPackage{o})
	}
	return out
}

func (p *ARPackage) ShortName() string { return shortName(p.EObject) }
func (p *ARPackage) SetShortName(s string) { setStr(p.EObject, "shortName", s) }
func (p *ARPackage) Category() string  { return getStr(p.EObject, "category") }
func (p *ARPackage) ARPackage() []*ARPackage { return wrapPkgs(getList(p.EObject, "arPackage")) }
func (p *ARPackage) ArPackages() []*ARPackage { return p.ARPackage() }
func (p *ARPackage) Element() []EObject { return getList(p.EObject, "element") }
func (p *ARPackage) Elements() []EObject { return p.Element() }
func (p *ARPackage) QualifiedName() string { return QualifiedName(p.EObject) }

func (p *ARPackage) AddElement(o EObject) {
	if f := p.EObject.EClass().EReferenceByName("element"); f != nil {
		list, _ := p.EObject.EGet(f).([]EObject)
		list = append(list, o)
		p.EObject.ESet(f, list)
	}
}

// ---- software component types ----

type SwComponentType struct{ EObject }

func (s SwComponentType) Ports() []EObject { return getList(s.EObject, "port") }
func (s SwComponentType) ShortName() string { return shortName(s.EObject) }

type AtomicSwComponentType struct{ SwComponentType }
type ApplicationSwComponentType struct{ AtomicSwComponentType }

func (s ApplicationSwComponentType) InternalBehaviors() []EObject { return getList(s.EObject, "internalBehavior") }

type SwcInternalBehavior struct{ EObject }
func (b SwcInternalBehavior) Runnables() []EObject { return getList(b.EObject, "runnable") }
func (b SwcInternalBehavior) Events() []EObject    { return getList(b.EObject, "event") }

type RunnableEntity struct{ EObject }
func (r RunnableEntity) ShortName() string { return shortName(r.EObject) }

// ---- ports ----

type PortPrototype struct{ EObject }
func (p PortPrototype) ShortName() string { return shortName(p.EObject) }

type PPortPrototype struct{ PortPrototype }
func (p PPortPrototype) ProvidedInterface() EObject { return getObj(p.EObject, "providedInterface") }

type RPortPrototype struct{ PortPrototype }
func (p RPortPrototype) RequiredInterface() EObject { return getObj(p.EObject, "requiredInterface") }

type PRPortPrototype struct{ PortPrototype }

// ---- interfaces ----

type PortInterface struct{ EObject }
type SenderReceiverInterface struct{ PortInterface }
type ClientServerInterface struct{ PortInterface }
func (c ClientServerInterface) Operations() []EObject { return getList(c.EObject, "operation") }

// ---- system ----

type System struct{ EObject }
type CompositionSwComponentType struct{ EObject }
func (c CompositionSwComponentType) Components() []EObject { return getList(c.EObject, "component") }
func (c CompositionSwComponentType) Connectors() []EObject { return getList(c.EObject, "connector") }
type SwComponentPrototype struct{ EObject }
func (s SwComponentPrototype) Type() EObject { return getObj(s.EObject, "type") }
type PortConnector struct{ EObject }

// QualifiedName computes the AUTOSAR path /Pkg/Sub/Name.
func QualifiedName(o EObject) string {
	var parts []string
	for cur := o; cur != nil; cur = cur.EContainer() {
		if n := shortName(cur); n != "" {
			parts = append([]string{n}, parts...)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}

// ---- workspace ----

// Workspace is a multi-file AUTOSAR project (metamodel `Workspace`).
type Workspace struct {
	rs     *ecore.EResourceSet
	pkg    *ecore.EPackage
	opts   arxml.Options
	diags  []ecore.Diagnostic
	schema arxml.SchemaInfo
}

// OpenWorkspace creates an empty workspace bound to a metamodel.
func OpenWorkspace(pkg *ecore.EPackage, opts arxml.Options) *Workspace {
	return &Workspace{rs: ecore.NewEResourceSet(), pkg: pkg, opts: opts}
}

// LoadARXML parses ARXML files into the workspace.
func (w *Workspace) LoadARXML(paths ...string) error {
	r := arxml.NewReader(w.pkg, w.rs, w.opts)
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = r.Read(f, p)
		f.Close()
		if err != nil {
			return err
		}
	}
	w.diags = append(w.diags, r.Diagnostics()...)
	return nil
}

// ReadARXML parses ARXML from a reader.
func (w *Workspace) ReadARXML(src io.Reader, uri string) error {
	r := arxml.NewReader(w.pkg, w.rs, w.opts)
	_, err := r.Read(src, uri)
	w.diags = append(w.diags, r.Diagnostics()...)
	return err
}

func (w *Workspace) ResourceSet() *ecore.EResourceSet { return w.rs }
func (w *Workspace) Diagnostics() []ecore.Diagnostic  { return w.diags }
func (w *Workspace) SchemaInfo() arxml.SchemaInfo     { return w.schema }

// Autosar returns the roots.
func (w *Workspace) Autosar() []Autosar {
	var out []Autosar
	for _, r := range w.rs.Resources() {
		if root := r.Root(); root != nil {
			out = append(out, Autosar{root})
		}
	}
	return out
}

// FindElement finds by AUTOSAR path.
func (w *Workspace) FindElement(path string) EObject { return w.rs.FindByPath(path) }

// FindPackage finds an ARPackage by AUTOSAR path.
func (w *Workspace) FindPackage(path string) *ARPackage {
	if o := w.rs.FindByPath(path); o != nil {
		return &ARPackage{o}
	}
	return nil
}

// Find returns all objects of metaclass name (and name filter).
func (w *Workspace) Find(metaclass, name string) []EObject {
	var out []EObject
	for _, o := range w.rs.AllContents() {
		if metaclass != "" && !strings.EqualFold(o.EClass().Name(), metaclass) {
			continue
		}
		if name != "" && shortName(o) != name {
			continue
		}
		out = append(out, o)
	}
	return out
}

// LoadARXMLFiles is a convenience alias.
func (w *Workspace) LoadARXMLFiles(paths ...string) error { return w.LoadARXML(paths...) }
