package netbird

import installer "NanoKVM-Server/service/addons/install"

// The NetBird package the add-on installs, pinned by version and SHA-256.
// NetBird publishes no riscv64 build of its own, so the pin is Alpine's
// package of it: netbird 0.81.5-r0 from v3.24 community, built from aports
// commit d81b582d9abe62dba2e38c223526555b94847573. It is not in the image:
// the owner installs it from the web UI, and the server downloads the
// package to /data, checks it against the pin, has apk check Alpine's
// signature while it takes usr/bin/netbird out of it, and packs the binary
// into the add-on's image (service/addons/install). The NetBird client is
// BSD-3-Clause. A new release is a new pin here, its sum computed from a
// download whose signature apk verify accepted.
//
// The binary has no pinned sum of its own: the package's sum and Alpine's
// signature over its contents already cover it.
//
// Alpine keeps one build of a package in a branch: when v3.24 takes a newer
// one, this file leaves the mirror. The install then follows the branch's
// signed index to the build that replaced it, no older than the pin
// (follow.go), and a new pin is only needed to move to a build the board has
// been tested with.

// Version is the pinned NetBird release, as `netbird version` reports it.
const Version = "0.81.5"

// pinRelease is the pinned package's Alpine version, the oldest the install
// accepts from the branch's index.
const pinRelease = Version + "-r0"

// packageFile is the name the package is saved under in the workspace.
const packageFile = "netbird-" + pinRelease + ".apk"

// release is a variable only so the tests can serve their own file; nothing
// else changes it. The package is 15,345,261 bytes and the binary about 44 MB.
var release = installer.Manifest{
	Name:    "netbird",
	Title:   "NetBird",
	Version: Version,
	Licence: "BSD-3-Clause",
	Source:  "https://gitlab.alpinelinux.org/alpine/aports/-/tree/d81b582d9abe62dba2e38c223526555b94847573/community/netbird",
	Artifact: installer.Artifact{
		URL:      "https://dl-cdn.alpinelinux.org/alpine/v3.24/community/riscv64/" + packageFile,
		SHA256:   "c0a18109fa4f0d54b7dc0220dd1bce2400ea23b68ed66f02183b800e192000ce",
		Size:     15345261,
		Unpacked: 48 << 20,
		Max:      32 << 20,
		Format:   installer.FormatApk,
		Members: []installer.Member{
			{Path: "usr/bin/netbird", Name: "netbird", Mode: 0o755},
		},
	},
}
