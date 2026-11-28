package arxml

import (
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

// SchemaInfo captures schema information carried by an ARXML document.
type SchemaInfo struct {
	RootElement     string
	Namespace       string
	SchemaLocation  string
	SchemaFile      string // e.g. AUTOSAR_00051.xsd
	SchemaID        string // e.g. AUTOSAR_00051
	Release         string
	Standard        string // CP4 / AP / CP3 / FO
	XSIType         string
	Confidence      float64
	Reasons         []string
	Namespaces      map[string]string
	OtherAttributes map[string]string
}

// Detect reads enough of the ARXML to extract schema information without
// building the model.
func Detect(r io.Reader) (SchemaInfo, error) {
	info := SchemaInfo{Namespaces: map[string]string{}, OtherAttributes: map[string]string{}}
	dec := xml.NewDecoder(r)
	// keep namespace prefixes
	dec.DefaultSpace = ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return info, err
		}
		if se, ok := tok.(xml.StartElement); ok {
			info.RootElement = se.Name.Local
			info.Namespace = se.Name.Space
			for _, a := range se.Attr {
				name := a.Name.Local
				if a.Name.Space == "xmlns" || name == "xmlns" || strings.HasPrefix(a.Name.Space, "xmlns") {
					if name == "xmlns" {
						info.Namespaces[""] = a.Value
					} else {
						info.Namespaces[name] = a.Value
					}
					continue
				}
				switch {
				case name == "schemaLocation":
					info.SchemaLocation = a.Value
					info.OtherAttributes["xsi:schemaLocation"] = a.Value
				case name == "noNamespaceSchemaLocation":
					info.OtherAttributes["xsi:noNamespaceSchemaLocation"] = a.Value
				case name == "type":
					info.XSIType = a.Value
				default:
					info.OtherAttributes[name] = a.Value
				}
			}
			// default namespace fallback
			if info.Namespace == "" {
				if def, ok := info.Namespaces[""]; ok {
					info.Namespace = def
				}
			}
			break
		}
	}
	info.finish()
	return info, nil
}

var schemaFileRe = regexp.MustCompile(`(AUTOSAR[A-Za-z0-9_.\-]*\.xsd)`)
var autosar3NSRe = regexp.MustCompile(`http://autosar\.org/(3\.[0-9.]+)`)

func (s *SchemaInfo) finish() {
	s.SchemaFile = extractSchemaFile(s.SchemaLocation)
	if s.SchemaFile == "" {
		s.SchemaFile = extractSchemaFile(s.OtherAttributes["xsi:noNamespaceSchemaLocation"])
	}
	s.SchemaID = schemaIDFromFile(s.SchemaFile)
	s.Reasons = nil
	conf := 0.0
	if s.Namespace != "" {
		conf += 0.3
		s.Reasons = append(s.Reasons, "root namespace: "+s.Namespace)
	}
	if s.SchemaFile != "" {
		conf += 0.3
		s.Reasons = append(s.Reasons, "schema file: "+s.SchemaFile)
	}
	if s.SchemaID != "" {
		conf += 0.2
		s.Reasons = append(s.Reasons, "schema id: "+s.SchemaID)
	}
	// standard classification
	switch {
	case s.Namespace == "http://autosar.org/schema/r4.0":
		s.Standard = "CP4+AP"
		if strings.Contains(s.SchemaID, "-AP") {
			s.Standard = "AP"
		}
	case autosar3NSRe.MatchString(s.Namespace):
		s.Standard = "CP3"
		m := autosar3NSRe.FindStringSubmatch(s.Namespace)
		if len(m) > 1 {
			s.Release = m[1]
		}
	default:
		if s.Namespace != "" {
			s.Standard = "unknown"
		}
	}
	s.Confidence = conf
}

func extractSchemaFile(schemaLocation string) string {
	if schemaLocation == "" {
		return ""
	}
	m := schemaFileRe.FindString(schemaLocation)
	return m
}

func schemaIDFromFile(file string) string {
	if file == "" {
		return ""
	}
	id := strings.TrimSuffix(file, ".xsd")
	return id
}

// ApplyCatalog applies an autosar.soc-style catalog mapping to the schema id.
func (s *SchemaInfo) ApplyCatalog(catalog map[string]string) {
	if s.SchemaFile == "" {
		return
	}
	if target, ok := catalog[s.SchemaFile]; ok {
		file := extractSchemaFile(target)
		if file == "" {
			file = target
		}
		s.SchemaFile = file
		s.SchemaID = schemaIDFromFile(file)
		s.Reasons = append(s.Reasons, "catalog: "+s.SchemaFile+" -> "+target)
	}
}

// ParseAutosarSoc parses an OASIS open catalog (autosar.soc) mapping SYSTEM ids.
func ParseAutosarSoc(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// SYSTEM "id" "target"
		f := strings.Fields(line)
		if len(f) >= 3 && strings.EqualFold(f[0], "SYSTEM") {
			id := strings.Trim(f[1], `"`)
			target := strings.Trim(f[2], `"`)
			out[id] = target
		}
	}
	return out
}
