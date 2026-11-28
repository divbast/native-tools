// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Command divbast-pins fills the Containerfile's UNRAR_SHA256 with
// the checksum of the unrar tarball RARLAB serves, when Renovate's update
// of UNRAR_VERSION has emptied it.
//
// Usage:
//
//	go run ./cmd/divbast-pins [-check] [-C DIR]
//
// RARLAB publishes no checksum, so the one recorded when a version is
// first pinned is what holds the tarball from then on: the unrar stage's
// ADD --checksum refuses any other file under that name. An empty
// UNRAR_SHA256 is filled in with the sha256 of the tarball RARLAB serves
// now. A set one is never rewritten: one that RARLAB's tarball no longer
// matches is an error.
//
// Renovate runs it in each pull request that moves UNRAR_VERSION. With
// -check it writes nothing, and exits 1 if UNRAR_SHA256 is empty, so CI
// can hold the file to the pin.
//
// Exit codes:
//
//	0  UNRAR_SHA256 is set and RARLAB's tarball matches it, or it was
//	   empty and is now filled in
//	1  the Containerfile lacks an ARG or holds a bad value, RARLAB could
//	   not be read or serves another file, or, with -check, the checksum
//	   is empty
//	2  the command line is wrong
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	name = "divbast-pins"
	// containerfile is the file the pins are in, by its path under -C.
	containerfile = "Containerfile"
)

// unrarVersion is the counter in a tarball's name. unrarSum is a sha256, or
// nothing: Renovate's update empties it, for this command to fill in.
var (
	unrarVersion = regexp.MustCompile(`^\d+(\.\d+)*$`)
	unrarSum     = regexp.MustCompile(`^([0-9a-f]{64})?$`)
)

// sources are where run reads upstream from.
type sources struct {
	// rarlab is RARLAB's site, https://www.rarlab.com.
	rarlab string
	client *http.Client
	// delays are the waits between tries: defaultDelays when nil.
	delays []time.Duration
}

func defaultSources() sources {
	return sources{rarlab: "https://www.rarlab.com", client: &http.Client{}}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], defaultSources(), os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is the command, reading RARLAB from src.
func run(ctx context.Context, args []string, src sources, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "write nothing, and exit 1 if UNRAR_SHA256 is empty")
	dir := flags.String("C", ".", "the repository's root `DIR`")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		complain(stderr, "unexpected argument %q", flags.Arg(0))
		flags.Usage()
		return 2
	}
	root, err := os.OpenRoot(*dir)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	defer func() { _ = root.Close() }() // the one write is checked where it is made
	cf, err := root.ReadFile(containerfile)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	version, err := arg(cf, "UNRAR_VERSION", unrarVersion)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	pinned, err := arg(cf, "UNRAR_SHA256", unrarSum)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	if *check && pinned == "" {
		complain(stderr, "UNRAR_SHA256 is empty: run go run ./cmd/%s, and commit what it writes", name)
		return 1
	}
	sum, err := unrarSHA256(ctx, src.client, src.rarlab, version, src.delays)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	switch pinned {
	case sum:
		return 0
	case "":
	default:
		complain(stderr, "RARLAB now serves a unrarsrc-%s.tar.gz whose sha256 is %s, not the %s UNRAR_SHA256 pins: "+
			"RARLAB has changed the file under the same name. Compare it by hand with the .orig tarball of Debian's "+
			"unrar-nonfree source package before changing the pin. If you moved UNRAR_VERSION, empty UNRAR_SHA256 and run again",
			version, sum, pinned)
		return 1
	}
	filled := regexp.MustCompile(`(?m)^ARG UNRAR_SHA256=[ \t]*$`).ReplaceAllLiteral(cf, []byte("ARG UNRAR_SHA256="+sum))
	if err = root.WriteFile(containerfile, filled, 0o644); err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	if _, err = fmt.Fprintf(stdout, "wrote %s\n", containerfile); err != nil {
		complain(stderr, "write what was written: %v", err)
		return 1
	}
	return 0
}

// arg returns the value of the one ARG name=value line of cf, which must
// match ok.
func arg(cf []byte, argName string, ok *regexp.Regexp) (string, error) {
	m := regexp.MustCompile(`(?m)^ARG `+regexp.QuoteMeta(argName)+`=(.*)$`).FindAllSubmatch(cf, -1)
	if len(m) != 1 {
		return "", fmt.Errorf("the Containerfile must hold one ARG %s=<value> line, not %d", argName, len(m))
	}
	value := strings.TrimSpace(string(m[0][1]))
	if !ok.MatchString(value) {
		return "", fmt.Errorf("the Containerfile's %s is %q, which does not match %s", argName, value, ok)
	}
	return value, nil
}

// unrarSHA256 fetches unrarsrc-<version>.tar.gz from RARLAB, at base,
// https://www.rarlab.com, and returns its sha256. RARLAB publishes no
// checksum, so this is the checksum of what it serves now, which the
// build then holds the tarball to.
func unrarSHA256(ctx context.Context, client *http.Client, base, version string, delays []time.Duration) (string, error) {
	body, err := get(ctx, client, base+"/rar/unrarsrc-"+version+".tar.gz", delays)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}

// complain writes one line to stderr, after the command's name.
func complain(stderr io.Writer, format string, args ...any) {
	// A failed write to stderr leaves nowhere better to report it.
	_, _ = fmt.Fprintln(stderr, name+":", fmt.Sprintf(format, args...))
}
