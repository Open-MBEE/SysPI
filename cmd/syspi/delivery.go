// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"io"

	"github.com/Open-MBEE/SysPI/internal/install"
)

func cmdDelivery(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("delivery", stderr, "-o delivery.zip [-index index.json] <project-directory>")
	out := fs.String("o", "", "output ZIP path")
	index := fs.String("index", "", "JSON map of model names and short names to archive paths")
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 || *out == "" {
		fs.Usage()
		return errUsage
	}
	dir := fs.Arg(0)
	if err := install.Delivery(dir, *out, *index, createdFor(ctx, dir)); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "wrote", *out)
	return nil
}
