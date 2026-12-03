package agent

import "context"

// SetBeforeFinishWrite installs a test hook that runs after a run decided its
// end and before the terminal status is written (nil removes it).
func SetBeforeFinishWrite(f func(context.Context)) { beforeFinishWrite = f }
