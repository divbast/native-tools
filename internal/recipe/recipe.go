// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Package recipe computes a variant's recipe: the sha256 of what its build
// reads, and nothing else, which the records stage writes down and the
// manifest compares. A change moves the recipe of exactly the variants
// whose build reads it, so an edit to unrar's stage republishes unrar's
// variants and no other.
//
// What a variant's build reads is its target's stage chain: the target,
// every stage it names in FROM, COPY --from or RUN --mount from=, and on
// back, the shared toolchain and the check-elf stage among them. The
// recipe holds, in this order:
//
//   - the variant's file, whole: its target and every build argument;
//   - the Containerfile's parser directives, such as # check=, which
//     change how the whole file is read, and the build context's
//     .dockerignore, which changes what a COPY copies;
//   - each global ARG a stage of the chain builds FROM or declares, as
//     written, so a pin the chain reads moves it and no other pin does;
//   - each stage of the chain, by name, in the Containerfile's order, as
//     its instructions are written, heredoc bodies included, with comment
//     and blank lines left out, as BuildKit leaves them out;
//   - each file a stage of the chain copies from the build context, by
//     path and sha256, directories walked in order, and each it copies
//     from the named build context divbast-ci, ci's checkout, which every
//     build passes as .ci, read from .ci;
//   - for each stage of the chain that copies apt.lock.json, that stage's
//     own amd64 and arm64 package lists of the lock, by name and sha256,
//     as written, and none of the rest of the file: not its inputs hash,
//     which moves with apt.toml's index date every day.
//
// A stage installs or downloads its locked Debian packages with ci's
// apt-locked, which reads its own stage's object of apt.lock.json alone.
// So a stage's lock entry moves only the variants whose chain installs
// it: a toolchain package moves every recipe, and an ffmpeg variant's
// library only that variant's. A stage that runs apt-locked must copy
// apt.lock.json itself and name itself, or it would read what its recipe
// does not hold, and is refused.
//
// The runtime trees are left out. A stage named runtime-* is a consumer's
// runtime, which only the check-elf stage reads, to check binaries
// against, and nothing is built on: so its stage and the ARG it builds
// FROM, the runtime's digest, are no variant's recipe, and a runtime bump
// reruns the checks and publishes nothing. Any other stage that reads a
// runtime-* stage is refused, since its recipe would miss what it read.
//
// What the recipe could not see is refused rather than passed over: a RUN
// bind mount of the build context, which a COPY into a stage replaces; a
// stage named by its index or through an ARG; an ADD of a remote URL with
// no --checksum=; a Containerfile.dockerignore, which BuildKit prefers to
// the .dockerignore hashed here; a source with **, which Go's
// Glob and BuildKit read differently; an ARG of more than one name; an
// escape directive; and a heredoc never ended.
package recipe

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// checkStage is the stage that holds the runtime trees and check-elf, the
// one stage that may read a runtime.
const checkStage = "check-elf"

// runtimePrefix names a consumer's runtime stage.
const runtimePrefix = "runtime-"

// ciContext is the named build context every build passes, ci's checkout,
// and ciDir where it is, in the build context's directory.
const (
	ciContext = "divbast-ci"
	ciDir     = ".ci"
)

// lockFile is the apt lock a stage copies, of which it reads its own
// stage's object alone, and aptLocked the command that reads it.
const (
	lockFile  = "apt.lock.json"
	aptLocked = "apt-locked"
)

// instruction is one Containerfile instruction as BuildKit reads it.
type instruction struct {
	// cmd is its keyword, upper case.
	cmd string
	// lines are its lines as written, without comment and blank lines,
	// heredoc bodies included.
	lines []string
	// words are its words outside any heredoc body, the line
	// continuations joined.
	words []string
}

// stage is one stage: its name and its instructions, FROM first.
type stage struct {
	name         string
	instructions []instruction
}

var (
	// heredocWord is a word that starts a heredoc, as BuildKit reads one:
	// an optional file descriptor, <<, an optional - and the delimiter,
	// quoted or not, which holds no <.
	heredocWord = regexp.MustCompile(`^\d*<<(-?)([^<]+)$`)
	// directive is a parser directive, # key=value, which BuildKit reads
	// only before any other line.
	directive = regexp.MustCompile(`^#\s*([A-Za-z][A-Za-z0-9_-]*)\s*=`)
	// argRef is a reference to a build argument, $NAME or ${NAME…}.
	argRef = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	// checksum is the value of an ADD --checksum= that BuildKit holds the
	// file to: an algorithm written out, then a value. One that starts at
	// an ARG could be empty at build time, and BuildKit then checks nothing.
	checksum = regexp.MustCompile(`^(sha256|sha384|sha512):.+$`)
	// digits is a stage named by its index.
	digits = regexp.MustCompile(`^\d+$`)
)

// heredocs are the instructions in which BuildKit reads heredocs.
var heredocs = []string{"RUN", "COPY", "ADD"}

// heredoc is a heredoc awaiting its end.
type heredoc struct {
	delimiter string
	tabs      bool
}

// words splits text on blanks outside single and double quotes, keeping
// the quotes in each word, as the shell, and BuildKit's heredoc reading,
// see its words.
func words(text string) []string {
	var out []string
	var word strings.Builder
	var quote rune
	in := false
	for _, r := range text {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if in {
				out = append(out, word.String())
				word.Reset()
				in = false
			}
			continue
		}
		word.WriteRune(r)
		in = true
	}
	if in {
		out = append(out, word.String())
	}
	return out
}

// parse splits containerfile into its parser directives and its
// instructions. It refuses an escape directive, which would change what a
// line continuation is, and a heredoc the file never ends.
func parse(containerfile string) (directives []string, out []instruction, err error) {
	var cur *instruction
	var body []string // the current instruction's lines outside heredocs
	var pending []heredoc
	finish := func() {
		cur.words = strings.Fields(strings.Join(body, " "))
		out = append(out, *cur)
		cur, body = nil, nil
	}
	head := true
	for line := range strings.Lines(containerfile) {
		line = strings.TrimSuffix(line, "\n")
		if head {
			if m := directive.FindStringSubmatch(line); m != nil {
				if strings.EqualFold(m[1], "escape") {
					return nil, nil, fmt.Errorf("%q: an escape directive, which changes what a line continuation is; this reads only the default", line)
				}
				directives = append(directives, line)
				continue
			}
			head = false
		}
		if len(pending) > 0 {
			cur.lines = append(cur.lines, line)
			end := line
			if pending[0].tabs {
				end = strings.TrimLeft(end, "\t")
			}
			if end == pending[0].delimiter {
				pending = pending[1:]
				if len(pending) == 0 {
					finish()
				}
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if cur == nil {
			cur = &instruction{}
			if fields := strings.Fields(line); len(fields) > 0 {
				cur.cmd = strings.ToUpper(fields[0])
			}
		}
		cur.lines = append(cur.lines, line)
		text, continued := strings.CutSuffix(strings.TrimRight(line, " \t"), `\`)
		body = append(body, text)
		if slices.Contains(heredocs, cur.cmd) {
			for _, word := range words(text) {
				m := heredocWord.FindStringSubmatch(word)
				if m == nil {
					continue
				}
				if delimiter := strings.NewReplacer(`'`, "", `"`, "").Replace(m[2]); delimiter != "" {
					pending = append(pending, heredoc{delimiter: delimiter, tabs: m[1] == "-"})
				}
			}
		}
		if len(pending) == 0 && !continued {
			finish()
		}
	}
	if len(pending) > 0 {
		return nil, nil, fmt.Errorf("a heredoc the Containerfile never ends: no line %s after %q", pending[0].delimiter, cur.lines[0])
	}
	if cur != nil {
		finish()
	}
	for _, in := range out {
		if in.cmd == "ARG" && len(in.words) != 2 {
			return nil, nil, fmt.Errorf("%q declares other than one name: write one name per ARG, with a default of no blanks", strings.Join(in.lines, " "))
		}
	}
	return directives, out, nil
}

// split returns the global ARGs, before the first FROM, and the stages.
func split(instructions []instruction) (globals []instruction, stages []stage) {
	for _, in := range instructions {
		switch {
		case in.cmd == "FROM":
			name := ""
			if n := len(in.words); n >= 4 && strings.EqualFold(in.words[n-2], "AS") {
				name = strings.ToLower(in.words[n-1])
			}
			stages = append(stages, stage{name: name, instructions: []instruction{in}})
		case len(stages) == 0:
			if in.cmd == "ARG" {
				globals = append(globals, in)
			}
		default:
			last := &stages[len(stages)-1]
			last.instructions = append(last.instructions, in)
		}
	}
	return globals, stages
}

// flags returns an instruction's --flags, each without its dashes, and the
// words after them.
func flags(in instruction) (set map[string][]string, rest []string) {
	set = map[string][]string{}
	rest = in.words[1:]
	for len(rest) > 0 && strings.HasPrefix(rest[0], "--") {
		key, value, _ := strings.Cut(strings.TrimPrefix(rest[0], "--"), "=")
		set[key] = append(set[key], value)
		rest = rest[1:]
	}
	return set, rest
}

// stageRef returns ref, a stage COPY --from or RUN --mount from= names,
// lower case, or refuses one the recipe could not follow: a stage by its
// index, or one named through an ARG.
func stageRef(s stage, how, ref string) (string, error) {
	if digits.MatchString(ref) || strings.Contains(ref, "$") {
		return "", fmt.Errorf("stage %s: %s=%s names a stage by its index or through an ARG, which the recipe cannot follow; name the stage", s.name, how, ref)
	}
	return strings.ToLower(ref), nil
}

// reads returns the names a stage reads: other stages, by FROM, COPY
// --from and RUN --mount from=, the context files it copies, those it
// copies from divbast-ci as paths under .ci, and whether it copies
// apt.lock.json. globals are the global ARGs' defaults, by name, through
// which FROM can name a stage. It refuses a bind mount of the build
// context, whose files the recipe would not see, and an apt-locked run
// that reads a lock entry other than the stage's own, or a lock the stage
// did not copy.
func reads(s stage, globals map[string]string) (stages, files []string, lock bool, err error) {
	stages, files, lock, err = walk(s, globals)
	if err != nil {
		return nil, nil, false, err
	}
	if err := lockedRuns(s, lock); err != nil {
		return nil, nil, false, err
	}
	return stages, files, lock, nil
}

// lockedRuns refuses a RUN of apt-locked in s that names another stage
// than s, or that runs while s has not copied apt.lock.json itself.
func lockedRuns(s stage, lock bool) error {
	for _, in := range s.instructions {
		if in.cmd != "RUN" {
			continue
		}
		seen := 0
		for i, word := range in.words {
			if word != aptLocked && !strings.HasSuffix(word, "/"+aptLocked) {
				continue
			}
			seen++
			if i+2 >= len(in.words) || (in.words[i+1] != "install" && in.words[i+1] != "download") {
				return fmt.Errorf("stage %s: %s is run other than as %s install|download <stage>, which the recipe cannot follow", s.name, aptLocked, aptLocked)
			}
			// The stage's name, as a shell word that may end a command
			if name := strings.TrimRight(in.words[i+2], ";"); name != s.name {
				return fmt.Errorf("stage %s: %s %s %s reads another stage's packages from %s, which this stage's recipe does not hold; give the packages a stage of %s's own in apt.toml", s.name, aptLocked, in.words[i+1], name, lockFile, s.name)
			}
			if !lock {
				return fmt.Errorf("stage %s: runs %s without copying %s itself, so it reads a lock its recipe does not hold; COPY %s /tmp/ in the stage", s.name, aptLocked, lockFile, lockFile)
			}
		}
		// Any other mention, in a heredoc body, a quoted command or the
		// JSON form, is a run the words above do not show.
		if strings.Count(strings.Join(in.lines, "\n"), aptLocked) != seen {
			return fmt.Errorf("stage %s: %q names %s where the recipe cannot follow it, in a heredoc, a quoted command or the JSON form; run it as a word of the RUN line, %s install|download %s", s.name, in.lines[0], aptLocked, aptLocked, s.name)
		}
	}
	return nil
}

// walk returns what reads returns, without the apt-locked checks.
func walk(s stage, globals map[string]string) (stages, files []string, lock bool, err error) {
	fail := func(err error) ([]string, []string, bool, error) { return nil, nil, false, err }
	for i, in := range s.instructions {
		f, rest := flags(in)
		switch in.cmd {
		case "FROM":
			if i != 0 || len(rest) == 0 {
				continue
			}
			base := os.Expand(rest[0], func(name string) string {
				if v, ok := globals[name]; ok {
					return v
				}
				return "$" + name
			})
			if digits.MatchString(base) || strings.Contains(base, "$") {
				return fail(fmt.Errorf("stage %s: FROM %s names a stage by its index or through an ARG with no default, which the recipe cannot follow", s.name, rest[0]))
			}
			stages = append(stages, strings.ToLower(base))
		case "COPY", "ADD":
			if len(rest) > 0 && strings.HasPrefix(rest[0], "[") {
				return fail(fmt.Errorf("stage %s: %q is the JSON form, which this does not read", s.name, strings.Join(in.words, " ")))
			}
			if from := f["from"]; len(from) > 0 {
				if from[len(from)-1] == ciContext {
					copied, err := fromCI(s, in, rest)
					if err != nil {
						return fail(err)
					}
					files = append(files, copied...)
					continue
				}
				ref, err := stageRef(s, "--from", from[len(from)-1])
				if err != nil {
					return fail(err)
				}
				stages = append(stages, ref)
				continue
			}
			if len(rest) < 2 {
				return fail(fmt.Errorf("stage %s: %q names no source and destination", s.name, strings.Join(in.words, " ")))
			}
			for _, src := range rest[:len(rest)-1] {
				switch {
				case strings.HasPrefix(src, "<<"):
				case path.Clean(strings.TrimPrefix(src, "./")) == lockFile:
					// Its own stage's object alone, which Text hashes
					lock = true
				case strings.Contains(src, "://"):
					// A remote file is read from outside the repository, so only
					// a checksum holds it to what the line, hashed as written,
					// names.
					if in.cmd != "ADD" || !slices.ContainsFunc(f["checksum"], checksum.MatchString) {
						return fail(fmt.Errorf("stage %s: %q fetches %s with no --checksum=sha256:<hex> (or sha384, sha512) written out, so the recipe could not tell a changed file from the same one; add the checksum", s.name, strings.Join(in.words, " "), src))
					}
				default:
					files = append(files, src)
				}
			}
		case "RUN":
			for _, mount := range f["mount"] {
				// BuildKit's default mount is a bind of the build context.
				kind, from := "bind", ""
				for field := range strings.SplitSeq(mount, ",") {
					key, value, _ := strings.Cut(field, "=")
					switch key {
					case "type":
						kind = value
					case "from":
						from = value
					}
				}
				switch {
				case from != "":
					ref, err := stageRef(s, "--mount from", from)
					if err != nil {
						return fail(err)
					}
					stages = append(stages, ref)
				case kind == "bind":
					return fail(fmt.Errorf("stage %s: RUN --mount=%s binds the build context, whose files the recipe cannot see; COPY what the step needs into a stage instead, which the recipe hashes", s.name, mount))
				}
			}
		}
	}
	return stages, files, lock, nil
}

// fromCI returns the sources a COPY --from=divbast-ci names, as paths
// under .ci, where the build reads them from, and refuses one outside
// ci's checkout.
func fromCI(s stage, in instruction, rest []string) ([]string, error) {
	if len(rest) < 2 {
		return nil, fmt.Errorf("stage %s: %q names no source and destination", s.name, strings.Join(in.words, " "))
	}
	var files []string
	for _, src := range rest[:len(rest)-1] {
		clean := path.Clean(strings.TrimPrefix(src, "/"))
		if clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("stage %s: the source %s is outside the build context %s", s.name, src, ciContext)
		}
		files = append(files, path.Join(ciDir, clean))
	}
	return files, nil
}

// Of returns the recipe of the variant whose file is env and whose target
// is the stage target of containerfile, with dir as the build context: the
// sha256, in hex, of what its build reads, as the package says.
func Of(dir string, containerfile []byte, target string, env []byte) (string, error) {
	text, err := Text(dir, containerfile, target, env)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:]), nil
}

// Text returns what Of hashes, for reading.
func Text(dir string, containerfile []byte, target string, env []byte) (string, error) {
	directives, instructions, err := parse(string(containerfile))
	if err != nil {
		return "", err
	}
	globals, stages := split(instructions)
	defaults := map[string]string{}
	for _, g := range globals {
		if name, value, ok := strings.Cut(argName(g), "="); ok {
			defaults[name] = value
		}
	}
	index := map[string]int{}
	for i, s := range stages {
		if s.name != "" {
			index[s.name] = i
		}
	}

	// The chain: every stage target reaches, back to its bases.
	chain := map[int]bool{}
	locks := map[int]bool{}
	var files []string
	queue := []string{strings.ToLower(target)}
	if _, ok := index[queue[0]]; !ok {
		return "", fmt.Errorf("the Containerfile has no stage %s", target)
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		i, ok := index[name]
		if !ok || chain[i] {
			// Not a stage: an image, which the instruction names as
			// written.
			continue
		}
		chain[i] = true
		deps, copied, lock, err := reads(stages[i], defaults)
		if err != nil {
			return "", err
		}
		files = append(files, copied...)
		if lock {
			locks[i] = true
		}
		for _, dep := range deps {
			if strings.HasPrefix(dep, runtimePrefix) {
				if name != checkStage {
					return "", fmt.Errorf("stage %s reads the runtime stage %s, which only %s may: a recipe leaves runtimes out", name, dep, checkStage)
				}
				continue
			}
			queue = append(queue, dep)
		}
	}

	var b strings.Builder
	b.WriteString("native-tools recipe 1\n")
	fmt.Fprintf(&b, "variant file %d\n%s\n", len(env), env)
	// How the whole file is read, and what the build context leaves out
	for _, d := range directives {
		fmt.Fprintf(&b, "directive %s\n", d)
	}
	// BuildKit reads Containerfile.dockerignore in place of .dockerignore
	// for a build of the Containerfile, and the recipe hashes the latter.
	switch _, err := os.Stat(filepath.Join(dir, "Containerfile.dockerignore")); {
	case err == nil:
		return "", errors.New("the build context holds a Containerfile.dockerignore: BuildKit reads it in place of .dockerignore for a build of the Containerfile, and the recipe does not hash it; put its lines in .dockerignore and delete it")
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	switch ignore, err := os.ReadFile(filepath.Join(dir, ".dockerignore")); { //nolint:gosec // G304: the build context's .dockerignore
	case err == nil:
		fmt.Fprintf(&b, "dockerignore %d\n%s\n", len(ignore), ignore)
	case errors.Is(err, fs.ErrNotExist):
		b.WriteString("dockerignore none\n")
	default:
		return "", err
	}

	// The global ARGs the chain reads: those a stage builds FROM, those
	// it declares, and those their defaults name.
	wanted := map[string]bool{}
	for i := range stages {
		if !chain[i] {
			continue
		}
		for j, in := range stages[i].instructions {
			switch {
			case j == 0:
				for _, m := range argRef.FindAllStringSubmatch(strings.Join(in.words, " "), -1) {
					wanted[m[1]] = true
				}
			case in.cmd == "ARG" && len(in.words) > 1:
				name, _, _ := strings.Cut(in.words[1], "=")
				wanted[name] = true
			}
		}
	}
	// A default can name an earlier global ARG, and that one another.
	for range globals {
		for _, g := range slices.Backward(globals) {
			if name, _, _ := strings.Cut(argName(g), "="); wanted[name] {
				for _, m := range argRef.FindAllStringSubmatch(strings.Join(g.lines, "\n"), -1) {
					wanted[m[1]] = true
				}
			}
		}
	}
	for _, g := range globals {
		if name, _, _ := strings.Cut(argName(g), "="); wanted[name] {
			fmt.Fprintf(&b, "arg\n%s\n", strings.Join(g.lines, "\n"))
		}
	}

	for i, s := range stages {
		if !chain[i] {
			continue
		}
		fmt.Fprintf(&b, "stage %s\n", s.name)
		for _, in := range s.instructions {
			b.WriteString(strings.Join(in.lines, "\n") + "\n")
		}
	}

	seen := map[string]bool{}
	for _, src := range files {
		if seen[src] {
			continue
		}
		seen[src] = true
		if err := hashSource(&b, dir, src); err != nil {
			return "", err
		}
	}
	if err := hashLock(&b, dir, stages, locks); err != nil {
		return "", err
	}
	return b.String(), nil
}

// hashLock writes, for each stage of stages that locks says copies
// apt.lock.json, in the Containerfile's order, the sha256 of that stage's
// amd64 and arm64 package lists, as written: the one part of the file
// apt-locked reads for it. The stage's inputs hash is left out: the
// generator writes it from apt.toml, index date included, which Renovate
// moves every day, and apt-locked never reads it.
func hashLock(b *strings.Builder, dir string, stages []stage, locks map[int]bool) error {
	if len(locks) == 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, lockFile)) //nolint:gosec // G304: the build context's apt.lock.json
	if err != nil {
		return err
	}
	var lock struct {
		Stages map[string]json.RawMessage `json:"stages"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return fmt.Errorf("%s: %w", lockFile, err)
	}
	for i, s := range stages {
		if !locks[i] {
			continue
		}
		entry, ok := lock.Stages[s.name]
		if !ok {
			return fmt.Errorf("stage %s copies %s, which locks no stage %s: add the stage to apt.toml and regenerate the lock, or copy the lock only where apt-locked runs", s.name, lockFile, s.name)
		}
		var lists struct {
			AMD64 json.RawMessage `json:"amd64"`
			ARM64 json.RawMessage `json:"arm64"`
		}
		if err := json.Unmarshal(entry, &lists); err != nil {
			return fmt.Errorf("%s: stage %s: %w", lockFile, s.name, err)
		}
		if lists.AMD64 == nil || lists.ARM64 == nil {
			return fmt.Errorf("%s: stage %s locks no amd64 or no arm64 list: regenerate the lock", lockFile, s.name)
		}
		sum := sha256.Sum256(fmt.Appendf(nil, "amd64 %d\n%s\narm64 %d\n%s\n", len(lists.AMD64), lists.AMD64, len(lists.ARM64), lists.ARM64))
		fmt.Fprintf(b, "lock %s %s\n", strconv.Quote(s.name), hex.EncodeToString(sum[:]))
	}
	return nil
}

// argName returns a global ARG's NAME or NAME=default.
func argName(in instruction) string {
	if len(in.words) < 2 {
		return ""
	}
	return in.words[1]
}

// hashSource writes the path and sha256 of each file src names in dir, a
// path or a glob, walking directories in order.
func hashSource(b *strings.Builder, dir, src string) error {
	if strings.Contains(src, "**") {
		return fmt.Errorf("the source %s: BuildKit reads ** as any number of directories and Go's Glob as one, so the recipe could miss a file; name the files or their directory", src)
	}
	clean := path.Clean(strings.TrimPrefix(src, "./"))
	if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return fmt.Errorf("the source %s is outside the build context", src)
	}
	matches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(clean)))
	if err != nil {
		return fmt.Errorf("the source %s: %w", src, err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("the source %s: %w", src, fs.ErrNotExist)
	}
	slices.Sort(matches)
	for _, match := range matches {
		err := filepath.WalkDir(match, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%s is not a regular file", p)
			}
			data, err := os.ReadFile(p) //nolint:gosec // G304: a file the Containerfile copies from the build context
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			fmt.Fprintf(b, "file %s %s\n", strconv.Quote(filepath.ToSlash(rel)), hex.EncodeToString(sum[:]))
			return nil
		})
		if err != nil {
			return fmt.Errorf("the source %s: %w", src, err)
		}
	}
	return nil
}
