// Package ecore implements a minimal, dependency-free runtime for the
// Eclipse Modeling Framework "Ecore" metamodel.
//
// It mirrors the EMF concepts that ARTop relies on:
// EModelElement, ENamedElement, EClassifier (EClass/EDataType/EEnum),
// EStructuralFeature (EAttribute/EReference), EOperation, EParameter,
// EAnnotation, EPackage, EFactory, EObject, EResource, EResourceSet,
// EAdapter/ENotifier and two-pass reference resolution.
//
// Metamodel elements (EClass, EAttribute, ...) are plain structs; model
// instances are EObject. DynamicEObject provides reflective instances for
// any EClass without generated Go code.
package ecore

// ECORE_NS_URI is the namespace of the Ecore metamodel itself.
const ECORE_NS_URI = "http://www.eclipse.org/emf/2002/Ecore"

// EAnnotation is a named bag of string details attached to any model element.
type EAnnotation struct {
	Source     string
	Details    map[string]string
	References []EObject
	Contents   []EObject
}

func (a *EAnnotation) Detail(key string) string { return a.Details[key] }

// EModelElement is the common base of every Ecore metamodel element.
type EModelElement interface {
	EAnnotations() []*EAnnotation
	EAnnotation(source string) *EAnnotation
	SetAnnotations([]*EAnnotation)
	AddAnnotation(a *EAnnotation)
}

func annotationFor(list []*EAnnotation, source string) *EAnnotation {
	for _, a := range list {
		if a.Source == source {
			return a
		}
	}
	return nil
}

// ENamedElement has a name.
type ENamedElement interface {
	EModelElement
	Name() string
	SetName(string)
}

// EClassifier is an EClass, EDataType or EEnum.
type EClassifier interface {
	ENamedElement
	EPackage() *EPackage
	SetEPackage(*EPackage)
	InstanceTypeName() string
	SetInstanceTypeName(string)
	DefaultValue() any
	SetDefaultValue(any)
}

// EDataType is a simple (non-class) type.
type EDataType struct {
	name             string
	ePackage         *EPackage
	instanceTypeName string
	serializable     bool
	defaultValue     any
	annotations      []*EAnnotation
}

func NewEDataType(name string) *EDataType { return &EDataType{name: name, serializable: true} }

func (t *EDataType) Name() string                  { return t.name }
func (t *EDataType) SetName(n string)              { t.name = n }
func (t *EDataType) EPackage() *EPackage           { return t.ePackage }
func (t *EDataType) SetEPackage(p *EPackage)       { t.ePackage = p }
func (t *EDataType) InstanceTypeName() string      { return t.instanceTypeName }
func (t *EDataType) SetInstanceTypeName(s string)  { t.instanceTypeName = s }
func (t *EDataType) Serializable() bool            { return t.serializable }
func (t *EDataType) SetSerializable(b bool)        { t.serializable = b }
func (t *EDataType) DefaultValue() any             { return t.defaultValue }
func (t *EDataType) SetDefaultValue(v any)         { t.defaultValue = v }
func (t *EDataType) EAnnotations() []*EAnnotation  { return t.annotations }
func (t *EDataType) SetAnnotations(a []*EAnnotation) { t.annotations = a }
func (t *EDataType) AddAnnotation(a *EAnnotation)  { t.annotations = append(t.annotations, a) }
func (t *EDataType) EAnnotation(s string) *EAnnotation { return annotationFor(t.annotations, s) }

// EEnumLiteral is one value of an EEnum.
type EEnumLiteral struct {
	Name    string
	Literal string
	Value   int
	annotations []*EAnnotation
}

func (l *EEnumLiteral) EAnnotations() []*EAnnotation     { return l.annotations }
func (l *EEnumLiteral) SetAnnotations(a []*EAnnotation)  { l.annotations = a }
func (l *EEnumLiteral) AddAnnotation(a *EAnnotation)     { l.annotations = append(l.annotations, a) }
func (l *EEnumLiteral) EAnnotation(s string) *EAnnotation { return annotationFor(l.annotations, s) }

// EEnum is an EDataType with a fixed set of literals.
type EEnum struct {
	EDataType
	literals []*EEnumLiteral
}

func NewEEnum(name string) *EEnum { e := &EEnum{}; e.name = name; e.serializable = true; return e }

func (e *EEnum) ELiterals() []*EEnumLiteral { return e.literals }
func (e *EEnum) SetELiterals(l []*EEnumLiteral) { e.literals = l }
func (e *EEnum) AddLiteral(l *EEnumLiteral) {
	if l.Literal == "" {
		l.Literal = l.Name
	}
	if l.Value == 0 {
		l.Value = len(e.literals)
	}
	e.literals = append(e.literals, l)
}
func (e *EEnum) LiteralByName(name string) *EEnumLiteral {
	for _, l := range e.literals {
		if l.Name == name || l.Literal == name {
			return l
		}
	}
	return nil
}
func (e *EEnum) LiteralByValue(v int) *EEnumLiteral {
	for _, l := range e.literals {
		if l.Value == v {
			return l
		}
	}
	return nil
}

// ETypedElement has a type and multiplicity.
type ETypedElement interface {
	ENamedElement
	EType() EClassifier
	SetEType(EClassifier)
	LowerBound() int
	SetLowerBound(int)
	UpperBound() int // -1 == * / unbounded
	SetUpperBound(int)
	Many() bool
	Required() bool
	Ordered() bool
	SetOrdered(bool)
	Unique() bool
	SetUnique(bool)
}

// EStructuralFeature is an EAttribute or EReference.
type EStructuralFeature interface {
	ETypedElement
	ContainingClass() *EClass
	FeatureID() int
	SetFeatureID(int)
	Changeable() bool
	SetChangeable(bool)
	Volatile() bool
	SetVolatile(bool)
	Transient() bool
	SetTransient(bool)
	Unsettable() bool
	SetUnsettable(bool)
	Derived() bool
	SetDerived(bool)
	DefaultValueLiteral() string
	SetDefaultValueLiteral(string)
	DefaultValue() any
	SetDefaultValue(any)
}

// EAttribute is a simple-valued feature.
type EAttribute struct {
	name                string
	eType               EClassifier
	containingClass     *EClass
	lowerBound          int
	upperBound          int
	ordered             bool
	unique              bool
	changeable          bool
	volatile            bool
	transient           bool
	unsettable          bool
	derived             bool
	featureID           int
	defaultValueLiteral string
	defaultValue        any
	isID                bool
	annotations         []*EAnnotation
}

func NewEAttribute(name string, t EClassifier) *EAttribute {
	return &EAttribute{name: name, eType: t, upperBound: 1, ordered: true, changeable: true}
}

func (a *EAttribute) Name() string                   { return a.name }
func (a *EAttribute) SetName(n string)               { a.name = n }
func (a *EAttribute) EType() EClassifier             { return a.eType }
func (a *EAttribute) SetEType(t EClassifier)         { a.eType = t }
func (a *EAttribute) ContainingClass() *EClass       { return a.containingClass }
func (a *EAttribute) SetContainingClass(c *EClass)   { a.containingClass = c }
func (a *EAttribute) LowerBound() int                { return a.lowerBound }
func (a *EAttribute) SetLowerBound(i int)            { a.lowerBound = i }
func (a *EAttribute) UpperBound() int                { return a.upperBound }
func (a *EAttribute) SetUpperBound(i int)            { a.upperBound = i }
func (a *EAttribute) Many() bool                     { return a.upperBound != 1 }
func (a *EAttribute) Required() bool                 { return a.lowerBound >= 1 }
func (a *EAttribute) Ordered() bool                  { return a.ordered }
func (a *EAttribute) SetOrdered(b bool)              { a.ordered = b }
func (a *EAttribute) Unique() bool                   { return a.unique }
func (a *EAttribute) SetUnique(b bool)               { a.unique = b }
func (a *EAttribute) Changeable() bool               { return a.changeable }
func (a *EAttribute) SetChangeable(b bool)           { a.changeable = b }
func (a *EAttribute) Volatile() bool                 { return a.volatile }
func (a *EAttribute) SetVolatile(b bool)             { a.volatile = b }
func (a *EAttribute) Transient() bool                { return a.transient }
func (a *EAttribute) SetTransient(b bool)            { a.transient = b }
func (a *EAttribute) Unsettable() bool               { return a.unsettable }
func (a *EAttribute) SetUnsettable(b bool)           { a.unsettable = b }
func (a *EAttribute) Derived() bool                  { return a.derived }
func (a *EAttribute) SetDerived(b bool)              { a.derived = b }
func (a *EAttribute) FeatureID() int                 { return a.featureID }
func (a *EAttribute) SetFeatureID(i int)             { a.featureID = i }
func (a *EAttribute) DefaultValueLiteral() string    { return a.defaultValueLiteral }
func (a *EAttribute) SetDefaultValueLiteral(s string) { a.defaultValueLiteral = s }
func (a *EAttribute) DefaultValue() any              { return a.defaultValue }
func (a *EAttribute) SetDefaultValue(v any)          { a.defaultValue = v }
func (a *EAttribute) IsID() bool                     { return a.isID }
func (a *EAttribute) SetID(b bool)                   { a.isID = b }
func (a *EAttribute) EAnnotations() []*EAnnotation   { return a.annotations }
func (a *EAttribute) SetAnnotations(x []*EAnnotation) { a.annotations = x }
func (a *EAttribute) AddAnnotation(x *EAnnotation)   { a.annotations = append(a.annotations, x) }
func (a *EAttribute) EAnnotation(s string) *EAnnotation { return annotationFor(a.annotations, s) }

// EReference is a reference to another EObject.
type EReference struct {
	name                string
	eType               EClassifier
	containingClass     *EClass
	lowerBound          int
	upperBound          int
	ordered             bool
	unique              bool
	changeable          bool
	volatile            bool
	transient           bool
	unsettable          bool
	derived             bool
	featureID           int
	defaultValueLiteral string
	defaultValue        any
	containment         bool
	container           bool
	resolveProxies      bool
	eOpposite           *EReference
	eKeys               []*EAttribute
	annotations         []*EAnnotation
}

func NewEReference(name string, t EClassifier) *EReference {
	return &EReference{name: name, eType: t, upperBound: 1, ordered: true, unique: true, changeable: true, resolveProxies: true}
}

func (r *EReference) Name() string                   { return r.name }
func (r *EReference) SetName(n string)               { r.name = n }
func (r *EReference) EType() EClassifier             { return r.eType }
func (r *EReference) SetEType(t EClassifier)         { r.eType = t }
func (r *EReference) ContainingClass() *EClass       { return r.containingClass }
func (r *EReference) SetContainingClass(c *EClass)   { r.containingClass = c }
func (r *EReference) LowerBound() int                { return r.lowerBound }
func (r *EReference) SetLowerBound(i int)            { r.lowerBound = i }
func (r *EReference) UpperBound() int                { return r.upperBound }
func (r *EReference) SetUpperBound(i int)            { r.upperBound = i }
func (r *EReference) Many() bool                     { return r.upperBound != 1 }
func (r *EReference) Required() bool                 { return r.lowerBound >= 1 }
func (r *EReference) Ordered() bool                  { return r.ordered }
func (r *EReference) SetOrdered(b bool)              { r.ordered = b }
func (r *EReference) Unique() bool                   { return r.unique }
func (r *EReference) SetUnique(b bool)               { r.unique = b }
func (r *EReference) Changeable() bool               { return r.changeable }
func (r *EReference) SetChangeable(b bool)           { r.changeable = b }
func (r *EReference) Volatile() bool                 { return r.volatile }
func (r *EReference) SetVolatile(b bool)             { r.volatile = b }
func (r *EReference) Transient() bool                { return r.transient }
func (r *EReference) SetTransient(b bool)            { r.transient = b }
func (r *EReference) Unsettable() bool               { return r.unsettable }
func (r *EReference) SetUnsettable(b bool)           { r.unsettable = b }
func (r *EReference) Derived() bool                  { return r.derived }
func (r *EReference) SetDerived(b bool)              { r.derived = b }
func (r *EReference) FeatureID() int                 { return r.featureID }
func (r *EReference) SetFeatureID(i int)             { r.featureID = i }
func (r *EReference) DefaultValueLiteral() string    { return r.defaultValueLiteral }
func (r *EReference) SetDefaultValueLiteral(s string) { r.defaultValueLiteral = s }
func (r *EReference) DefaultValue() any              { return r.defaultValue }
func (r *EReference) SetDefaultValue(v any)          { r.defaultValue = v }
func (r *EReference) Containment() bool              { return r.containment }
func (r *EReference) SetContainment(b bool)          { r.containment = b }
func (r *EReference) IsContainer() bool              { return r.container }
func (r *EReference) SetContainer(b bool)            { r.container = b }
func (r *EReference) ResolveProxies() bool           { return r.resolveProxies }
func (r *EReference) SetResolveProxies(b bool)       { r.resolveProxies = b }
func (r *EReference) EOpposite() *EReference         { return r.eOpposite }
func (r *EReference) SetEOpposite(o *EReference)     { r.eOpposite = o }
func (r *EReference) EKeys() []*EAttribute           { return r.eKeys }
func (r *EReference) SetEKeys(k []*EAttribute)       { r.eKeys = k }
func (r *EReference) EAnnotations() []*EAnnotation   { return r.annotations }
func (r *EReference) SetAnnotations(x []*EAnnotation) { r.annotations = x }
func (r *EReference) AddAnnotation(x *EAnnotation)   { r.annotations = append(r.annotations, x) }
func (r *EReference) EAnnotation(s string) *EAnnotation { return annotationFor(r.annotations, s) }

// EOperation is a metamodel operation (no body in core Ecore).
type EOperation struct {
	Name            string
	EType           EClassifier
	LowerBound      int
	UpperBound      int
	EParameters     []*EParameter
	EExceptions     []EClassifier
	EAnnotations_   []*EAnnotation
	ContainingClass *EClass
}

func (o *EOperation) EAnnotations() []*EAnnotation     { return o.EAnnotations_ }
func (o *EOperation) SetAnnotations(a []*EAnnotation)  { o.EAnnotations_ = a }
func (o *EOperation) AddAnnotation(a *EAnnotation)     { o.EAnnotations_ = append(o.EAnnotations_, a) }
func (o *EOperation) EAnnotation(s string) *EAnnotation { return annotationFor(o.EAnnotations_, s) }

// EParameter is an operation parameter.
type EParameter struct {
	Name       string
	EType      EClassifier
	LowerBound int
	UpperBound int
}

// EClass is a metaclass.
type EClass struct {
	name            string
	ePackage        *EPackage
	abstract        bool
	interface_      bool
	eSuperTypes     []*EClass
	eStructuralFeatures []EStructuralFeature
	eOperations     []*EOperation
	instanceTypeName string
	defaultValue    any
	annotations     []*EAnnotation
}

func NewEClass(name string) *EClass { return &EClass{name: name} }

func (c *EClass) Name() string                  { return c.name }
func (c *EClass) SetName(n string)              { c.name = n }
func (c *EClass) EPackage() *EPackage           { return c.ePackage }
func (c *EClass) SetEPackage(p *EPackage)       { c.ePackage = p }
func (c *EClass) InstanceTypeName() string      { return c.instanceTypeName }
func (c *EClass) SetInstanceTypeName(s string)  { c.instanceTypeName = s }
func (c *EClass) DefaultValue() any             { return c.defaultValue }
func (c *EClass) SetDefaultValue(v any)         { c.defaultValue = v }
func (c *EClass) Abstract() bool                { return c.abstract }
func (c *EClass) SetAbstract(b bool)            { c.abstract = b }
func (c *EClass) IsInterface() bool             { return c.interface_ }
func (c *EClass) SetInterface(b bool)           { c.interface_ = b }
func (c *EClass) ESuperTypes() []*EClass        { return c.eSuperTypes }
func (c *EClass) SetESuperTypes(s []*EClass)    { c.eSuperTypes = s }
func (c *EClass) AddESuperType(s *EClass)       { c.eSuperTypes = append(c.eSuperTypes, s) }
func (c *EClass) EOperations() []*EOperation    { return c.eOperations }
func (c *EClass) SetEOperations(o []*EOperation) { c.eOperations = o }
func (c *EClass) EAnnotations() []*EAnnotation  { return c.annotations }
func (c *EClass) SetAnnotations(a []*EAnnotation) { c.annotations = a }
func (c *EClass) AddAnnotation(a *EAnnotation)  { c.annotations = append(c.annotations, a) }
func (c *EClass) EAnnotation(s string) *EAnnotation { return annotationFor(c.annotations, s) }

// EStructuralFeatures returns owned + inherited features (EFeatures in EMF).
func (c *EClass) EStructuralFeatures() []EStructuralFeature { return c.eStructuralFeatures }

func (c *EClass) AddEStructuralFeature(f EStructuralFeature) {
	switch f.(type) {
	case *EAttribute:
		f.(*EAttribute).SetContainingClass(c)
		f.(*EAttribute).SetFeatureID(len(c.allFeaturesFlat()) )
	case *EReference:
		f.(*EReference).SetContainingClass(c)
		f.(*EReference).SetFeatureID(len(c.allFeaturesFlat()))
	}
	c.eStructuralFeatures = append(c.eStructuralFeatures, f)
}

func (c *EClass) allFeaturesFlat() []EStructuralFeature { return c.EAllStructuralFeatures() }

// EAttributes returns all attributes (owned + inherited).
func (c *EClass) EAttributes() []*EAttribute {
	var out []*EAttribute
	for _, f := range c.EAllStructuralFeatures() {
		if a, ok := f.(*EAttribute); ok {
			out = append(out, a)
		}
	}
	return out
}

// EReferences returns all references (owned + inherited).
func (c *EClass) EReferences() []*EReference {
	var out []*EReference
	for _, f := range c.EAllStructuralFeatures() {
		if r, ok := f.(*EReference); ok {
			out = append(out, r)
		}
	}
	return out
}

// EAllStructuralFeatures returns inherited-then-own features.
func (c *EClass) EAllStructuralFeatures() []EStructuralFeature {
	seen := map[EStructuralFeature]bool{}
	var out []EStructuralFeature
	var visit func(*EClass)
	visit = func(cl *EClass) {
		for _, s := range cl.eSuperTypes {
			visit(s)
		}
		for _, f := range cl.eStructuralFeatures {
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	visit(c)
	return out
}

// EFeature returns a feature by name (owned or inherited), or nil.
func (c *EClass) EFeature(name string) EStructuralFeature {
	for _, f := range c.EAllStructuralFeatures() {
		if f.Name() == name {
			return f
		}
	}
	return nil
}

// EAttributeByName returns attribute by name or nil.
func (c *EClass) EAttributeByName(name string) *EAttribute {
	if f, ok := c.EFeature(name).(*EAttribute); ok {
		return f
	}
	return nil
}

// EReferenceByName returns reference by name or nil.
func (c *EClass) EReferenceByName(name string) *EReference {
	if f, ok := c.EFeature(name).(*EReference); ok {
		return f
	}
	return nil
}

// IsSuperTypeOf reports whether this class is a supertype of (or equal to) other.
func (c *EClass) IsSuperTypeOf(other *EClass) bool {
	if other == nil {
		return false
	}
	if other == c {
		return true
	}
	for _, s := range other.eSuperTypes {
		if c.IsSuperTypeOf(s) {
			return true
		}
	}
	return false
}

// EPackage groups classifiers under a namespace.
type EPackage struct {
	Name            string
	NsURI           string
	NsPrefix        string
	eClassifiers    []EClassifier
	subPackages     []*EPackage
	eSuperPackage   *EPackage
	EFactory        *EFactory
	annotations     []*EAnnotation
}

func NewEPackage(name, nsURI, nsPrefix string) *EPackage {
	p := &EPackage{Name: name, NsURI: nsURI, NsPrefix: nsPrefix}
	p.EFactory = &EFactory{EPackage: p}
	return p
}

func (p *EPackage) EClassifiers() []EClassifier { return p.eClassifiers }
func (p *EPackage) AddEClassifier(c EClassifier) {
	c.SetEPackage(p)
	p.eClassifiers = append(p.eClassifiers, c)
}
func (p *EPackage) ESubPackages() []*EPackage { return p.subPackages }
func (p *EPackage) AddESubPackage(s *EPackage) { s.eSuperPackage = p; p.subPackages = append(p.subPackages, s) }
func (p *EPackage) ESuperPackage() *EPackage { return p.eSuperPackage }
func (p *EPackage) EAnnotations() []*EAnnotation { return p.annotations }
func (p *EPackage) SetAnnotations(a []*EAnnotation) { p.annotations = a }
func (p *EPackage) AddAnnotation(a *EAnnotation) { p.annotations = append(p.annotations, a) }
func (p *EPackage) EAnnotation(s string) *EAnnotation { return annotationFor(p.annotations, s) }

// EClassifier returns a classifier by name or nil.
func (p *EPackage) EClassifier(name string) EClassifier {
	for _, c := range p.eClassifiers {
		if c.Name() == name {
			return c
		}
	}
	for _, s := range p.subPackages {
		if c := s.EClassifier(name); c != nil {
			return c
		}
	}
	return nil
}

// EClass returns an EClass by name or nil.
func (p *EPackage) EClass(name string) *EClass {
	for _, c := range p.eClassifiers {
		if cl, ok := c.(*EClass); ok && cl.name == name {
			return cl
		}
	}
	for _, s := range p.subPackages {
		if c := s.EClass(name); c != nil {
			return c
		}
	}
	return nil
}

// EDataTypeOf returns an EDataType by name or nil.
func (p *EPackage) EDataTypeOf(name string) EClassifier {
	if c := p.EClassifier(name); c != nil {
		if _, isClass := c.(*EClass); !isClass {
			return c
		}
	}
	return nil
}

// EFactory creates instances.
type EFactory struct{ EPackage *EPackage }

func (f *EFactory) Create(eClass *EClass) EObject { return NewDynamicEObject(eClass) }


