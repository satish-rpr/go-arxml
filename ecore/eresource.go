package ecore

import "sort"

// EResource is a serialized unit (one ARXML file) holding a content tree.
type EResource struct {
	URI            string
	Contents       []EObject
	EPackage       *EPackage
	SchemaLocation string
	// Errors collected while loading.
	Errors []Diagnostic
	// Warnings collected while loading.
	Warnings []Diagnostic
	// proxies awaiting resolution.
	pending []*EReferenceProxy
	// retained unknown content at resource level.
	Unknown []UnknownChild
	// metadata captured from root element (e.g. xsi:schemaLocation).
	Metadata map[string]string
}

func NewEResource(uri string) *EResource {
	return &EResource{URI: uri, Metadata: map[string]string{}}
}

// Root returns the first content element or nil.
func (r *EResource) Root() EObject {
	if len(r.Contents) == 0 {
		return nil
	}
	return r.Contents[0]
}

// EResourceSet groups resources for cross-file references.
type EResourceSet struct {
	resources []*EResource
	registry  *EPackageRegistry
}

func NewEResourceSet() *EResourceSet {
	return &EResourceSet{registry: NewEPackageRegistry()}
}

func (rs *EResourceSet) Add(r *EResource)        { rs.resources = append(rs.resources, r) }
func (rs *EResourceSet) Resources() []*EResource { return rs.resources }
func (rs *EResourceSet) Registry() *EPackageRegistry { return rs.registry }

// AllContents returns every EObject across all resources.
func (rs *EResourceSet) AllContents() []EObject {
	var out []EObject
	for _, r := range rs.resources {
		if root := r.Root(); root != nil {
			out = append(out, root.EAllContents()...)
		}
	}
	return out
}

// FindByPath resolves an AUTOSAR-style path "/Pkg/Sub/Name" to an EObject.
func (rs *EResourceSet) FindByPath(path string) EObject {
	if path == "" {
		return nil
	}
	for _, r := range rs.resources {
		if o := findByPathIn(r.Root(), path); o != nil {
			return o
		}
	}
	return nil
}

func findByPathIn(root EObject, path string) EObject {
	if root == nil {
		return nil
	}
	target := normalizePath(path)
	var found EObject
	var walk func(o EObject, acc string)
	walk = func(o EObject, acc string) {
		if found != nil || o == nil {
			return
		}
		cur := acc
		if name, ok := shortNameOf(o); ok && name != "" {
			if cur == "" {
				cur = "/" + name
			} else {
				cur = cur + "/" + name
			}
		}
		if normalizePath(cur) == target {
			found = o
			return
		}
		for _, c := range o.EContents() {
			walk(c, cur)
		}
	}
	// AUTOSAR paths are absolute from the root; skip root's own short name.
	for _, c := range root.EContents() {
		walk(c, "")
	}
	return found
}

func shortNameOf(o EObject) (string, bool) {
	if d, ok := o.(interface{ ShortName() string }); ok {
		return d.ShortName(), true
	}
	if f := o.EClass().EAttributeByName("shortName"); f != nil {
		if s, ok := o.EGet(f).(string); ok {
			return s, true
		}
	}
	return "", false
}

func normalizePath(p string) string {
	if p == "" {
		return "/"
	}
	// strip scheme/file prefix like "file.arxml#/..."
	if i := indexOf(p, '#'); i >= 0 {
		p = p[i+1:]
	}
	for len(p) > 1 && p[len(p)-1] == '/' {
		p = p[:len(p)-1]
	}
	if len(p) == 0 || p[0] != '/' {
		p = "/" + p
	}
	return p
}

func indexOf(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// Diagnostic mirrors ecore.Diagnostic.
type Diagnostic struct {
	Severity int // 0 ok,1 info,2 warning,3 error,4 cancel
	Message  string
	Location string
	Line     int
	Column   int
	Code     int
	Data     []any
}

const (
	SeverityOK = iota
	SeverityInfo
	SeverityWarning
	SeverityError
	SeverityCancel
)

// EPackageRegistry maps namespace URIs to packages.
type EPackageRegistry struct {
	byNSURI map[string]*EPackage
}

func NewEPackageRegistry() *EPackageRegistry { return &EPackageRegistry{byNSURI: map[string]*EPackage{}} }

func (r *EPackageRegistry) Register(p *EPackage) {
	if p == nil {
		return
	}
	r.byNSURI[p.NsURI] = p
	for _, s := range p.ESubPackages() {
		r.Register(s)
	}
}
func (r *EPackageRegistry) Package(nsURI string) *EPackage { return r.byNSURI[nsURI] }
func (r *EPackageRegistry) Has(nsURI string) bool          { _, ok := r.byNSURI[nsURI]; return ok }
func (r *EPackageRegistry) NsURIs() []string {
	out := make([]string, 0, len(r.byNSURI))
	for k := range r.byNSURI {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
