package sandbox

const probeBinary = "true"

type Namespace struct{ inode uint64 }

type UnavailableError struct{ Err error }
