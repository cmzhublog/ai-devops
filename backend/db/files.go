package migrations

import "io/fs"

func filesSub() fs.FS {
	sub, err := fs.Sub(files, "migrations")
	if err != nil {
		panic("embedded migration directory missing")
	}
	return sub
}
