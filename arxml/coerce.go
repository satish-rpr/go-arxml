package arxml

import (
	"strconv"
	"strings"

	"github.com/satish-rpr/go-arxml/ecore"
)

// coerceScalar converts an ARXML string to the EAttribute's Go type.
// AUTOSAR numerics are arbitrary precision; we keep canonical string for
// ARNumerical and convert to int64/float64 only for EMF numeric types.
func coerceScalar(attr *ecore.EAttribute, s string) any {
	if attr == nil || attr.EType() == nil {
		return s
	}
	name := attr.EType().Name()
	itn := ""
	if dt, ok := attr.EType().(*ecore.EDataType); ok {
		itn = dt.InstanceTypeName()
	}
	ls := strings.TrimSpace(s)
	switch name {
	case "EBoolean", "Boolean", "ARBoolean", "bool", "boolean":
		return parseBool(ls)
	}
	switch itn {
	case "bool":
		return parseBool(ls)
	case "int", "int64", "int32", "int16":
		if v, err := parseInt(ls); err == nil {
			return v
		}
		return ls
	case "float32", "float64":
		if v, err := strconv.ParseFloat(ls, 64); err == nil {
			return v
		}
		return ls
	}
	// Enumeration
	if en, ok := attr.EType().(*ecore.EEnum); ok {
		if lit := en.LiteralByName(ls); lit != nil {
			return lit.Name
		}
		return ls
	}
	return s
}

func parseBool(s string) bool {
	switch strings.ToLower(s) {
	case "true", "1", "yes":
		return true
	}
	return false
}

func parseInt(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		return strconv.ParseInt(s[2:], 16, 64)
	}
	if strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B") {
		return strconv.ParseInt(s[2:], 2, 64)
	}
	return strconv.ParseInt(s, 10, 64)
}
