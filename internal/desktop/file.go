package desktop

import "gos/internal/storage"

func writeFile(path, content string) error {
	return storage.WriteFileAtomic(path, []byte(content), 0o644)
}
