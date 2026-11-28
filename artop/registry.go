package artop

import (
	"strings"
	"sync"

	"github.com/satish-rpr/go-arxml/ecore"
)

// Release describes a known AUTOSAR schema revision.
type Release struct {
	SchemaID    string   // e.g. "AUTOSAR_00051", "AUTOSAR_4-3-0", "AUTOSAR_3-2-3"
	XSDFile     string   // schema file name
	Namespace   string   // target namespace
	Release     string   // "R22-11", "4.3.0", "3.2.3", ...
	Standard    string   // "CP", "AP", "CP4", "CP3", "FO", "CP4+AP"
	Covers      []string // covered standards, e.g. ["4.8.0"]
	Aliases     []string // alternate schema file names / catalog aliases
	SourceURL   string
	AUTOSARMMOD string   // ARTop metamodel id e.g. "AUTOSAR.metamodel451"
}

// Registry maps schema/release information to EPackages.
type Registry struct {
	mu       sync.RWMutex
	bySchema map[string]*ecore.EPackage
	byNS     map[string]*ecore.EPackage
	releases []Release
	fallback *ecore.EPackage
}

func NewRegistry() *Registry {
	return &Registry{bySchema: map[string]*ecore.EPackage{}, byNS: map[string]*ecore.EPackage{}, releases: append([]Release{}, KnownReleases...)}
}

// KnownReleases seeds every released AUTOSAR schema id + aliases.
var KnownReleases = seedReleases()

func seedReleases() []Release {
	ns4 := AUTOSARNamespace
	rel := []Release{}
	// legacy AUTOSAR 3.x
	for _, v := range []string{"3.0.1", "3.0.2", "3.0.3", "3.0.7", "3.1.0", "3.1.5", "3.2.1", "3.2.2", "3.2.3"} {
		rel = append(rel, Release{SchemaID: "AUTOSAR_" + strings.ReplaceAll(v, ".", "-"), XSDFile: "AUTOSAR_" + strings.ReplaceAll(v, ".", "-") + ".xsd", Namespace: "http://autosar.org/" + v, Release: v, Standard: "CP3"})
	}
	// classic 4.x versioned files
	for _, v := range []string{"4-0-1", "4-0-2", "4-0-3", "4-1-1", "4-1-2", "4-1-3", "4-2-1", "4-2-2", "4-3-0", "4-3-1", "4-4-0"} {
		id := "AUTOSAR_" + v
		rel = append(rel, Release{SchemaID: id, XSDFile: id + ".xsd", Namespace: ns4, Release: strings.ReplaceAll(v, "-", "."), Standard: "CP4"})
	}
	// numbered foundation/CP4+AP schema ids
	idMap := map[string]string{
		"AUTOSAR_00042": "R17-03", "AUTOSAR_00043": "R17-10", "AUTOSAR_00044": "4.3.1",
		"AUTOSAR_00045": "R18-03", "AUTOSAR_00046": "R18-10", "AUTOSAR_00047": "R19-03",
		"AUTOSAR_00048": "R19-11", "AUTOSAR_00049": "R20-11", "AUTOSAR_00050": "R21-11",
		"AUTOSAR_00051": "R22-11", "AUTOSAR_00052": "R23-11", "AUTOSAR_00053": "R24-11", "AUTOSAR_00054": "R25-11",
	}
	ordered := []string{"AUTOSAR_00042", "AUTOSAR_00043", "AUTOSAR_00044", "AUTOSAR_00045", "AUTOSAR_00046", "AUTOSAR_00047", "AUTOSAR_00048", "AUTOSAR_00049", "AUTOSAR_00050", "AUTOSAR_00051", "AUTOSAR_00052", "AUTOSAR_00053", "AUTOSAR_00054"}
	for _, id := range ordered {
		aliases := []string{id + ".xsd", id + "-AP.xsd"}
		rel = append(rel, Release{SchemaID: id, XSDFile: id + ".xsd", Namespace: ns4, Release: idMap[id], Standard: "CP4+AP", Aliases: aliases})
	}
	return rel
}

// Register adds a package for a schema id + namespace.
func (r *Registry) Register(schemaID string, pkg *ecore.EPackage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if schemaID != "" {
		r.bySchema[schemaID] = pkg
	}
	if pkg != nil {
		r.byNS[pkg.NsURI] = pkg
	}
}

// RegisterReleaseXSD generates an ARTop-compatible Ecore package from an
// AUTOSAR XML Schema and registers it for the release.
func (r *Registry) RegisterReleaseXSD(schemaID string, schemaXML []byte, nsURI string) (*ecore.EPackage, error) {
	pkg, err := XSDToEcore(schemaXML, nsURI)
	if err != nil {
		return nil, err
	}
	r.Register(schemaID, pkg)
	return pkg, nil
}

// SetFallback sets a metamodel used when no specific package matches.
func (r *Registry) SetFallback(pkg *ecore.EPackage) { r.fallback = pkg }

// Package returns a registered package by schema id.
func (r *Registry) Package(schemaID string) *ecore.EPackage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.bySchema[schemaID]
}

// PackageForNamespace returns a package by nsURI.
func (r *Registry) PackageForNamespace(nsURI string) *ecore.EPackage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byNS[nsURI]
}

// Releases returns known releases.
func (r *Registry) Releases() []Release { return r.releases }

// FindRelease matches a schema id / filename / namespace to a known release.
func (r *Registry) FindRelease(schemaID, xsdFile, nsURI string) *Release {
	id := normalizeSchemaID(schemaID, xsdFile)
	for i := range r.releases {
		rel := &r.releases[i]
		if id != "" && strings.EqualFold(rel.SchemaID, id) {
			return rel
		}
		for _, a := range rel.Aliases {
			if strings.EqualFold(stripXSD(a), id) {
				return rel
			}
		}
		if nsURI != "" && rel.Namespace == nsURI && id == "" {
			return rel
		}
	}
	return nil
}

// Resolve returns the best EPackage for a schema id / nsURI using the
// fallback chain; never returns nil if a fallback or generic exists.
func (r *Registry) Resolve(schemaID, nsURI string) *ecore.EPackage {
	if p := r.Package(schemaID); p != nil {
		return p
	}
	if p := r.PackageForNamespace(nsURI); p != nil {
		return p
	}
	// alias
	if rel := r.FindRelease(schemaID, "", nsURI); rel != nil {
		if p := r.Package(rel.SchemaID); p != nil {
			return p
		}
	}
	// family: same namespace, any schema
	r.mu.RLock()
	for _, p := range r.byNS {
		if p.NsURI == nsURI {
			r.mu.RUnlock()
			return p
		}
	}
	r.mu.RUnlock()
	if r.fallback != nil {
		return r.fallback
	}
	// nearest: any AUTOSAR package
	r.mu.RLock()
	for _, p := range r.byNS {
		r.mu.RUnlock()
		return p
	}
	r.mu.RUnlock()
	// synthesized generic
	g := ecore.NewEPackage(PackageName, nsURIor(nsURI), NsPrefix)
	g.AddEClassifier(ecore.NewEClass("ARObject"))
	g.AddEClassifier(ecore.NewEClass("Autosar"))
	return g
}

func nsURIor(ns string) string {
	if ns == "" {
		return AUTOSARNamespace
	}
	return ns
}

func stripXSD(s string) string { return strings.TrimSuffix(s, ".xsd") }

func normalizeSchemaID(schemaID, xsdFile string) string {
	s := schemaID
	if s == "" {
		s = xsdFile
	}
	s = stripXSD(s)
	// strip path
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// DefaultRegistry returns a registry with a base AUTOSAR package fallback.
func DefaultRegistry() *Registry { r := NewRegistry(); r.SetFallback(DefaultMetamodel()); return r }

