# go-arxml

GoLang library for parsing AUTOSAR XML (ARXML) conforming to **any AUTOSAR
release**, with an **ARTop-defined EMF/Ecore metamodel** as the backend data
model, and **metamodel-style APIs** on top.

## Modules

- **`ecore`** (`github.com/satish-rpr/go-arxml/ecore`) — minimal EMF/Ecore
  runtime: `EPackage`, `EClass`, `EAttribute`, `EReference`, `EDataType`,
  `EEnum`, `EAnnotation`, `EOperation`, `EObject`, `DynamicEObject`,
  `EResource`, `EResourceSet`, `EPackageRegistry`, `.ecore` (XMI 2.0) reader +
  writer, `EAdapter`, two-pass reference resolution, `Diagnostic`.
- **`artop`** (`github.com/satish-rpr/go-arxml/artop`) — ARTop-compatible
  metamodel: XSD→Ecore generator (`XSDToEcore`, `tools/ecoregen`), `Registry`,
  schema/release detection tables, `go:embed` shipped generated metamodels,
  `DefaultMetamodel`, `DefaultRegistry`, ARTop `mmt.*`/`atp.*`/`xml.*`
  annotations. **No AUTOSAR membership / `.ecore` download required.**
- **`arxml`** (`github.com/satish-rpr/go-arxml/arxml`) — ARXML reader +
  writer, schema detection (`Detect`, `xsi:schemaLocation`, `autosar.soc`),
  reference resolution (`DEST`, AUTOSAR paths, reference-to-reference,
  cross-file), `atpSplitable` merging (`MergeSplitable`), `atpVariation`
  preservation, mixed `DOCUMENTATION-BLOCK`, unknown-element passthrough,
  strict + lenient modes, `Diagnostic`, **validation** (`Validate`,
  `XSDValidate`, AUTOSAR model-constraints subset).
- **`model`** (`github.com/satish-rpr/go-arxml/model`) — metamodel-style
  facade: `Autosar`, `ARPackage`, `ApplicationSwComponentType`,
  `SwcInternalBehavior`, `RunnableEntity`, `PPortPrototype`, `RPortPrototype`,
  `SenderReceiverInterface`, `ClientServerInterface`, `System`, ...
  `getX→X()`/`setX→SetX`, `QualifiedName`, `Workspace`, `AutosarFactory`, and
  **raw EMF reflection** (`EClass`,`EGet`,`ESet`,`EContents`,`EAllContents`,
  `ECrossReferences`,`EFeature`,...).

## Quick start

```go
pkg := artop.DefaultMetamodel()                 // ARTop-compatible AUTOSAR Ecore
ws  := model.OpenWorkspace(pkg, arxml.Options{})
_ = ws.LoadARXML("MySwc.arxml", "MySwc-timing.arxml") // multi-file, atpSplitable

swc := ws.FindElement("/Com/MySwc")             // AUTOSAR path
for _, p := range swc.EContents() { /* ports, ... */ }

// raw Ecore reflection
f := swc.EClass().EFeature("port")
ports, _ := swc.EGet(f).([]ecore.EObject)

// validation (errors + warnings)
diags := arxml.Validate(ws.ResourceSet())
for _, d := range append(ws.Diagnostics(), diags...) { /* log */ }

// round-trip writer
w := arxml.NewWriter()
_ = w.WriteResource(out, ws.ResourceSet().Resources()[0])
```

## AUTOSAR release support

"Any AUTOSAR released" is implemented as a **mechanism + generated metamodel +
fallback**, not a hard-coded list:

- **Schema info is read from the ARXML**: root namespace (`http://autosar.org/
  schema/r4.0`, `http://autosar.org/3.x`, ...), `xsi:schemaLocation`, schema
  file id `AUTOSAR_<NNNNN>.xsd` / `AUTOSAR_4-*.xsd` / `AUTOSAR_3-*.xsd`,
  `autosar.soc`, `xsi:type`. See `arxml.Detect`.
- **CP4 + AP + Foundation + CP3**: Classic Platform 4.0.1→4.8.0/R25-11
  (`AUTOSAR_4-0-1`…`AUTOSAR_4-4-0`, `AUTOSAR_00042`…`AUTOSAR_00054`, `-AP`),
  Adaptive Platform R19-03→R25-11, shared Foundation, legacy AUTOSAR 3.x.
- **All released AUTOSAR schemas** are supported by generating an
  ARTop-compatible Ecore from the official public `AUTOSAR_MMOD_XMLSchema`
  (`AUTOSAR_FO_TPS_XMLSchemaProductionRules` inverse):

  ```sh
  go run ./tools/ecoregen -in AUTOSAR_00051.xsd -out AUTOSAR.ecore
  ```

  registered via `artop.Registry.RegisterReleaseXSD`. Shipped generated set +
  `DefaultMetamodel`. Unknown metaclass/feature/enum/literal is **synthesized
  and retained** (no data loss); `Registry.Resolve` falls back
  exact → alias → family → nearest → `DefaultMetamodel` → synthesized. AUTOSAR
  **member** organizations may `Register` the official ARTop `AUTOSAR.ecore` /
  `AUTOSAR.metamodelNNN`, which takes precedence.
- **Validating parser**: structural + XSD-subset + AUTOSAR model-constraint
  checks produce `Diagnostic`s (errors + warnings); strict or lenient.

## ARTop fidelity

Metaclasses named as in ARTop (`ARObject`,`Autosar`,`ARPackage`,`Referrable`,
`Identifiable`,`ARElement`,`ApplicationSwComponentType`,`SwcInternalBehavior`,
`RunnableEntity`,`PPortPrototype`,`RPortPrototype`,`SenderReceiverInterface`,...),
inheritance chains, `EReference` containment/`eOpposite`, `EDataType`
(`ARNumerical`,`ARBoolean`,`ARString`,`Identifier`,`UUID`,...), `EEnum`,
`EAnnotation` carrying `mmt.qualifiedName`, `atpSplitable`, `atpVariation`,
`atpIdentityContributor`, `atpBlueprintable`, `atpObject`, `xml.*`, `pureMM.*`,
`mmt.RestrictToStandards`, `vh.latestBindingTime`, `xml.sequenceOffset`. ARTop
derived/`EOperation`s are re-implemented in Go.

## License

See `LICENSE`. **AUTOSAR disclaimer + attribution** in `NOTICE`. Generated
metamodels derive from AUTOSAR public schemas; no ARTop-member-confidential
artifacts are included.
