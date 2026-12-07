// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package flutter

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cliFlags splits arguments into positionals and --flag values. Flags in valued take the next argument; any other
// flag is a switch. It mirrors lgrass device's parser, which a plugin cannot import.
type cliFlags struct {
	positional []string
	values     map[string]string
	switches   map[string]bool
}

func parseCLIFlags(args []string, valued ...string) (cliFlags, error) {
	f := cliFlags{values: map[string]string{}, switches: map[string]bool{}}
	takesValue := map[string]bool{}
	for _, name := range valued {
		takesValue[name] = true
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") || arg == "--" {
			f.positional = append(f.positional, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if !takesValue[name] {
			f.switches[name] = true
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				return f, fmt.Errorf("--%s needs a value", name)
			}
			i++
			value = args[i]
		}
		f.values[name] = value
	}
	return f, nil
}

func (f cliFlags) duration(name string, fallback time.Duration) (time.Duration, error) {
	raw, ok := f.values[name]
	if !ok {
		return fallback, nil
	}
	if ms, err := strconv.Atoi(raw); err == nil {
		return time.Duration(ms) * time.Millisecond, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("--%s %q is not a duration such as 5s or 300ms", name, raw)
	}
	return d, nil
}
