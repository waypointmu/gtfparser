package gtfparser

import (
	"runtime/debug"
	"strings"
)

// libraryVersion is this library's own version, the fallback when the host
// gives no application identity and Go recorded no module version. Keep it at
// the release being prepared.
const libraryVersion = "0.2.2"

// TFVersion is the TinyFugue release the language is compatible with: what
// %TFVERSION holds and /ver returns, so scripts written for tf can test it.
// It says nothing about the application.
const TFVersion = "5.0 beta 8"

// modulePath is this module's import path.
const modulePath = "github.com/waypointmu/gtfparser"

// Version returns the library's own version: the module version the host
// program was built with when Go recorded one, else the number declared here.
func Version() string {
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
	return libraryVersion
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
	Name    string // the application, "WaypointMU"
	Version string // its release, "0.4.5-beta.3"
	Variant string // optional, "desktop", "web", "headless"
	Source  string // optional build detail, "main:758bb3d"
	Engine  string // optional: the host's engine, "engine v0.4.6", ahead of the library on /version's last line
}

// WithIdentity tells the interpreter which application it runs in.
func WithIdentity(id Identity) Option { return func(in *Interp) { in.ident = id } }

// SetIdentity sets the application identity and refreshes %version,
// %app_name and %app_version. With no Version, %app_version is the library's.
func (in *Interp) SetIdentity(id Identity) {
	in.ident = id
	in.globals["version"] = Str(in.identityLine())
	in.globals["app_name"] = Str(id.Name)
	if id.Version != "" {
		in.globals["app_version"] = Str(id.Version)
	} else {
		in.globals["app_version"] = Str(Version())
	}
}

// identityLine is the first line /version prints, and the value of %version:
// "WaypointMU 0.4.5-beta.3 (desktop)", or "gtfparser v0.2.1" with no host identity.
func (in *Interp) identityLine() string {
	id := in.ident
	if id.Name == "" && id.Version == "" {
		return "gtfparser v" + Version()
	}
	s := id.Name
	if id.Version != "" {
		if s != "" {
			s += " "
		}
		s += id.Version
	}
	if id.Variant != "" {
		s += " (" + id.Variant + ")"
	}
	if id.Source != "" {
		s += " [" + id.Source + "]"
	}
	return s
}

// engineLine is the last line of /version: the engine and library versions
// and the script compatibility level.
func (in *Interp) engineLine() string {
	var parts []string
	if in.ident.Engine != "" {
		parts = append(parts, in.ident.Engine)
	}
	parts = append(parts, "gtfparser v"+Version(), "TinyFugue "+TFVersion+" script compatibility")
	return strings.Join(parts, ", ")
}
