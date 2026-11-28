package artop

import (
	"embed"
	"io/fs"

	"github.com/satish-rpr/go-arxml/ecore"
)

//go:generate go run ./tools/ecoregen\n//go:embed metamodel
var metamodelFS embed.FS

// ShippedReleases lists releases with an embedded generated metamodel.
func ShippedReleases() []string {
	var out []string
	entries, _ := fs.ReadDir(metamodelFS, "metamodel")
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// LoadShipped loads an embedded generated Ecore metamodel for a release.
func LoadShipped(release string) (*ecore.EPackage, error) {
	data, err := metamodelFS.ReadFile("metamodel/" + release + "/AUTOSAR.ecore")
	if err != nil {
		return nil, err
	}
	return ecore.ParseEcore(data)
}

// MustLoadShipped loads a shipped metamodel or panics.
func MustLoadShipped(release string) *ecore.EPackage {
	p, err := LoadShipped(release)
	if err != nil {
		panic(err)
	}
	return p
}

// DefaultMetamodel returns the default shipped metamodel (latest shipped release).
func DefaultMetamodel() *ecore.EPackage {
	rels := ShippedReleases()
	if len(rels) == 0 {
		g := ecore.NewEPackage(PackageName, AUTOSARNamespace, NsPrefix)
		g.AddEClassifier(ecore.NewEClass("ARObject"))
		g.AddEClassifier(ecore.NewEClass("Autosar"))
		return g
	}
	// prefer R22-11 else first
	for _, r := range rels {
		if r == "R22-11" {
			return MustLoadShipped(r)
		}
	}
	return MustLoadShipped(rels[0])
}

