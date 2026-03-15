package storage

// ArtifactPaths exposes optional extra files that belong to a backend.
// For example, journal backend stores snapshots and sidecar journals.
type ArtifactPathsProvider interface {
	ArtifactPaths(dataFile string) []string
}

// CleanupArtifacts exposes optional logic to remove backend-owned auxiliary files.
// The caller can invoke this after migration when the source artifacts should be retired.
type ArtifactCleanup interface {
	CleanupArtifacts(dataFile string) error
}
