package site

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/fsnotify/fsnotify"
)

// FilesEvent is a list of changed or added site source files, with a single
// timestamp that approximates when they were changed.
type FilesEvent struct {
	Time     time.Time // A single time is used for all the changes
	Paths    []string  // relative to site source
	Topology bool      // source tree structure changed; require complete rediscovery
}

func (e FilesEvent) String() string {
	count := len(e.Paths)
	inflect := map[bool]string{true: "", false: "s"}[count == 1]
	return fmt.Sprintf("%d file%s changed at %s", count, inflect, e.Time.Format("3:04:05PM"))
}

// WatchFiles returns a channel that receives FilesEvent on changes within the site directory.
func (s *Site) WatchFiles() (<-chan FilesEvent, error) {
	return s.WatchFilesContext(context.Background())
}

// WatchFilesContext closes its output when the context is canceled and the watcher stops.
func (s *Site) WatchFilesContext(ctx context.Context) (<-chan FilesEvent, error) {
	changes, err := s.makeFileWatcher(ctx)
	if err != nil {
		return nil, err
	}
	var (
		debounced = debounceEvents(time.Second/2, changes)
		filesets  = make(chan FilesEvent)
	)
	go func() {
		defer close(filesets)
		for change := range debounced {
			if ctx.Err() != nil {
				continue
			}
			change.Paths = s.affectsBuildFilter(change.Paths)
			if len(change.Paths) > 0 || change.Topology {
				change.Time = time.Now()
				select {
				case filesets <- change:
				case <-ctx.Done():
				}
			}
		}
	}()
	return filesets, nil
}

func (s *Site) makeFileWatcher(ctx context.Context) (<-chan FilesEvent, error) {
	if _, err := s.scanWatchInventory(); err != nil {
		return nil, err
	}
	if !s.cfg.ForcePolling {
		changes, err := s.makeEventWatcher(ctx)
		if err == nil {
			return changes, nil
		}
		if s.cfg.Verbose {
			fmt.Fprintf(os.Stderr, "Event watcher unavailable (%v), using polling watcher\n", err)
		}
	}
	return s.makePollingWatcher(ctx)
}

// makeEventWatcher registers each reachable physical directory once and
// translates events back to every logical path that names it.
func (s *Site) makeEventWatcher(ctx context.Context) (<-chan FilesEvent, error) {
	inventory, err := s.scanWatchInventory()
	if err != nil {
		return nil, err
	}
	dirs := inventory.registrations()
	if len(dirs) > 500 {
		return nil, watchLimitError(len(dirs))
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := addEventWatches(w, dirs); err != nil {
		w.Close()
		return nil, err
	}
	changes := make(chan FilesEvent, 100)
	go func() {
		defer close(changes)
		defer w.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-w.Events:
				if !ok {
					return
				}
				change, relevant := s.watchEventChange(inventory, event)
				if !relevant {
					continue
				}
				if change.Topology {
					dirs, inventory = s.refreshEventWatches(w, dirs, inventory)
				}
				select {
				case changes <- change:
				case <-ctx.Done():
					return
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				fmt.Fprintln(os.Stderr, "error:", err)
			}
		}
	}()
	return changes, nil
}

func addEventWatches(w *fsnotify.Watcher, dirs map[string]bool) error {
	for dir := range dirs {
		if err := w.Add(dir); err != nil {
			return err
		}
	}
	return nil
}

func (s *Site) watchEventChange(inventory *watchInventory, event fsnotify.Event) (FilesEvent, bool) {
	if !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) && !event.Has(fsnotify.Remove) && !event.Has(fsnotify.Rename) {
		return FilesEvent{}, false
	}
	if s.watchProtected(event.Name) {
		return FilesEvent{}, false
	}
	paths, target := inventory.event(event.Name)
	if len(paths) == 0 && !target {
		return FilesEvent{}, false
	}
	topology := target || event.Has(fsnotify.Create) || event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename)
	return FilesEvent{Paths: paths, Topology: topology}, true
}

func (s *Site) refreshEventWatches(w *fsnotify.Watcher, dirs map[string]bool, inventory *watchInventory) (map[string]bool, *watchInventory) {
	next, scanErr := s.scanWatchInventory()
	if scanErr != nil {
		fmt.Fprintf(os.Stderr, "error refreshing source watches: %v\n", scanErr)
		return dirs, inventory
	}
	nextDirs := next.registrations()
	if len(nextDirs) > 500 {
		fmt.Fprintln(os.Stderr, watchLimitError(len(nextDirs)))
		return dirs, inventory
	}
	added := make([]string, 0)
	for dir := range nextDirs {
		if !dirs[dir] {
			if addErr := w.Add(dir); addErr != nil {
				scanErr = addErr
				break
			}
			added = append(added, dir)
		}
	}
	if scanErr != nil {
		for _, dir := range added {
			_ = w.Remove(dir)
		}
		fmt.Fprintf(os.Stderr, "error refreshing source watches: %v\n", scanErr)
		return dirs, inventory
	}
	for dir := range dirs {
		if !nextDirs[dir] {
			_ = w.Remove(dir)
		}
	}
	return nextDirs, next
}

// debounceEvents preserves topology changes even when no file path survives.
func debounceEvents(interval time.Duration, input <-chan FilesEvent) <-chan FilesEvent {
	output := make(chan FilesEvent)
	go func() {
		defer close(output)
		var pending FilesEvent
		var timer <-chan time.Time
		for {
			select {
			case event, ok := <-input:
				if !ok {
					if len(pending.Paths) != 0 || pending.Topology {
						output <- pending
					}
					return
				}
				for _, path := range event.Paths {
					if path != "." {
						pending.Paths = append(pending.Paths, path)
					}
				}
				pending.Topology = pending.Topology || event.Topology
				timer = time.After(interval)
			case <-timer:
				timer = nil
				if len(pending.Paths) != 0 || pending.Topology {
					output <- pending
					pending = FilesEvent{}
				}
			}
		}
	}()
	return output
}
