package pool

import "os"

// removalDirectoryBlocked reports nothing on Windows: the read-only attribute
// Go maps onto directory permission bits does not stop deleting a directory's
// entries, and ownership does not decide it (ACLs do), so a check here would
// block slots that remove cleanly. The walk still fails closed on a directory
// it cannot inspect.
func removalDirectoryBlocked(os.FileInfo) string {
	return ""
}

// removalParentAccess reports nothing on Windows, for the same reason as
// removalDirectoryBlocked.
func removalParentAccess(string) error {
	return nil
}
