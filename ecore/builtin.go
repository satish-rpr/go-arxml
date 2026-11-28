package ecore

// built-in Ecore datatypes (namespace ECORE_NS_URI).
func builtinEcorePackage() *EPackage {
	p := NewEPackage("ecore", ECORE_NS_URI, "ecore")
	names := []string{
		"EString", "EBoolean", "EInt", "EInteger", "ELong", "EShort", "EByte", "EChar",
		"EDouble", "EFloat", "EBigDecimal", "EBigInteger", "EDate", "EJavaObject",
		"EJavaClass", "EStringToStringMapEntry", "EFeatureMapEntry", "EFeatureMap",
		"EByteArray", "EResource", "EEnumerator", "EDiagnosticChain", "ETreeIterator",
		"EInvocationTargetException", "EBooleanObject", "ECharacterObject", "EShortObject",
		"EIntObject", "ELongObject", "EFloatObject", "EDoubleObject", "EObject",
	}
	for _, n := range names {
		t := NewEDataType(n)
		instance := "string"
		switch n {
		case "EBoolean", "EBooleanObject":
			instance = "bool"
		case "EInt", "EShort", "EByte", "EIntObject", "EShortObject", "EByteObject":
			instance = "int"
		case "EInteger":
			instance = "int"
		case "ELong", "ELongObject":
			instance = "int64"
		case "EDouble", "EDoubleObject":
			instance = "float64"
		case "EFloat", "EFloatObject":
			instance = "float32"
		case "EBigDecimal", "EBigInteger":
			instance = "string"
		case "EDate":
			instance = "time.Time"
		case "EByteArray":
			instance = "[]byte"
		}
		t.SetInstanceTypeName(instance)
		p.AddEClassifier(t)
	}
	// EString default
	if s, ok := p.EClassifier("EString").(*EDataType); ok {
		s.SetInstanceTypeName("string")
	}
	return p
}

// EcorePackage returns the built-in Ecore metamodel package.
func EcorePackage() *EPackage { return builtinEcorePackage() }

func builtinType(name string) EClassifier {
	return EcorePackage().EClassifier(name)
}
