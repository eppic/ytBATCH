// Package assets embeds the files ytBATCH ships inside its exe.
package assets

import _ "embed"

// Cascadia Mono, unmodified static files (SIL OFL 1.1, see fonts/OFL.txt).
var (
	//go:embed fonts/CascadiaMono-Light.ttf
	CascadiaMonoLight []byte
	//go:embed fonts/CascadiaMono-Regular.ttf
	CascadiaMonoRegular []byte
	//go:embed fonts/CascadiaMono-SemiBold.ttf
	CascadiaMonoSemiBold []byte
	//go:embed fonts/CascadiaMono-Bold.ttf
	CascadiaMonoBold []byte
)

// IconPNG is the app icon, rendered from icon.svg at 256 px.
//
//go:embed icon.png
var IconPNG []byte
