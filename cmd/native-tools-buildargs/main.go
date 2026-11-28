// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Command native-tools-buildargs reads variants/<variant>.env and prints
// what one variant's carrier is built with, refusing a file that breaks a
// rule of internal/variant, such as one that sets one of the
// Containerfile's pins or an ARG no stage declares. Every
// build passes what it prints, and the workflows' matrices list what it
// lists.
//
// Usage:
//
//	native-tools-buildargs [-dir variants] [-containerfile Containerfile] VARIANT
//	native-tools-buildargs [-dir variants] [-containerfile Containerfile] -target VARIANT
//	native-tools-buildargs [-dir variants] [-containerfile Containerfile] -matrix
//
// With a VARIANT alone it prints the build arguments, one KEY=value per
// line. A value may hold spaces but never a newline, since the file it
// comes from is read line by line, so each line is one whole build
// argument: read each into one --build-arg, as `just build-variant` does.
//
// -target prints the Containerfile stage that builds the variant's
// carrier, for --target.
//
// -matrix lists every variant, as two lines a workflow step appends to
// GITHUB_OUTPUT: variants=, a JSON array of the names, for the build
// matrix, and publish=, a JSON array of {variant, package, tag}, for the
// publish and slots matrices. A variants directory that does not exist
// lists none.
//
// Exit codes:
//
//	0  printed
//	1  the variant is no variant's name, or a file is missing, unreadable
//	   or breaks a rule, or the Containerfile cannot be read; stderr names
//	   the file, the line and the key of each fault
//	2  the command line is wrong
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/divbast/native-tools/internal/variant"
)

const name = "native-tools-buildargs"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// entry is one variant as the publish and slots matrices name it.
type entry struct {
	Variant string `json:"variant"`
	Package string `json:"package"`
	Tag     string `json:"tag"`
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		complain(stderr, "usage:\n"+
			"  %[1]s [-dir variants] [-containerfile Containerfile] [-target] VARIANT\n"+
			"  %[1]s [-dir variants] [-containerfile Containerfile] -matrix", name)
		flags.PrintDefaults()
	}
	dir := flags.String("dir", "variants", "the `directory` holding each variant's .env file")
	containerfile := flags.String("containerfile", "Containerfile", "the `Containerfile` whose ARGs a variant may set, all but its pins")
	target := flags.Bool("target", false, "print the stage that builds the variant's carrier")
	matrix := flags.Bool("matrix", false, "list every variant for the workflows' matrices")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if (*matrix && (flags.NArg() != 0 || *target)) || (!*matrix && flags.NArg() != 1) {
		flags.Usage()
		return 2
	}

	data, err := os.ReadFile(*containerfile)
	if err != nil {
		complain(stderr, "read the Containerfile: %v", err)
		return 1
	}
	in, err := variant.ReadContainerfile(data)
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}

	var out string
	if *matrix {
		out, err = printMatrix(*dir, in)
	} else {
		out, err = printVariant(*dir, flags.Arg(0), in, *target)
	}
	if err != nil {
		complain(stderr, "%v", err)
		return 1
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		complain(stderr, "write: %v", err)
		return 1
	}
	return 0
}

func printVariant(dir, which string, in variant.Inputs, target bool) (out string, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open the variants directory: %w", err)
	}
	defer func() {
		if cerr := root.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close the variants directory: %w", cerr)
		}
	}()
	v, err := variant.Load(root, which, in)
	if err != nil {
		return "", err
	}
	if target {
		return v.Target + "\n", nil
	}
	return strings.Join(v.BuildArgs(), "\n") + "\n", nil
}

func printMatrix(dir string, in variant.Inputs) (string, error) {
	variants, err := variant.List(dir, in)
	if err != nil {
		return "", err
	}
	names := []string{}
	entries := []entry{}
	for _, v := range variants {
		names = append(names, v.Name)
		entries = append(entries, entry{Variant: v.Name, Package: v.Package, Tag: v.Tag})
	}
	n, err := json.Marshal(names)
	if err != nil {
		return "", err
	}
	e, err := json.Marshal(entries)
	if err != nil {
		return "", err
	}
	return "variants=" + string(n) + "\npublish=" + string(e) + "\n", nil
}

// complain writes to stderr after the command's name, one line per line of
// the message.
func complain(stderr io.Writer, format string, args ...any) {
	for line := range strings.Lines(fmt.Sprintf(format, args...)) {
		// A failed write to stderr leaves nowhere better to report it.
		_, _ = fmt.Fprintln(stderr, name+":", strings.TrimSuffix(line, "\n"))
	}
}
