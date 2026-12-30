// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Package variant reads variants/<package>-<tag>.env, one carrier's file:
// the package and tag it publishes as, the Containerfile stage that builds
// it, and the build arguments that make it this variant rather than
// another, and refuses a file that says anything else.
//
// Every build takes its inputs from here: `just build-variant` and the
// build workflow both build the stage cmd/native-tools-buildargs names and
// pass the build arguments it prints, and the workflows' matrices list the
// variants it lists. A file cannot override a pin the Containerfile holds,
// such as a tool's commit or the toolchain image, where Renovate would
// never see it; nor set what the build passes itself.
//
// The file holds lines of KEY=value:
//
//   - PACKAGE, TAG and TARGET, each once: PACKAGE one of Packages, TAG
//     lower-case letters and digits joined by hyphens and not ending in
//     -amd64, -arm64 or -staging, which the publish job's own tags end in,
//     and TARGET a stage name ending in -carrier; the file's name is
//     PACKAGE-TAG.env;
//   - any other key once, upper-case letters, digits and underscores,
//     which a stage of the Containerfile declares as an ARG, so that a
//     stage reads it, and which is not one of its pins (an ARG with a
//     default anywhere); never one the build sets, RECIPE_SHA256,
//     SOURCE_DATE_EPOCH or BuildKit's platform arguments, nor one BuildKit
//     reads without a declaration, any BUILDKIT_* or *_PROXY, which would
//     change the frontend, turn the Containerfile's checks off or reach
//     every RUN;
//   - the key is everything before the first "=", and the value everything
//     after it, verbatim and possibly empty;
//   - no `"` anywhere, no whitespace at either end of a key or a value, and
//     no " #" in a value, which would read as a comment and is not one;
//   - lines that are blank, or start with "#", are skipped;
//   - the last line is read whether or not a newline ends it.
//
// Every line that breaks a rule, and every key left out, is reported, each
// naming the file, the line and the key.
package variant

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Variant is one carrier's file, read.
type Variant struct {
	// Name is the file's name without .env: Package, a hyphen, Tag.
	Name string
	// Package is the image it publishes to, ghcr.io/divbast/<Package>.
	Package string
	// Tag is its tag there.
	Tag string
	// Target is the Containerfile stage that builds its carrier.
	Target string
	// args are the file's other KEY=value lines, in its order.
	args []string
}

// What a file can get wrong. Each error Parse, Load and List return wraps
// one.
var (
	// ErrMalformed is a line that is not KEY=value.
	ErrMalformed = errors.New("not a KEY=value line")
	// ErrKey is a key that is not upper-case letters, digits and
	// underscores.
	ErrKey = errors.New("not a build argument's name: upper-case letters, digits and underscores")
	// ErrPin is a key the Containerfile pins with a default, which only the
	// Containerfile may set.
	ErrPin = errors.New("is one of the Containerfile's pins, which no variant may set")
	// ErrReserved is a key the build sets itself, or one BuildKit reads
	// without any stage declaring it.
	ErrReserved = errors.New("is the build's or BuildKit's own, never a variant's")
	// ErrUndeclared is a key no stage of the Containerfile declares, which
	// would reach no stage, as a misspelt one would not.
	ErrUndeclared = errors.New("is no ARG the Containerfile declares, so no stage would read it")
	// ErrDuplicate is a key set more than once.
	ErrDuplicate = errors.New("set more than once")
	// ErrMissing is PACKAGE, TAG or TARGET never set.
	ErrMissing = errors.New("never set")
	// ErrValue is a PACKAGE, TAG or TARGET of the wrong form.
	ErrValue = errors.New("is not of its form")
	// ErrQuote is a line holding a `"`, which would reach the build as part
	// of the value.
	ErrQuote = errors.New(`holds a " character, which the build would take as part of the value`)
	// ErrPadding is whitespace at either end of a key or a value.
	ErrPadding = errors.New("has whitespace at one end of its key or value")
	// ErrComment is a value holding " #", a comment after it that the build
	// would take as part of the value.
	ErrComment = errors.New(`holds " #", a comment the build would take as part of the value`)
	// ErrName is a variant name that is not PACKAGE-TAG, or a file whose
	// name is not its own PACKAGE-TAG.
	ErrName = errors.New("not a variant's name, PACKAGE-TAG")
)

var (
	key         = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	tagName     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	targetName  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*-carrier$`)
	variantName = regexp.MustCompile(`^[a-z0-9]+-[a-z0-9]+(-[a-z0-9]+)*$`)
	// publishTags are the suffixes of the tags the publish job pushes
	// beside :<tag>, which a tag of its own must not end in.
	publishTags = regexp.MustCompile(`-(amd64|arm64|staging)$`)
	// argLine is an ARG, its name and, after it, "=" when it has a default.
	argLine = regexp.MustCompile(`^\s*(?i:ARG)\s+([^=\s]+)(=?)`)
)

// reserved are the build arguments the build sets itself.
var reserved = []string{
	"RECIPE_SHA256", "SOURCE_DATE_EPOCH",
	"TARGETPLATFORM", "TARGETOS", "TARGETARCH", "TARGETVARIANT",
	"BUILDPLATFORM", "BUILDOS", "BUILDARCH", "BUILDVARIANT",
}

// Packages are the images this repository publishes to,
// ghcr.io/divbast/<package>. Another is a change here, never a variant's
// file alone.
var Packages = []string{"ffmpeg", "libvips", "mediainfo", "poppler", "resvg", "unrar"}

// Inputs are what a Containerfile says of its build arguments.
type Inputs struct {
	// Declared is the name of every ARG it declares, sorted.
	Declared []string
	// Pinned is the name of every ARG it gives a default, anywhere,
	// sorted: what only the Containerfile may set.
	Pinned []string
}

// ReadContainerfile returns what containerfile declares and pins. It
// refuses an ARG line of more than one name, whose later names this would
// read neither as declared nor as pinned.
func ReadContainerfile(containerfile []byte) (Inputs, error) {
	var in Inputs
	for line := range strings.Lines(string(containerfile)) {
		m := argLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if len(strings.Fields(line)) != 2 {
			return Inputs{}, fmt.Errorf("%q declares other than one name: write one name per ARG, with a default of no blanks", strings.TrimSpace(line))
		}
		in.Declared = append(in.Declared, m[1])
		if m[2] == "=" {
			in.Pinned = append(in.Pinned, m[1])
		}
	}
	for _, names := range []*[]string{&in.Declared, &in.Pinned} {
		slices.Sort(*names)
		*names = slices.Compact(*names)
	}
	return in, nil
}

// reservedKey returns whether BuildKit reads key without any stage
// declaring it, or the build sets it.
func reservedKey(key string) bool {
	return slices.Contains(reserved, key) || strings.HasPrefix(key, "BUILDKIT_") ||
		strings.HasSuffix(strings.ToUpper(key), "_PROXY")
}

// Load reads and parses <name>.env from root, the variants directory,
// against in, the Containerfile's build arguments.
func Load(root *os.Root, name string, in Inputs) (Variant, error) {
	if !variantName.MatchString(name) {
		return Variant{}, fmt.Errorf("%q: %w", name, ErrName)
	}
	file := name + ".env"
	data, err := root.ReadFile(file)
	if err != nil {
		return Variant{}, fmt.Errorf("read %s: %w", filepath.Join(root.Name(), file), err)
	}
	return Parse(filepath.Join(root.Name(), file), name, data, in)
}

// List reads every *.env file in dir, sorted by name, and returns them
// all, or every problem in any of them. A dir that does not exist holds no
// variants.
func List(dir string, in Inputs) (variants []Variant, err error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := root.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", dir, cerr)
		}
	}()
	var errs []error
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".env")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		v, err := Load(root, name, in)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		variants = append(variants, v)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return variants, nil
}

// Parse parses data, the file of the variant called name, which errors
// call file, against in, the Containerfile's build arguments. It returns
// every problem in the file joined into one error, and the zero Variant
// with it.
func Parse(file, name string, data []byte, in Inputs) (Variant, error) {
	var v Variant
	fixed := map[string]*string{"PACKAGE": &v.Package, "TAG": &v.Tag, "TARGET": &v.Target}
	forms := map[string]func(string) bool{
		"PACKAGE": func(s string) bool { return slices.Contains(Packages, s) },
		"TAG":     func(s string) bool { return tagName.MatchString(s) && !publishTags.MatchString(s) },
		"TARGET":  targetName.MatchString,
	}
	setOn := map[string]int{}
	var errs []error
	number := 0
	for line := range strings.Lines(string(data)) {
		number++
		line = strings.TrimSuffix(line, "\n")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rawKey, rawValue, ok := strings.Cut(line, "=")
		k, value := strings.TrimSpace(rawKey), strings.TrimSpace(rawValue)
		if !ok || k == "" {
			errs = append(errs, fmt.Errorf("%s:%d: %q: %w", file, number, line, ErrMalformed))
			continue
		}
		at := fmt.Sprintf("%s:%d: %s", file, number, k)
		if strings.Contains(line, `"`) {
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrQuote))
		}
		if k != rawKey || value != rawValue {
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrPadding))
		}
		if strings.Contains(rawValue, " #") {
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrComment))
		}
		field, isFixed := fixed[k]
		switch {
		case reservedKey(k):
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrReserved))
		case !key.MatchString(k):
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrKey))
		case slices.Contains(in.Pinned, k):
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrPin))
		case !isFixed && !slices.Contains(in.Declared, k):
			errs = append(errs, fmt.Errorf("%s: %w", at, ErrUndeclared))
		case setOn[k] != 0:
			errs = append(errs, fmt.Errorf("%s: %w, first on line %d", at, ErrDuplicate, setOn[k]))
		case isFixed:
			setOn[k] = number
			*field = value
			if !forms[k](value) {
				errs = append(errs, fmt.Errorf("%s: %q %w", at, value, ErrValue))
			}
		default:
			setOn[k] = number
			v.args = append(v.args, k+"="+value)
		}
	}
	for _, k := range []string{"PACKAGE", "TAG", "TARGET"} {
		if setOn[k] == 0 {
			errs = append(errs, fmt.Errorf("%s: %s: %w", file, k, ErrMissing))
		}
	}
	if len(errs) == 0 && v.Package+"-"+v.Tag != name {
		errs = append(errs, fmt.Errorf("%s: names the variant %s-%s, so its file is %s-%s.env: %w", file, v.Package, v.Tag, v.Package, v.Tag, ErrName))
	}
	if err := errors.Join(errs...); err != nil {
		return Variant{}, err
	}
	v.Name = name
	return v, nil
}

// BuildArgs returns the build arguments, one KEY=value each: PACKAGE and
// TAG, then the file's other keys in its order. TARGET is the stage to
// build, not an argument.
func (v *Variant) BuildArgs() []string {
	if v.Name == "" {
		return nil
	}
	return append([]string{"PACKAGE=" + v.Package, "TAG=" + v.Tag}, v.args...)
}
