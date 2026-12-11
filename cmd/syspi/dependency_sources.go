// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/Open-MBEE/SysPI/internal/install"
)

func cmdDependencySources(args []string, stdout, stderr io.Writer) error {
	var c commonFlags
	fs := newFlagSet("dependency-sources", stderr, "[flags]")
	c.bind(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return errUsage
	}
	models, err := install.DependencyModels(c.dir)
	if err != nil {
		return err
	}
	type source struct {
		Path string `json:"path"`
		Text string `json:"text"`
	}
	sources := make([]source, 0, len(models))
	for _, m := range models {
		if !utf8.Valid(m.Data) {
			return fmt.Errorf("%s: dependency model is not valid UTF-8", m.Path)
		}
		sources = append(sources, source{Path: m.Path, Text: string(m.Data)})
	}
	return json.NewEncoder(stdout).Encode(sources)
}
