package main

import "sync"

const writeWorkers = 3

// Stop dispatching on the first failure and join outstanding requests before
// releasing the policy lock. The active list is never a write target.
func writeBatch(items []string, progress *applyProgress, write func(string) error) error {
	var mu sync.Mutex
	var workers sync.WaitGroup
	var firstErr error

	for range min(writeWorkers, len(items)) {
		workers.Go(func() {
			for {
				mu.Lock()

				if firstErr != nil || len(items) == 0 {
					mu.Unlock()
					return
				}

				item := items[0]
				items = items[1:]
				mu.Unlock()

				if err := write(item); err != nil {
					mu.Lock()

					if firstErr == nil {
						firstErr = err
					}

					mu.Unlock()
					return
				}

				progress.advance()
			}
		})
	}

	workers.Wait()
	return firstErr
}
