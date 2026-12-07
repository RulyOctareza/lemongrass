// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"

	"github.com/faizalv/lemongrass/internal/biblioinit"
)

func cmdBiblioInit(args []string) {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "usage: lgrass biblio init")
		os.Exit(1)
	}
	created, err := biblioinit.Init(workingProject().Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(created) == 0 {
		fmt.Println("biblio/ is already set up; nothing changed.")
		return
	}
	fmt.Println("Set up biblio/:")
	for _, c := range created {
		fmt.Println("  " + c)
	}
	fmt.Println("\nContinue with the `lgrass how work` action that fits the prompt.")
}
