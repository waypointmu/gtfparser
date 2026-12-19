package gtfparser

import "sort"

// specialvars_info.go: read access to the special variable table for a client that wants to treat the
// variables as typed. (The table itself is generated: specialvars.go.)

// SpecialVarInfo describes a special variable: its kind ("str", "int", "pos", "time" or "enum") and,
// for an enum, the values it accepts in order. ok is false for a name that is not a special variable.
func SpecialVarInfo(name string) (kind string, enum []string, ok bool) {
	sp, ok := specialVars[name]
	if !ok {
		return "", nil, false
	}
	return sp.kind, append([]string(nil), sp.enum...), true
}

// SpecialVarNames lists the special variables, sorted.
func SpecialVarNames() []string {
	names := make([]string, 0, len(specialVars))
	for n := range specialVars {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// IsEnvVar reports whether name was imported from the process environment when the interpreter started
// (it may have been changed since). Such variables can hold tokens and paths, so a client that shows
// variables to scripts or packages should treat them as private.
func (in *Interp) IsEnvVar(name string) bool { return in.envNames[name] }
