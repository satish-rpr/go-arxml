package model

import (
	"github.com/satish-rpr/go-arxml/ecore"
)

// AutosarFactory creates model elements (metamodel `AutosarFactory`).
type AutosarFactory struct {
	pkg *ecore.EPackage
}

func NewAutosarFactory(pkg *ecore.EPackage) *AutosarFactory { return &AutosarFactory{pkg: pkg} }

func (f *AutosarFactory) EPackage() *ecore.EPackage { return f.pkg }

func (f *AutosarFactory) Create(metaclass string) EObject {
	c := f.pkg.EClass(metaclass)
	if c == nil {
		c = ecore.NewEClass(metaclass)
	}
	return ecore.NewDynamicEObject(c)
}

func (f *AutosarFactory) CreateAutosar() *Autosar { return &Autosar{f.Create("Autosar")} }
func (f *AutosarFactory) CreateARPackage() *ARPackage {
	o := f.Create("ARPackage")
p := &ARPackage{o}
	return p
}
func (f *AutosarFactory) CreateApplicationSwComponentType() ApplicationSwComponentType {
	return ApplicationSwComponentType{AtomicSwComponentType{SwComponentType{f.Create("ApplicationSwComponentType")}}}
}
func (f *AutosarFactory) CreateSenderReceiverInterface() SenderReceiverInterface {
	return SenderReceiverInterface{PortInterface{f.Create("SenderReceiverInterface")}}
}
func (f *AutosarFactory) CreateClientServerInterface() ClientServerInterface {
	return ClientServerInterface{PortInterface{f.Create("ClientServerInterface")}}
}
func (f *AutosarFactory) CreatePPortPrototype() PPortPrototype { return PPortPrototype{PortPrototype{f.Create("PPortPrototype")}} }
func (f *AutosarFactory) CreateRPortPrototype() RPortPrototype { return RPortPrototype{PortPrototype{f.Create("RPortPrototype")}} }
func (f *AutosarFactory) CreateSwcInternalBehavior() SwcInternalBehavior { return SwcInternalBehavior{f.Create("SwcInternalBehavior")} }
func (f *AutosarFactory) CreateRunnableEntity() RunnableEntity { return RunnableEntity{f.Create("RunnableEntity")} }
func (f *AutosarFactory) CreateSystem() System { return System{f.Create("System")} }

