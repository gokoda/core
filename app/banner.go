package app

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

// WithBanner prints the Gokoda banner, with the service name and version,
// to w when Run starts; color adds ANSI colors. gokoda.Service turns it on
// when logs are in the pretty format.
func WithBanner(w io.Writer, color bool) Option {
	return func(a *App) { a.banner, a.bannerColor = w, color }
}

const logo = `   ____       _             _
  / ___| ___ | | _____   __| | __ _
 | |  _ / _ \| |/ / _ \ / _` + "`" + ` |/ _` + "`" + ` |
 | |_| | (_) |   < (_) | (_| | (_| |
  \____|\___/|_|\_\___/ \__,_|\__,_|`

// printBanner writes the logo, then the service, version, Go version and
// process ID.
func (a *App) printBanner() {
	paint := func(code, s string) string {
		if !a.bannerColor {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	var b strings.Builder
	b.WriteByte('\n')
	// A gradient from green to cyan, top to bottom.
	shades := []string{"32", "32", "36", "36", "1;36"}
	for i, line := range strings.Split(logo, "\n") {
		b.WriteString(paint(shades[i], line) + "\n")
	}
	b.WriteString(paint("2", "  Go + okada: quick, light, through any traffic") + "\n\n")
	dot := paint("2", " · ")
	fmt.Fprintf(&b, "  %s%s%s%s%s%spid %d\n\n",
		paint("1", a.name), dot, paint("33", a.version), dot, runtime.Version(), dot, os.Getpid())
	_, _ = io.WriteString(a.banner, b.String())
}
