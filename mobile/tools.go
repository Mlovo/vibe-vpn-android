//go:build tools

// Keeps libbox in this module's graph: scripts/build-aar.sh binds it together with this
// package in one gomobile call, so both share one Go runtime.
package mobile

import _ "github.com/sagernet/sing-box/experimental/libbox"
