package ecore

import "fmt"

// EObject is a model instance conforming to an EClass.
type EObject interface {
	EClass() *EClass
	EContainer() EObject
	EContainingFeature() EStructuralFeature
	EContainerFeatureID() int
	EResource() *EResource
	EContents() []EObject
	EAllContents() []EObject
	ECrossReferences() []EObject
	EGet(feature EStructuralFeature) any
	EGetByName(name string) any
	ESet(feature EStructuralFeature, value any)
	ESetByName(name string, value any)
	EIsSet(feature EStructuralFeature) bool
	EUnset(feature EStructuralFeature)
	EIsProxy() bool
	EURI() string
	EAdapters() []EAdapter
	AddAdapter(EAdapter)
	RemoveAdapter(EAdapter)
	ENotify(*ENotification)
	EInvoke(op *EOperation, args []any) (any, error)
}

// EAdapter receives change notifications.
type EAdapter interface {
	NotifyChanged(*ENotification)
}

// ENotification kinds.
const (
	NotificationSet = iota
	NotificationUnset
	NotificationAdd
	NotificationRemove
	NotificationAddMany
	NotificationRemoveMany
	NotificationMove
	NotificationRemoveAll
)

// ENotification describes a change.
type ENotification struct {
	Notifier  EObject
	Feature   EStructuralFeature
	FeatureID int
	EventType int
	OldValue  any
	NewValue  any
	Position  int
}

// EReferenceProxy is an unresolved cross-reference placeholder (EMF proxy).
type EReferenceProxy struct {
	proxyURI string
	eClass   *EClass
	target   EObject
}

func NewEReferenceProxy(proxyURI string, eClass *EClass) *EReferenceProxy {
	return &EReferenceProxy{proxyURI: proxyURI, eClass: eClass}
}

func (p *EReferenceProxy) ProxyURI() string { return p.proxyURI }
func (p *EReferenceProxy) Target() EObject  { return p.target }
func (p *EReferenceProxy) SetTarget(t EObject) { p.target = t }
func (p *EReferenceProxy) EIsProxy() bool   { return p.target == nil }

// DynamicEObject is a reflective EObject instance.
type DynamicEObject struct {
	eClass      *EClass
	container   EObject
	containingFeature EStructuralFeature
	containerFeatureID int
	eResource   *EResource
	values      map[string]any       // feature name -> value; many => []EObject
	isSet       map[string]bool
	proxy       bool
	proxyURI    string
	adapters    []EAdapter
	extra       map[string]any       // retained unknown content/attributes
	extraNames  []string             // original XML names for unknowns
	sourceOrder []string             // captured document order of children
	mixed       []MixedItem          // mixed-content stream
	attributes  map[string]string    // raw XML attributes not modeled
	unknownChildren []UnknownChild   // unknown child elements retained
}

// MixedItem is one item of mixed content.
type MixedItem struct {
	Kind  string // "text" or "element"
	Text  string
	Value EObject
}

// UnknownChild retains an unrecognized child element for round-trip.
type UnknownChild struct {
	Name       string
	Attributes map[string]string
	Text       string
	Children   []UnknownChild
	Raw        string
}

func NewDynamicEObject(eClass *EClass) *DynamicEObject {
	return &DynamicEObject{
		eClass: eClass,
		values: map[string]any{},
		isSet:  map[string]bool{},
		extra:  map[string]any{},
		attributes: map[string]string{},
	}
}

func (o *DynamicEObject) EClass() *EClass { return o.eClass }

func (o *DynamicEObject) EContainer() EObject { return o.container }
func (o *DynamicEObject) SetEContainer(c EObject, f EStructuralFeature) {
	o.container = c
	o.containingFeature = f
}
func (o *DynamicEObject) EContainingFeature() EStructuralFeature { return o.containingFeature }
func (o *DynamicEObject) EContainerFeatureID() int {
	if o.containingFeature == nil {
		return -1
	}
	return o.containingFeature.FeatureID()
}
func (o *DynamicEObject) EResource() *EResource { return o.eResource }
func (o *DynamicEObject) SetEResource(r *EResource) { o.eResource = r }

func (o *DynamicEObject) EIsProxy() bool { return o.proxy }
func (o *DynamicEObject) SetProxy(b bool) { o.proxy = b }
func (o *DynamicEObject) EURI() string { return o.proxyURI }
func (o *DynamicEObject) SetEURI(u string) { o.proxyURI = u }

func (o *DynamicEObject) EAdapters() []EAdapter { return o.adapters }
func (o *DynamicEObject) AddAdapter(a EAdapter) { o.adapters = append(o.adapters, a) }
func (o *DynamicEObject) RemoveAdapter(a EAdapter) {
	for i, x := range o.adapters {
		if x == a {
			o.adapters = append(o.adapters[:i], o.adapters[i+1:]...)
			return
		}
	}
}
func (o *DynamicEObject) ENotify(n *ENotification) {
	for _, a := range o.adapters {
		a.NotifyChanged(n)
	}
}

func (o *DynamicEObject) EInvoke(op *EOperation, args []any) (any, error) {
	return nil, fmt.Errorf("ecore: no invocation delegate for operation %q on %s", op.Name, o.eClass.Name())
}

// --- feature access ---

func (o *DynamicEObject) resolveFeature(f EStructuralFeature) EStructuralFeature { return f }

func (o *DynamicEObject) EGet(feature EStructuralFeature) any {
	if feature == nil {
		return nil
	}
	name := feature.Name()
	if v, ok := o.values[name]; ok {
		return v
	}
	if a, ok := feature.(*EAttribute); ok {
		return a.DefaultValue()
	}
	return nil
}

func (o *DynamicEObject) EGetByName(name string) any {
	f := o.eClass.EFeature(name)
	if f == nil {
		if v, ok := o.extra[name]; ok {
			return v
		}
		return nil
	}
	return o.EGet(f)
}

func (o *DynamicEObject) ESet(feature EStructuralFeature, value any) {
	if feature == nil {
		return
	}
	name := feature.Name()
	old := o.values[name]
	o.values[name] = value
	o.isSet[name] = true
	// containment bookkeeping
	if ref, ok := feature.(*EReference); ok && ref.Containment() {
		o.setContainerOnChildren(ref, value)
	}
	o.ENotify(&ENotification{Notifier: o, Feature: feature, EventType: NotificationSet, OldValue: old, NewValue: value})
}

func (o *DynamicEObject) setContainerOnChildren(ref *EReference, value any) {
	assign := func(v any) {
		if child, ok := v.(EObject); ok {
			if d, ok := child.(*DynamicEObject); ok {
				d.SetEContainer(o, ref)
			}
		}
	}
	switch v := value.(type) {
	case []EObject:
		for _, c := range v {
			assign(c)
		}
	case EObject:
		assign(v)
	}
}

func (o *DynamicEObject) ESetByName(name string, value any) {
	f := o.eClass.EFeature(name)
	if f == nil {
		o.extra[name] = value
		return
	}
	o.ESet(f, value)
}

func (o *DynamicEObject) EIsSet(feature EStructuralFeature) bool {
	if feature == nil {
		return false
	}
	return o.isSet[feature.Name()]
}

func (o *DynamicEObject) EUnset(feature EStructuralFeature) {
	if feature == nil {
		return
	}
	name := feature.Name()
	delete(o.values, name)
	delete(o.isSet, name)
	o.ENotify(&ENotification{Notifier: o, Feature: feature, EventType: NotificationUnset})
}

func (o *DynamicEObject) EContents() []EObject {
	var out []EObject
	for _, f := range o.eClass.EReferences() {
		if !f.Containment() {
			continue
		}
		collectEObjects(o.values[f.Name()], &out)
	}
	return out
}

func collectEObjects(v any, out *[]EObject) {
	switch t := v.(type) {
	case EObject:
		*out = append(*out, t)
	case []EObject:
		*out = append(*out, t...)
	}
}

func (o *DynamicEObject) EAllContents() []EObject {
	var out []EObject
	var walk func(EObject)
	walk = func(e EObject) {
		for _, c := range e.EContents() {
			out = append(out, c)
			walk(c)
		}
	}
	walk(o)
	return out
}

func (o *DynamicEObject) ECrossReferences() []EObject {
	var out []EObject
	for _, f := range o.eClass.EReferences() {
		if f.Containment() {
			continue
		}
		collectEObjects(o.values[f.Name()], &out)
	}
	// unknown retained references
	return out
}

// --- retained unknown data ---

func (o *DynamicEObject) RawAttributes() map[string]string { return o.attributes }
func (o *DynamicEObject) SetRawAttribute(k, v string)      { o.attributes[k] = v }
func (o *DynamicEObject) UnknownChildren() []UnknownChild  { return o.unknownChildren }
func (o *DynamicEObject) AddUnknownChild(u UnknownChild)   { o.unknownChildren = append(o.unknownChildren, u) }
func (o *DynamicEObject) Mixed() []MixedItem                { return o.mixed }
func (o *DynamicEObject) SetMixed(m []MixedItem)            { o.mixed = m }
func (o *DynamicEObject) SourceOrder() []string             { return o.sourceOrder }
func (o *DynamicEObject) AddSourceOrder(s string)           { o.sourceOrder = append(o.sourceOrder, s) }
func (o *DynamicEObject) Extra() map[string]any             { return o.extra }

// ShortName returns Referrable.shortName if present (ARTop convenience).
func (o *DynamicEObject) ShortName() string {
	if s, ok := o.EGetByName("shortName").(string); ok {
		return s
	}
	return ""
}

// Get is a generic value accessor (metamodel-style).
func (o *DynamicEObject) Get(name string) any { return o.EGetByName(name) }

// Set is a generic value setter.
func (o *DynamicEObject) Set(name string, value any) { o.ESetByName(name, value) }
