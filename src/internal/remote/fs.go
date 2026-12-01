package remote

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Directory listings and stats are cached for a short time, as the file panels ask for
// them very often, and every request costs a network round trip.
var cacheTTL = 2 * time.Second //nolint:gochecknoglobals // shared app state

// SetCacheTTL sets how long a cached listing is considered fresh.
func SetCacheTTL(d time.Duration) {
	cacheMu.Lock()
	cacheTTL = d
	cacheMu.Unlock()
}

// notifyDelay coalesces the change notifications of many background loads
const notifyDelay = 50 * time.Millisecond

// ErrLoading is returned by the *Cached functions when the data is being fetched in the background.
// The notifier is called when it arrives.
var ErrLoading = errors.New("loading")

// UpdatedMsg is sent to the UI when background loading brought new data
type UpdatedMsg struct{}

type cacheEntry struct {
	at      time.Time
	entries []os.DirEntry
	info    os.FileInfo
	err     error
}

var (
	cacheMu       sync.Mutex                //nolint:gochecknoglobals // shared app state
	cache         = map[string]cacheEntry{} //nolint:gochecknoglobals // shared app state
	inflight      = map[string]bool{}       //nolint:gochecknoglobals // shared app state
	generation    int                       //nolint:gochecknoglobals // shared app state
	notifier      func()                    //nolint:gochecknoglobals // shared app state
	notifyPending atomic.Bool               //nolint:gochecknoglobals // shared app state
)

// SetNotifier sets the function called (from another goroutine) when background loads change something
func SetNotifier(fn func()) {
	cacheMu.Lock()
	notifier = fn
	cacheMu.Unlock()
}

func notify() {
	cacheMu.Lock()
	fn := notifier
	cacheMu.Unlock()
	if fn == nil || notifyPending.Swap(true) {
		return
	}
	time.AfterFunc(notifyDelay, func() {
		notifyPending.Store(false)
		fn()
	})
}

// sameEntry compares the data. Data that cannot be compared is considered changed.
func sameEntry(a, b cacheEntry) (same bool) { //nolint:nonamedreturns // set by recover
	defer func() {
		if recover() != nil {
			same = false
		}
	}()

	if (a.err == nil) != (b.err == nil) || (a.info == nil) != (b.info == nil) {
		return false
	}
	if a.info != nil && (a.info.Size() != b.info.Size() || !a.info.ModTime().Equal(b.info.ModTime()) ||
		a.info.Mode() != b.info.Mode()) {
		return false
	}
	return slices.EqualFunc(a.entries, b.entries, func(x, y os.DirEntry) bool {
		xi, xe := x.Info()
		yi, ye := y.Info()
		if xe != nil || ye != nil {
			return x.Name() == y.Name()
		}
		return xi.Name() == yi.Name() && xi.Size() == yi.Size() && xi.Mode() == yi.Mode() &&
			xi.ModTime().Equal(yi.ModTime())
	})
}

// cached loads the data, waiting for the network if it is not fresh
func cached(key string, load func() cacheEntry) cacheEntry {
	cacheMu.Lock()
	e, ok := cache[key]
	cacheMu.Unlock()
	if ok && time.Since(e.at) < cacheTTL {
		return e
	}
	e = loadSafely(load)
	e.at = time.Now()
	cacheMu.Lock()
	cache[key] = e
	cacheMu.Unlock()
	return e
}

// peek never waits for the network. Stale data is returned while it is refreshed in the background,
// and ErrLoading if there is nothing yet.
func peek(key string, load func() cacheEntry) cacheEntry {
	cacheMu.Lock()
	e, ok := cache[key]
	if ok && time.Since(e.at) < cacheTTL {
		cacheMu.Unlock()
		return e
	}
	if !inflight[key] {
		inflight[key] = true
		gen := generation
		go func() {
			ne := loadSafely(load)
			ne.at = time.Now()
			cacheMu.Lock()
			if gen != generation {
				// The cache was wiped while loading
				cacheMu.Unlock()
				return
			}
			old, had := cache[key]
			cache[key] = ne
			delete(inflight, key)
			cacheMu.Unlock()
			if !had || !sameEntry(old, ne) {
				notify()
			}
		}()
	}
	cacheMu.Unlock()
	if ok {
		return e
	}
	return cacheEntry{err: ErrLoading}
}

// loadSafely turns a panic of a client library into an error, as nothing waits for this goroutine
func loadSafely(load func() cacheEntry) (e cacheEntry) { //nolint:nonamedreturns // set by recover
	defer func() {
		if r := recover(); r != nil {
			e = cacheEntry{err: fmt.Errorf("remote client failure: %v", r)}
		}
	}()
	return load()
}

// Invalidate marks all cached data as stale. It is still shown until the fresh data arrives.
func Invalidate() { invalidate() }

// ClearCache forgets all cached data and drops the results of loads that are in progress
func ClearCache() {
	cacheMu.Lock()
	generation++
	cache = map[string]cacheEntry{}
	inflight = map[string]bool{}
	cacheMu.Unlock()
}

// CacheTTL returns how long cached data is considered fresh
func CacheTTL() time.Duration {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cacheTTL
}

// AnyLoading reports whether something is being loaded in the background
func AnyLoading() bool {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return len(inflight) > 0
}

// DirStatus tells whether the directory is being (re)loaded, and whether the data shown for it
// comes from the cache (it is older than the cache time, or a reload is in progress)
func DirStatus(p string) (loading bool, cached bool) { //nolint:nonamedreturns // documents results
	cacheMu.Lock()
	defer cacheMu.Unlock()
	key := "D:" + p
	e, ok := cache[key]
	loading = inflight[key]
	return loading, ok && e.err == nil && (loading || time.Since(e.at) >= cacheTTL)
}

// DirKnown reports whether a listing of the directory (or its error) is available
func DirKnown(p string) bool {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	_, ok := cache["D:"+p]
	return ok
}

// DirErr returns the error of the last load of the directory, if the directory is known
func DirErr(p string) error {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cache["D:"+p].err
}

func invalidate() {
	cacheMu.Lock()
	for k, e := range cache {
		e.at = time.Time{}
		cache[k] = e
	}
	cacheMu.Unlock()
}

func resolve(p string) (Host, string, error) {
	h, rel, ok := Split(p)
	if !ok {
		return Host{}, "", fmt.Errorf("%s is not a remote location", p)
	}
	return h, rel, nil
}

// ReadDir lists the remote directory
func ReadDir(p string) ([]os.DirEntry, error) {
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	e := cached("D:"+p, func() cacheEntry { return loadDir(h, rel) })
	// Callers modify the slice, so they must not get the cached one
	return slices.Clone(e.entries), e.err
}

// ReadDirCached is like ReadDir, but never waits for the network. See ErrLoading.
func ReadDirCached(p string) ([]os.DirEntry, error) {
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	e := peek("D:"+p, func() cacheEntry { return loadDir(h, rel) })
	return slices.Clone(e.entries), e.err
}

func loadDir(h Host, rel string) cacheEntry {
	c, err := client(h)
	if err != nil {
		return cacheEntry{err: err}
	}
	infos, err := c.ReadDir(rel)
	if err != nil {
		return cacheEntry{err: wrapErr(h, err)}
	}
	entries := make([]os.DirEntry, len(infos))
	for i, info := range infos {
		entries[i] = fs.FileInfoToDirEntry(info)
	}
	return cacheEntry{entries: entries}
}

// IsWebDAVPath tells whether the path is on a WebDAV server
func IsWebDAVPath(p string) bool {
	h, _, ok := Split(p)
	return ok && h.IsWebDAV()
}

// ReadRange reads up to n bytes at the offset off of a file on a WebDAV server, with a partial request
func ReadRange(p string, off, n int64) ([]byte, error) {
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	c, err := client(h)
	if err != nil {
		return nil, err
	}
	b, ok := c.(*davBackend)
	if !ok {
		return nil, errors.New("partial reads need a WebDAV server")
	}
	data, err := b.ReadRange(rel, off, n)
	if err != nil {
		return nil, wrapErr(h, err)
	}
	return data, nil
}

// Stat returns info about the remote path, following symlinks
func Stat(p string) (os.FileInfo, error) {
	return stat(p, false)
}

// Lstat returns info about the remote path, without following symlinks
func Lstat(p string) (os.FileInfo, error) {
	return stat(p, true)
}

func stat(p string, nofollow bool) (os.FileInfo, error) {
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	key := "S:"
	if nofollow {
		key = "L:"
	}
	e := cached(key+p, func() cacheEntry { return loadStat(h, rel, nofollow) })
	return e.info, e.err
}

// StatCached is like Stat, but never waits for the network. See ErrLoading.
func StatCached(p string) (os.FileInfo, error) { return statCached(p, false) }

// LstatCached is like Lstat, but never waits for the network. See ErrLoading.
func LstatCached(p string) (os.FileInfo, error) { return statCached(p, true) }

func statCached(p string, nofollow bool) (os.FileInfo, error) {
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	key := "S:"
	if nofollow {
		key = "L:"
	}
	e := peek(key+p, func() cacheEntry { return loadStat(h, rel, nofollow) })
	return e.info, e.err
}

func loadStat(h Host, rel string, nofollow bool) cacheEntry {
	c, err := client(h)
	if err != nil {
		return cacheEntry{err: err}
	}
	var info os.FileInfo
	if nofollow {
		info, err = c.Lstat(rel)
	} else {
		info, err = c.Stat(rel)
	}
	if err != nil {
		// Some clients return a nil pointer wrapped in a non-nil interface
		return cacheEntry{err: wrapErr(h, err)}
	}
	return cacheEntry{info: info}
}

// Exists tells whether something exists at the remote path
func Exists(p string) bool {
	_, err := Lstat(p)
	return err == nil
}

// Home returns the encoded location of the home directory of the account
func Home(h Host) (string, error) {
	c, err := client(h)
	if err != nil {
		return "", err
	}
	if h.IsWebDAV() || h.IsDocker() {
		return h.Path("/"), nil
	}
	home, err := c.RealPath(".")
	if err != nil {
		return "", wrapErr(h, err)
	}
	return h.Path(home), nil
}

// MkdirAll creates the remote directory and its parents
func MkdirAll(p string) error {
	h, rel, err := resolve(p)
	if err != nil {
		return err
	}
	c, err := client(h)
	if err != nil {
		return err
	}
	defer invalidate()
	return wrapErr(h, c.MkdirAll(rel))
}

// CreateFile creates an empty remote file
func CreateFile(p string) error {
	h, rel, err := resolve(p)
	if err != nil {
		return err
	}
	c, err := client(h)
	if err != nil {
		return err
	}
	defer invalidate()
	return wrapErr(h, c.CreateEmpty(rel))
}

// RemoveAll deletes the remote path and everything inside it
func RemoveAll(p string) error {
	h, rel, err := resolve(p)
	if err != nil {
		return err
	}
	if path.Clean(rel) == "/" {
		return fmt.Errorf("refusing to delete the root of %s", h)
	}
	c, err := client(h)
	if err != nil {
		return err
	}
	defer invalidate()
	return wrapErr(h, c.RemoveAll(rel))
}

// Rename renames a remote path. Both paths must be on the same host.
func Rename(oldPath, newPath string) error {
	h, oldRel, err := resolve(oldPath)
	if err != nil {
		return err
	}
	h2, newRel, err := resolve(newPath)
	if err != nil {
		return err
	}
	if h != h2 {
		return fmt.Errorf("cannot rename between %s and %s", h, h2)
	}
	c, err := client(h)
	if err != nil {
		return err
	}
	defer invalidate()
	return wrapErr(h, c.Rename(oldRel, newRel))
}

// Known tells whether the path may exist. Unlike Exists it never waits for the network,
// and answers true while the data is still loading.
func Known(p string) bool {
	_, err := LstatCached(p)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}
