package simlog

import "github.com/galax-io/parsec/gatling"

// Support is what this module does with one Gatling log format.
type Support struct {
	// Format is the format described.
	Format gatling.Format
	// Readable is always true.
	//
	// Deprecated: there is nothing to check. Every entry [Supported] returns
	// describes a format this module reads.
	Readable bool
	// Oldest and Newest bound the versions accepted without a warning.
	Oldest, Newest gatling.Version
}

// Supported returns one entry per Gatling log format this module knows about,
// in a fixed order, so a consumer can report what parsec reads without naming a
// format or a version of its own — a hard-coded range goes stale the first time
// this module widens one, and nobody notices until a user is told their
// supported log is unsupported.
//
// It is read from the same table dispatch uses, so a format cannot become
// readable in one and not the other. The ranges are the codecs' own, bound to
// the golden corpus; a caller cannot widen one, and the slice is freshly built
// so mutating it changes nothing.
func Supported() []Support {
	out := make([]Support, 0, len(codecs))

	for _, c := range codecs {
		oldest, newest := c.versions()
		out = append(out, Support{Format: c.format, Readable: true, Oldest: oldest, Newest: newest})
	}

	return out
}
