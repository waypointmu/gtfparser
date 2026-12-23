package gtfparser

import (
	"runtime/debug"
	"strings"
)

// libraryVersion is this library's own version, the fallback when the host
// gives no application identity and Go recorded no module version. Keep it at
// the release being prepared.
const libraryVersion = "0.2.4"

// TFVersion is the TinyFugue release the language was written against.
//
// Deprecated: nothing in the library reports it any more. %TFVERSION is the
// engine's version (Identity.EngineVersion), see SetIdentity.
const TFVersion = "5.0 beta 8"

// modulePath is this module's import path.
const modulePath = "github.com/waypointmu/gtfparser"

// Version returns the library's own version: the module version the host
// program was built with when Go recorded one, else the number declared here.
func Version() string {
	if v := buildVersion(); v != "" {
		return v
	}
	return libraryVersion
}

// buildVersion is the module version Go recorded for this library, or "".
func buildVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		if bi.Main.Path == modulePath {
			if v := cleanModVersion(bi.Main.Version); v != "" {
				return v
			}
		}
		for _, d := range bi.Deps {
			if d.Path == modulePath {
				if d.Replace != nil && d.Replace.Version == "" {
					break // a local checkout: its version is the declared one
				}
				if v := cleanModVersion(d.Version); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

func cleanModVersion(v string) string {
	if v == "" || v == "(devel)" {
		return ""
	}
	return strings.TrimPrefix(v, "v")
}

// Identity names the application the interpreter runs in. The host fills it
// in from its own build; /version and %version report it, never TinyFugue's.
type Identity struct {
	Name          string // the application, "WaypointMU"
	Version       string // its release, "0.4.5-beta.3"
	Variant       string // optional, "desktop", "web", "headless"
	Source        string // optional build detail, "main:758bb3d" (in /version, not in %version)
	EngineVersion string // optional: the engine's clean release or build version ("0.4.6"); %TFVERSION
	Engine        string // optional: the host's engine, "waypointmu 0.4.6", ahead of the library on /version's last line
}

// WithIdentity tells the interpreter which application it runs in.
func WithIdentity(id Identity) Option { return func(in *Interp) { in.ident = id } }

// SetIdentity sets the application identity and refreshes %version,
// %app_name and %app_version. With no Version, %app_version is the library's.
func (in *Interp) SetIdentity(id Identity) {
	in.ident = id
	in.globals["version"] = Str(in.identityVar(false))
	in.globals["app_name"] = Str(id.Name)
	// %TFVERSION: the engine all front ends share, else the host's version, else the library's own
	switch {
	case id.EngineVersion != "":
		in.globals["TFVERSION"] = Str(id.EngineVersion)
	case id.Version != "":
		in.globals["TFVERSION"] = Str(id.Version)
	default:
		in.globals["TFVERSION"] = Str(Version())
	}
	if id.Version != "" {
		in.globals["app_version"] = Str(id.Version)
	} else {
		in.globals["app_version"] = Str(Version())
	}
}

// identityLine is the first line /version prints:
// "WaypointMU version 0.4.5-beta.3 [main:758bb3d] (desktop).", or
// "gtfparser v0.2.3" with no host identity. Parts that are empty are left out.
func (in *Interp) identityLine() string {
	id := in.ident
	if id.Name == "" && id.Version == "" {
		return "gtfparser v" + Version()
	}
	return in.identityVar(true) + "."
}

// identityVar is %version: the identity line without the build source and
// the closing period ("WaypointMU version 0.4.5-beta.3 (desktop)").
func (in *Interp) identityVar(withSource bool) string {
	id := in.ident
	if id.Name == "" && id.Version == "" {
		return "gtfparser v" + Version()
	}
	s := id.Name
	if id.Version != "" {
		if s != "" {
			s += " "
		}
		s += "version " + id.Version
	}
	if withSource && id.Source != "" {
		s += " [" + id.Source + "]"
	}
	if id.Variant != "" {
		s += " (" + id.Variant + ")"
	}
	return s
}

// engineLine is the last line of /version: the host's engine and the
// library's version, "Engine: waypointmu 0.4.6, gtfparser v0.2.3." (a build
// without a module version says "(devel)").
func (in *Interp) engineLine() string {
	lib := "gtfparser (devel)"
	if v := buildVersion(); v != "" {
		lib = "gtfparser v" + v
	}
	if in.ident.Engine != "" {
		return "Engine: " + in.ident.Engine + ", " + lib + "."
	}
	return "Engine: " + lib + "."
}
