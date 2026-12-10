package shim

import "golang.org/x/sys/unix"

// exchange swaps two paths in one step (renamex_np with RENAME_SWAP), on file systems that
// support it, as APFS and HFS+ do.
func exchange(a, b string) error { return unix.RenamexNp(a, b, unix.RENAME_SWAP) }
