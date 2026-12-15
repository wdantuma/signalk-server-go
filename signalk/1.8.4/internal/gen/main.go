// Command gen generates Go types from the Signal K JSON schemas.
//
// It understands the subset of JSON Schema draft-04 used by the Signal K
// specification: $ref (relative, local and the json-schema.org geojson ids),
// properties, patternProperties, allOf, oneOf/anyOf, items (single and tuple)
// and scalar types. It only uses the Go standard library.
//
// Usage:
//
//	go run ./internal/gen -schemas ../schemas -out signalk/types_gen.go
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func main() {
	schemaDir := flag.String("schemas", "../schemas", "directory containing the Signal K JSON schemas")
	out := flag.String("out", "signalk/types_gen.go", "output Go file")
	pkg := flag.String("package", "signalk", "Go package name")
	flag.Parse()

	g, err := load(*schemaDir)
	if err != nil {
		log.Fatal(err)
	}
	src, err := g.generate(*pkg)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		log.Fatal(err)
	}
}

// ---------------------------------------------------------------------------
// Ordered JSON

// object is a JSON object that remembers the order of its keys, so the
// generated struct fields follow the order of the schema.
type object struct {
	keys []string
	m    map[string]any
}

func (o *object) get(k string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.m[k]
	return v, ok
}

func (o *object) obj(k string) *object {
	v, _ := o.get(k)
	r, _ := v.(*object)
	return r
}

func (o *object) str(k string) string {
	v, _ := o.get(k)
	s, _ := v.(string)
	return s
}

func (o *object) has(k string) bool {
	_, ok := o.get(k)
	return ok
}

func parseJSON(r io.Reader) (any, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	return parseValue(dec)
}

func parseValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		o := &object{m: map[string]any{}}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			k := kt.(string)
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			if _, dup := o.m[k]; !dup {
				o.keys = append(o.keys, k)
			}
			o.m[k] = v
		}
		_, err := dec.Token()
		return o, err
	case '[':
		var a []any
		for dec.More() {
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err := dec.Token()
		return a, err
	}
	return nil, fmt.Errorf("unexpected delimiter %v", d)
}

// ---------------------------------------------------------------------------
// Schema locations

// loc addresses a schema node: a file (relative to the schema directory)
// and a JSON pointer inside it.
type loc struct{ file, ptr string }

func (l loc) key() string { return l.file + "#" + l.ptr }

func (l loc) child(segs ...string) loc {
	p := l.ptr
	for _, s := range segs {
		s = strings.ReplaceAll(s, "~", "~0")
		s = strings.ReplaceAll(s, "/", "~1")
		p += "/" + s
	}
	return loc{l.file, p}
}

type generator struct {
	files map[string]any
	ids   map[string]string // schema "id" (without fragment) -> file

	named     map[string]string // loc key -> reserved type name
	namedLocs []loc
	usedNames map[string]bool

	memo      map[string]string // loc key -> Go type expression
	canonMemo map[string]string // canonical inline object -> type name
	done      map[string]bool   // named types already emitted

	typeKind  map[string]string   // type name -> struct, map, slice, alias, scalar
	knownKeys map[string][]string // struct name -> JSON keys handled by fields
	hasExtra  map[string]bool     // struct name -> has custom (un)marshalling

	decls bytes.Buffer
}

func load(dir string) (*generator, error) {
	g := &generator{
		files:     map[string]any{},
		ids:       map[string]string{},
		named:     map[string]string{},
		usedNames: map[string]bool{},
		memo:      map[string]string{},
		canonMemo: map[string]string{},
		done:      map[string]bool{},
		typeKind:  map[string]string{},
		knownKeys: map[string][]string{},
		hasExtra:  map[string]bool{},
	}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".json") {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		v, err := parseJSON(f)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		g.files[rel] = v
		if o, ok := v.(*object); ok {
			if id := o.str("id"); id != "" {
				g.ids[strings.TrimSuffix(id, "#")] = rel
			}
		}
		return nil
	})
	return g, err
}

func (g *generator) node(l loc) *object {
	var cur any = g.files[l.file]
	if cur == nil {
		log.Fatalf("unknown schema file %q", l.file)
	}
	if l.ptr == "" || l.ptr == "/" {
		o, _ := cur.(*object)
		return o
	}
	for _, seg := range strings.Split(strings.TrimPrefix(l.ptr, "/"), "/") {
		seg = strings.ReplaceAll(seg, "~1", "/")
		seg = strings.ReplaceAll(seg, "~0", "~")
		switch c := cur.(type) {
		case *object:
			cur = c.m[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i >= len(c) {
				log.Fatalf("bad pointer %s", l.key())
			}
			cur = c[i]
		default:
			log.Fatalf("bad pointer %s", l.key())
		}
	}
	o, _ := cur.(*object)
	return o
}

func (g *generator) refTarget(from loc, ref string) loc {
	u, frag, _ := strings.Cut(ref, "#")
	file := from.file
	switch {
	case u == "":
	case strings.Contains(u, "://"):
		f, ok := g.ids[u]
		if !ok {
			// a schema without "id" next to one that has one, such as
			// external/geojson/crs.json
			for id, idFile := range g.ids {
				if path.Dir(id) == path.Dir(u) {
					f = path.Join(path.Dir(idFile), path.Base(u))
					_, ok = g.files[f]
					break
				}
			}
		}
		if !ok {
			log.Fatalf("%s: cannot resolve remote $ref %q", from.key(), ref)
		}
		file = f
	default:
		file = path.Clean(path.Join(path.Dir(from.file), u))
	}
	if _, ok := g.files[file]; !ok {
		log.Fatalf("%s: $ref %q points to unknown file %q", from.key(), ref, file)
	}
	return loc{file, frag}
}

// resolve follows $ref until it reaches a node without one.
func (g *generator) resolve(l loc) loc {
	for i := 0; i < 32; i++ {
		ref := g.node(l).str("$ref")
		if ref == "" {
			return l
		}
		l = g.refTarget(l, ref)
	}
	log.Fatalf("$ref loop at %s", l.key())
	return l
}

// ---------------------------------------------------------------------------
// Classification

var typeKeywords = []string{"type", "properties", "patternProperties", "items", "$ref", "allOf", "oneOf", "anyOf", "enum", "additionalProperties"}

// constraintOnly reports whether a schema only validates (e.g. a branch of
// anyOf that just lists required properties) and does not shape the data.
func constraintOnly(s *object) bool {
	for _, k := range typeKeywords {
		if v, ok := s.get(k); ok {
			if k == "additionalProperties" {
				if _, isObj := v.(*object); !isObj {
					continue
				}
			}
			return false
		}
	}
	return true
}

func (g *generator) branches(l loc, kw string) []loc {
	arr, _ := g.node(l).m[kw].([]any)
	var out []loc
	for i := range arr {
		b := l.child(kw, strconv.Itoa(i))
		if !constraintOnly(g.node(b)) {
			out = append(out, b)
		}
	}
	return out
}

func (g *generator) unionBranches(l loc) []loc {
	return append(g.branches(l, "oneOf"), g.branches(l, "anyOf")...)
}

// kind returns object, array, string, number, integer, boolean, any or union
// (a oneOf/anyOf whose branches have different kinds).
func (g *generator) kind(l loc) string { return g.kindDepth(l, 0) }

func (g *generator) kindDepth(l loc, depth int) string {
	if depth > 16 {
		return "any"
	}
	l = g.resolve(l)
	s := g.node(l)
	switch t := s.m["type"].(type) {
	case string:
		if t == "null" {
			return "any"
		}
		return t
	case []any:
		var ts []string
		for _, x := range t {
			if x != "null" {
				ts = append(ts, x.(string))
			}
		}
		if len(ts) == 1 {
			return ts[0]
		}
		return "any"
	}
	if s.has("properties") || s.has("patternProperties") || s.obj("additionalProperties") != nil {
		return "object"
	}
	if s.has("items") {
		return "array"
	}
	for _, b := range g.branches(l, "allOf") {
		if k := g.kindDepth(b, depth+1); k != "any" {
			return k
		}
	}
	if bs := g.unionBranches(l); len(bs) > 0 {
		k0 := g.kindDepth(bs[0], depth+1)
		for _, b := range bs[1:] {
			if g.kindDepth(b, depth+1) != k0 {
				return "union"
			}
		}
		return k0
	}
	if e, ok := s.m["enum"].([]any); ok && len(e) > 0 {
		switch e[0].(type) {
		case string:
			return "string"
		case json.Number:
			return "number"
		case bool:
			return "boolean"
		}
	}
	return "any"
}

// canon is a canonical form of a schema node, ignoring documentation, used to
// decide whether two schemas would produce the same Go type.
func (g *generator) canon(l loc) string {
	var b strings.Builder
	var walk func(v any, at loc)
	walk = func(v any, at loc) {
		switch v := v.(type) {
		case *object:
			keys := append([]string(nil), v.keys...)
			sort.Strings(keys)
			b.WriteByte('{')
			for _, k := range keys {
				switch k {
				case "description", "title", "example", "id", "name", "$schema", "default", "units", "FIXME":
					continue
				}
				fmt.Fprintf(&b, "%q:", k)
				if k == "$ref" {
					fmt.Fprintf(&b, "%q,", g.refTarget(at, v.str("$ref")).key())
					continue
				}
				walk(v.m[k], at)
				b.WriteByte(',')
			}
			b.WriteByte('}')
		case []any:
			b.WriteByte('[')
			for _, x := range v {
				walk(x, at)
				b.WriteByte(',')
			}
			b.WriteByte(']')
		default:
			fmt.Fprintf(&b, "%v", v)
		}
	}
	walk(g.node(l), l)
	return b.String()
}

// ---------------------------------------------------------------------------
// Object shapes

type prop struct {
	key       string
	ats       []loc // all definitions of the property; allOf intersects them
	required  bool
	fromUnion bool
	raw       bool // conflicting definitions across union branches
	varies    bool // defined differently by union branches
}

type shape struct {
	props    []*prop
	idx      map[string]*prop
	embeds   []string
	patterns []loc
	mixed    bool // oneOf/anyOf with branches of different kinds
	noEmbed  map[string]bool
}

func (sh *shape) isStruct() bool { return len(sh.props) > 0 || len(sh.embeds) > 0 }

// shapeOf collects the members of the object described by all of locs. A
// named struct referenced through allOf is embedded, unless one of its members
// is also defined elsewhere: then it is flattened so that both definitions of
// that member can be merged.
func (g *generator) shapeOf(top bool, locs ...loc) *shape {
	noEmbed := map[string]bool{}
	for {
		sh := &shape{idx: map[string]*prop{}, noEmbed: noEmbed}
		for _, l := range locs {
			g.collect(sh, l, top, false, 0)
		}
		seen := map[string]bool{}
		for k := range sh.idx {
			seen[k] = true
		}
		conflict := false
		for _, e := range sh.embeds {
			for _, k := range g.knownKeys[e] {
				if seen[k] {
					noEmbed[e] = true
					conflict = true
					break
				}
			}
			for _, k := range g.knownKeys[e] {
				seen[k] = true
			}
		}
		if !conflict {
			return sh
		}
	}
}

func (g *generator) collect(sh *shape, l loc, top, inUnion bool, depth int) {
	if depth > 16 {
		return
	}
	if ref := g.node(l).str("$ref"); ref != "" {
		t := g.resolve(l)
		// Embed named structs, except in oneOf/anyOf branches, whose members
		// are all optional: those are flattened instead.
		if name, ok := g.named[t.key()]; ok && !top && !inUnion && !sh.noEmbed[name] && g.isPlainStruct(t, depth) {
			g.ensureNamed(t)
			for _, e := range sh.embeds {
				if e == name {
					return
				}
			}
			sh.embeds = append(sh.embeds, name)
			return
		}
		g.collect(sh, t, top, inUnion, depth+1)
		return
	}
	s := g.node(l)

	if props := s.obj("properties"); props != nil {
		for _, k := range props.keys {
			at := l.child("properties", k)
			empty := len(g.node(at).keys) == 0
			if p, ok := sh.idx[k]; ok {
				switch {
				case empty:
				case inUnion && !p.fromUnion:
					// the base definition wins over a branch
				case inUnion && g.canon(p.ats[0]) != g.canon(at):
					p.varies = true
					if g.kind(p.ats[0]) != g.kind(at) || g.kind(at) == "object" || g.kind(at) == "array" {
						p.raw = true
					}
				case inUnion:
				default:
					c := g.canon(at)
					dup := false
					for _, a := range p.ats {
						dup = dup || g.canon(a) == c
					}
					if !dup {
						p.ats = append(p.ats, at)
					}
				}
				continue
			}
			p := &prop{key: k, ats: []loc{at}, fromUnion: inUnion}
			sh.props = append(sh.props, p)
			sh.idx[k] = p
		}
	}
	if pp := s.obj("patternProperties"); pp != nil {
		for _, k := range pp.keys {
			sh.patterns = append(sh.patterns, l.child("patternProperties", k))
		}
	}
	if s.obj("additionalProperties") != nil {
		sh.patterns = append(sh.patterns, l.child("additionalProperties"))
	}
	for _, b := range g.branches(l, "allOf") {
		g.collect(sh, b, false, inUnion, depth+1)
	}
	if bs := g.unionBranches(l); len(bs) > 0 {
		for _, b := range bs {
			if g.kind(b) != "object" {
				sh.mixed = true
				return
			}
		}
		for _, b := range bs {
			g.collect(sh, b, false, true, depth+1)
		}
	}
	// required may list properties that were added by allOf members
	if !inUnion {
		if req, ok := s.m["required"].([]any); ok {
			for _, r := range req {
				if p, ok := sh.idx[r.(string)]; ok {
					p.required = true
				}
			}
		}
	}
}

// isPlainStruct reports whether the named type at l is a struct that can be
// embedded: one without custom JSON methods.
func (g *generator) isPlainStruct(l loc, depth int) bool {
	if g.kind(l) != "object" {
		return false
	}
	sh := &shape{idx: map[string]*prop{}}
	g.collect(sh, l, true, false, depth+1)
	return sh.isStruct() && len(sh.patterns) == 0 && !sh.mixed
}

// ---------------------------------------------------------------------------
// Names

var initialisms = map[string]bool{
	"AC": true, "AIS": true, "API": true, "CRS": true, "DC": true, "ETA": true, "GNSS": true,
	"HF": true, "HTTP": true, "ID": true, "IMO": true, "JSON": true, "MMSI": true, "PGN": true,
	"SAR": true, "TCP": true, "URL": true, "UUID": true, "VHF": true, "WS": true,
}

func goName(s string) string {
	if s == "$source" {
		return "SourceRef"
	}
	prefix := ""
	if strings.HasPrefix(s, "$") {
		prefix = "Dollar"
	}
	var words []string
	var cur []rune
	rs := []rune(s)
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	for i, r := range rs {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if unicode.IsUpper(r) && len(cur) > 0 {
			prev := cur[len(cur)-1]
			nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	var b strings.Builder
	b.WriteString(prefix)
	for _, w := range words {
		if up := strings.ToUpper(w); initialisms[up] {
			b.WriteString(up)
			continue
		}
		rw := []rune(w)
		b.WriteString(string(unicode.ToUpper(rw[0])) + string(rw[1:]))
	}
	n := b.String()
	if n == "" || unicode.IsDigit([]rune(n)[0]) {
		n = "X" + n
	}
	return n
}

func (g *generator) uniqueName(n string) string {
	if !g.usedNames[n] {
		g.usedNames[n] = true
		return n
	}
	for i := 2; ; i++ {
		c := n + strconv.Itoa(i)
		if !g.usedNames[c] {
			g.usedNames[c] = true
			return c
		}
	}
}

var rootNames = map[string]string{
	"signalk.json":                   "SignalK",
	"external/geojson/geojson.json":  "GeoJSON",
	"external/geojson/geometry.json": "Geometry",
	"external/geojson/crs.json":      "CRS",
	"external/geojson/bbox.json":     "BBox",
}

func rootName(file string) string {
	if n, ok := rootNames[file]; ok {
		return n
	}
	base := strings.TrimSuffix(path.Base(file), ".json")
	if strings.HasPrefix(file, "messages/") {
		return goName(base) + "Message"
	}
	return goName(base)
}

// fileOrder lists the schema files with the shared ones first, so that they
// get the plain names when names collide.
func (g *generator) fileOrder() []string {
	rank := func(f string) int {
		switch {
		case f == "definitions.json":
			return 0
		case f == "signalk.json":
			return 1
		case f == "vessel.json":
			return 2
		case strings.HasPrefix(f, "groups/"):
			return 3
		case strings.HasPrefix(f, "external/"):
			return 5
		}
		return 4
	}
	var fs []string
	for f := range g.files {
		fs = append(fs, f)
	}
	sort.Slice(fs, func(i, j int) bool {
		if rank(fs[i]) != rank(fs[j]) {
			return rank(fs[i]) < rank(fs[j])
		}
		return fs[i] < fs[j]
	})
	return fs
}

func (g *generator) reserveNames() {
	reserve := func(l loc, n string) {
		g.named[l.key()] = g.uniqueName(n)
		g.namedLocs = append(g.namedLocs, l)
	}
	order := g.fileOrder()
	for _, f := range order {
		if f != "definitions.json" {
			reserve(loc{f, ""}, rootName(f))
		}
	}
	for _, f := range order {
		root := g.node(loc{f, ""})
		defs := root.obj("definitions")
		if defs == nil {
			continue
		}
		for _, d := range defs.keys {
			n := goName(d)
			if g.usedNames[n] {
				n = rootName(f) + n
			}
			reserve(loc{f, "/definitions/" + d}, n)
		}
	}
}

// ---------------------------------------------------------------------------
// Type generation

func (g *generator) generate(pkg string) ([]byte, error) {
	g.reserveNames()
	// definitions first, so that inline types they share with the file
	// roots are named after the definition
	for _, l := range g.namedLocs {
		if l.ptr != "" {
			g.ensureNamed(l)
		}
	}
	for _, l := range g.namedLocs {
		g.ensureNamed(l)
	}
	var out bytes.Buffer
	out.WriteString("// Code generated by go/internal/gen from the Signal K JSON schemas; DO NOT EDIT.\n\n")
	fmt.Fprintf(&out, "package %s\n\n", pkg)
	out.WriteString("import (\n\t\"encoding/json\"\n")
	if len(g.hasExtra) > 0 {
		out.WriteString("\t\"fmt\"\n")
	}
	out.WriteString(")\n\n")
	out.Write(g.decls.Bytes())
	if len(g.hasExtra) > 0 {
		out.WriteString(extraHelpers)
	}
	src, err := format.Source(out.Bytes())
	if err != nil {
		return out.Bytes(), fmt.Errorf("formatting generated code: %w", err)
	}
	return src, nil
}

// goType returns the Go type for the schema at l, generating declarations as
// needed. hint names any new inline type.
func (g *generator) goType(l loc, hint string) string {
	if g.node(l).str("$ref") != "" {
		t := g.resolve(l)
		if name, ok := g.named[t.key()]; ok {
			g.ensureNamed(t)
			return name
		}
		return g.goType(t, hint)
	}
	if t, ok := g.memo[l.key()]; ok {
		return t
	}
	var t string
	switch k := g.kind(l); k {
	case "string":
		t = "string"
	case "number":
		t = "float64"
	case "integer":
		t = "int64"
	case "boolean":
		t = "bool"
	case "array":
		t = g.arrayType(l, hint)
	case "object":
		t = g.objectType(l, hint, "")
	case "union":
		t = "json.RawMessage"
	default:
		t = "any"
	}
	g.memo[l.key()] = t
	return t
}

func (g *generator) arrayType(l loc, hint string) string {
	at := l
	s := g.node(l)
	if !s.has("items") {
		for _, b := range append(g.branches(l, "allOf"), g.unionBranches(l)...) {
			r := g.resolve(b)
			if g.node(r).has("items") {
				at, s = r, g.node(r)
				break
			}
		}
	}
	switch items := s.m["items"].(type) {
	case *object:
		return "[]" + g.goType(at.child("items"), hint+"Item")
	case []any:
		if len(items) == 0 {
			return "[]any"
		}
		c0 := g.canon(at.child("items", "0"))
		k0 := g.kind(at.child("items", "0"))
		same, sameKind := true, true
		for i := 1; i < len(items); i++ {
			it := at.child("items", strconv.Itoa(i))
			same = same && g.canon(it) == c0
			sameKind = sameKind && g.kind(it) == k0
		}
		if !same {
			if t, ok := map[string]string{"string": "string", "number": "float64", "integer": "int64", "boolean": "bool"}[k0]; ok && sameKind {
				return "[]" + t
			}
			return "[]any"
		}
		return "[]" + g.goType(at.child("items", "0"), hint+"Item")
	}
	return "[]any"
}

// objectType returns the type for an object schema. With name set, it
// declares that named type; otherwise it may return a map type or declare an
// inline struct named after hint.
func (g *generator) objectType(l loc, hint, name string) string {
	sh := g.shapeOf(true, l)
	if sh.mixed && !sh.isStruct() {
		if name != "" {
			g.declare(name, "alias", l, "", fmt.Sprintf("type %s = json.RawMessage\n", name))
			return name
		}
		return "json.RawMessage"
	}
	if !sh.isStruct() {
		base := name
		if base == "" {
			base = hint
		}
		vt := "any"
		if len(sh.patterns) > 0 {
			vt = g.patternType(sh, base+"Entry", false)
		}
		if name != "" {
			g.declare(name, "map", l, "", fmt.Sprintf("type %s map[string]%s\n", name, vt))
			return name
		}
		return "map[string]" + vt
	}
	if name == "" {
		c := g.canon(l)
		if n, ok := g.canonMemo[c]; ok {
			return n
		}
		name = g.uniqueName(hint)
		g.canonMemo[c] = name
		g.memo[l.key()] = name
	}
	g.emitStruct(name, g.node(l), sh)
	return name
}

// propType returns the type of a struct member. A member defined in several
// allOf members gets a struct that merges the definitions.
func (g *generator) propType(p *prop, hint string) string {
	if p.raw {
		return "json.RawMessage"
	}
	if len(p.ats) == 1 {
		return g.goType(p.ats[0], hint)
	}
	var cs []string
	for _, a := range p.ats {
		if g.kind(a) != "object" {
			return g.goType(p.ats[0], hint)
		}
		cs = append(cs, g.canon(a))
	}
	c := strings.Join(cs, "&")
	if n, ok := g.canonMemo[c]; ok {
		return n
	}
	sh := g.shapeOf(false, p.ats...)
	if !sh.isStruct() {
		return g.goType(p.ats[0], hint)
	}
	name := g.uniqueName(hint)
	g.canonMemo[c] = name
	g.emitStruct(name, g.docNode(p.ats), sh)
	return name
}

// docNode returns the first of locs that is documented.
func (g *generator) docNode(locs []loc) *object {
	for _, l := range locs {
		if n := g.node(l); n.str("description") != "" {
			return n
		}
	}
	for _, l := range locs {
		if n := g.node(g.resolve(l)); n.str("description") != "" {
			return n
		}
	}
	return g.node(locs[0])
}

// typed reports whether a schema restricts the JSON type of its value.
func (g *generator) typed(l loc) bool {
	l = g.resolve(l)
	if g.node(l).has("type") {
		return true
	}
	for _, b := range g.branches(l, "allOf") {
		if g.typed(b) {
			return true
		}
	}
	bs := g.unionBranches(l)
	for _, b := range bs {
		if !g.typed(b) {
			return false
		}
	}
	return len(bs) > 0
}

// patternType is the type of the members matched by patternProperties. For
// Extra, it is json.RawMessage when the schema does not restrict the type of
// the members: such objects (sources, for one) hold values of any kind in
// practice.
func (g *generator) patternType(sh *shape, hint string, extra bool) string {
	if extra && !g.typed(sh.patterns[0]) {
		return "json.RawMessage"
	}
	c0 := g.canon(sh.patterns[0])
	for _, p := range sh.patterns[1:] {
		if g.canon(p) != c0 {
			return "json.RawMessage"
		}
	}
	return g.goType(sh.patterns[0], hint)
}

func (g *generator) ensureNamed(l loc) {
	k := l.key()
	if g.done[k] {
		return
	}
	g.done[k] = true
	name := g.named[k]
	if l.ptr == "" && constraintOnly(g.node(l)) {
		// a file that only holds definitions, such as definitions.json
		return
	}
	r := g.resolve(l)
	if r != l {
		// a definition that is only a $ref: alias the target
		t := g.goType(l, name)
		g.declare(name, g.typeKind[t], l, "", fmt.Sprintf("type %s = %s\n", name, t))
		return
	}
	switch kd := g.kind(l); kd {
	case "object":
		g.objectType(l, name, name)
	case "union":
		g.declare(name, "alias", l, "", fmt.Sprintf("type %s = json.RawMessage\n", name))
	case "any":
		g.declare(name, "alias", l, "", fmt.Sprintf("type %s = any\n", name))
	case "array":
		t := g.arrayType(l, name)
		g.declare(name, "slice", l, "", fmt.Sprintf("type %s %s\n", name, t))
	default:
		base := map[string]string{"string": "string", "number": "float64", "integer": "int64", "boolean": "bool"}[kd]
		var consts strings.Builder
		if e, ok := g.node(l).m["enum"].([]any); ok && kd == "string" {
			consts.WriteString("\nconst (\n")
			for _, v := range e {
				s := v.(string)
				fmt.Fprintf(&consts, "\t%s%s %s = %q\n", name, goName(s), name, s)
			}
			consts.WriteString(")\n")
		}
		g.declare(name, "scalar", l, consts.String(), fmt.Sprintf("type %s %s\n", name, base))
	}
}

func (g *generator) declare(name, kind string, l loc, after, decl string) {
	g.typeKind[name] = kind
	g.decls.WriteString(docComment(name, g.node(l), ""))
	g.decls.WriteString(decl)
	g.decls.WriteString(after)
	g.decls.WriteString("\n")
}

type field struct {
	name, typ, tag, doc string
	embedded            bool
}

func (g *generator) emitStruct(name string, doc *object, sh *shape) {
	g.typeKind[name] = "struct"
	var fields []field
	var keys []string
	used := map[string]bool{"Extra": len(sh.patterns) > 0}
	for _, e := range sh.embeds {
		used[e] = true
		fields = append(fields, field{name: e, embedded: true})
		keys = append(keys, g.knownKeys[e]...)
	}
	for _, p := range sh.props {
		fn := goName(p.key)
		for used[fn] {
			fn += "_"
		}
		used[fn] = true
		var t string
		if p.raw {
			t = "json.RawMessage"
		} else {
			t = g.propType(p, name+fn)
		}
		tag := p.key
		if !p.required || p.fromUnion {
			tag += ",omitempty"
			if g.pointerable(t) {
				t = "*" + t
			}
		}
		doc := docComment("", g.docNode(p.ats), "\t")
		if p.varies {
			doc = "\t// Its schema differs between the alternatives (oneOf/anyOf) of this object.\n"
		}
		fields = append(fields, field{name: fn, typ: t, tag: tag, doc: doc})
		keys = append(keys, p.key)
	}
	g.knownKeys[name] = keys

	var b strings.Builder
	b.WriteString(docComment(name, doc, ""))
	fmt.Fprintf(&b, "type %s struct {\n", name)
	for _, f := range fields {
		if f.embedded {
			fmt.Fprintf(&b, "\t%s\n", f.name)
			continue
		}
		b.WriteString(f.doc)
		fmt.Fprintf(&b, "\t%s %s `json:%q`\n", f.name, f.typ, f.tag)
	}
	if len(sh.patterns) > 0 {
		vt := g.patternType(sh, name+"Entry", true)
		g.hasExtra[name] = true
		b.WriteString("\t// Extra holds the members whose names are not listed above\n\t// (the schema's patternProperties).\n")
		fmt.Fprintf(&b, "\tExtra map[string]%s `json:\"-\"`\n", vt)
		b.WriteString("}\n\n")
		fmt.Fprintf(&b, "var knownKeys%s = %#v\n\n", name, keys)
		fmt.Fprintf(&b, `// UnmarshalJSON decodes the listed members into their fields and the others into Extra.
func (v *%[1]s) UnmarshalJSON(data []byte) error {
	type plain %[1]s
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	extra, err := unmarshalExtra[%[2]s](data, knownKeys%[1]s)
	if err != nil {
		return fmt.Errorf("%[1]s: %%w", err)
	}
	p.Extra = extra
	*v = %[1]s(p)
	return nil
}

// MarshalJSON encodes the fields and the members of Extra.
func (v %[1]s) MarshalJSON() ([]byte, error) {
	type plain %[1]s
	return marshalExtra(plain(v), v.Extra)
}
`, name, vt)
	} else {
		b.WriteString("}\n")
	}
	b.WriteString("\n")
	g.decls.WriteString(b.String())
}

// pointerable reports whether an optional field of type t should be a pointer
// so that "absent" can be told apart from the zero value.
func (g *generator) pointerable(t string) bool {
	if strings.HasPrefix(t, "[]") || strings.HasPrefix(t, "map[") || t == "any" || t == "json.RawMessage" {
		return false
	}
	switch g.typeKind[t] {
	case "map", "slice", "alias":
		return false
	}
	return true
}

func docComment(name string, s *object, indent string) string {
	var parts []string
	desc := strings.TrimSpace(s.str("description"))
	if desc == "" {
		desc = strings.TrimSpace(strings.TrimSuffix(s.str("title"), "."))
	}
	if desc != "" {
		if !strings.HasSuffix(desc, ".") {
			desc += "."
		}
		parts = append(parts, desc)
	}
	if u := s.str("units"); u != "" {
		parts = append(parts, "Units: "+u+".")
	}
	if e, ok := s.m["enum"].([]any); ok && name == "" {
		var vs []string
		for _, v := range e {
			vs = append(vs, fmt.Sprintf("%q", fmt.Sprint(v)))
		}
		parts = append(parts, "One of: "+strings.Join(vs, ", ")+".")
	}
	if len(parts) == 0 {
		if name == "" {
			return ""
		}
		return fmt.Sprintf("%s// %s is generated from the Signal K schema.\n", indent, name)
	}
	text := strings.Join(parts, " ")
	if name != "" {
		text = name + ": " + text
	}
	var b strings.Builder
	for _, line := range wrap(text, 80) {
		b.WriteString(indent + "// " + line + "\n")
	}
	return b.String()
}

func wrap(s string, width int) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		var line string
		for _, w := range strings.Fields(para) {
			if line != "" && len(line)+1+len(w) > width {
				lines = append(lines, line)
				line = ""
			}
			if line != "" {
				line += " "
			}
			line += w
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

const extraHelpers = `
// unmarshalExtra decodes the members of a JSON object that are not in known.
func unmarshalExtra[V any](data []byte, known []string) (map[string]V, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	for _, k := range known {
		delete(raw, k)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	extra := make(map[string]V, len(raw))
	for k, m := range raw {
		var v V
		if err := json.Unmarshal(m, &v); err != nil {
			return nil, fmt.Errorf("%q: %w", k, err)
		}
		extra[k] = v
	}
	return extra, nil
}

// marshalExtra encodes v and adds the members of extra to the object.
func marshalExtra[V any](v any, extra map[string]V) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return data, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	for k, x := range extra {
		if _, ok := obj[k]; ok {
			continue
		}
		m, err := json.Marshal(x)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", k, err)
		}
		obj[k] = m
	}
	return json.Marshal(obj)
}
`
