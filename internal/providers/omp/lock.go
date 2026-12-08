package omp

import "path/filepath"

func sessionLockPath(jsonlPath string) string {
	return filepath.Join(filepath.Dir(jsonlPath), "."+filepath.Base(jsonlPath)+".lock.os")
}
