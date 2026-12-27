package ventoy

// The Ventoy release the disk is built from, pinned by version and SHA-256.
// It is not in the image: the owner installs it from the web UI, and the
// server downloads the archive to /data, takes the three files the disk
// needs out of it, and removes it. Ventoy is GPLv3. A new release is a new
// pin here, with its layout checked by hand against Ventoy2Disk.sh.

// pinnedFile is a file downloaded as it is published.
type pinnedFile struct {
	URL    string
	SHA256 string
	// Max bounds the download. The archive is 20,287,824 bytes.
	Max int64
}

// releaseMember is a file taken out of the archive. An xz member is
// decompressed, and Sum is the sum of what it decompresses to.
type releaseMember struct {
	Member string // its path inside the archive
	Name   string // the name it is saved under
	XZ     bool
	SHA256 string
}

// Version is the pinned Ventoy release.
const Version = "1.1.19"

// The pins are variables only so the tests can serve their own files;
// nothing else changes them.
var releaseArchive = pinnedFile{
	URL:    "https://github.com/ventoy/Ventoy/releases/download/v1.1.19/ventoy-1.1.19-linux.tar.gz",
	SHA256: "7eaa775fc5ecaef75ee81b5f0e98c976560db8e1d4032190ea8d70144da1e4a9",
	Max:    64 << 20,
}

// The saved names avoid .img and .iso: the directory is under the image
// directory, and the image list would show them.
const (
	bootName = "boot.bin"
	coreName = "core.bin"
	efiName  = "vtoyefi.bin"
)

var releaseMembers = []releaseMember{
	{
		// The MBR's boot code. VentoyWorker.sh copies its first 446 bytes.
		Member: "./ventoy-1.1.19/boot/boot.img",
		Name:   bootName,
		SHA256: "b57001cea0d773ecafbb81c6f96d1ff81b5c93da3eb10f1b28f52195a382da2d",
	},
	{
		// GRUB's core image, 2047 sectors, for sectors 1 to 2047.
		Member: "./ventoy-1.1.19/boot/core.img.xz",
		Name:   coreName,
		XZ:     true,
		SHA256: "6859cac8791ddddf96baa60b914efa2ef1a5b2d51c4ce91dc190eff5ffbccd23",
	},
	{
		// The VTOYEFI partition, 32 MB.
		Member: "./ventoy-1.1.19/ventoy/ventoy.disk.img.xz",
		Name:   efiName,
		XZ:     true,
		SHA256: "3fa7895d8128cd9965e674c8eeb01737d20e3271ee3f9888e2715840139b6d4f",
	},
}

// memberMax bounds each member as it is decompressed. The largest is
// VTOYEFI, 33,554,432 bytes.
const memberMax = 64 << 20
