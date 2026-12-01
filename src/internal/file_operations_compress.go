package internal

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func validateCompressOperation(sources []string) (int, error) {
	totalFiles := 0
	for _, src := range sources {
		stat, err := os.Stat(src)
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("source path does not exist: %s", src)
		}
		if err != nil {
			return 0, fmt.Errorf("cannot access source path %s: %w", src, err)
		}
		if !stat.IsDir() {
			if err = checkFileReadable(src); err != nil {
				slog.Error("the file is not readable", "error", err)
				return 0, fmt.Errorf("the file is not readable: %s", err.Error())
			}
		}
		count, err := countReadableFiles(src)
		if err != nil {
			slog.Error("Error while zip file count files ", "error", err)
			return 0, fmt.Errorf("error while counting files for %s: %s", src, err.Error())
		}
		totalFiles += count
	}
	return totalFiles, nil
}

// zipSources creates a zip file with the default options. If topDir is not empty, the sources are put in
// a directory of that name.
func zipSources(sources []string, totalFiles int, target, topDir string, processBar *processbar.Model) error {
	return createArchive(sources, totalFiles, target, topDir, defaultCompressOptions(formatZip), processBar)
}

// createArchive creates the archive in the format given in the options
func createArchive(sources []string, totalFiles int, target, topDir string, opts compressOptions,
	processBar *processbar.Model) error {
	p, err := processBar.SendAddProcessMsgWithDetails(filepath.Base(target), processbar.OpCompress,
		totalFiles, sources, target, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process : %w", err)
	}
	if _, err = os.Stat(target); err == nil {
		p.ErrorMsg = "File already exists"
		p.State = processbar.Cancelled
		p.DoneTime = time.Now()
		if pSendErr := processBar.SendUpdateProcessMsg(p, true); pSendErr != nil {
			slog.Error("Error sending process update", "error", pSendErr)
		}
		return errors.New("file already exists")
	}

	err = writeArchive(sources, target, topDir, opts, processBar, &p)
	if err != nil {
		p.State = processbar.Failed
		p.ErrorMsg = err.Error()
		if errors.Is(err, processbar.ErrCancelled) {
			p.State = processbar.Cancelled
		}
		if rmErr := os.Remove(target); rmErr != nil && !os.IsNotExist(rmErr) {
			slog.Error("Cannot remove the incomplete archive", "error", rmErr)
		}
	} else {
		p.State = processbar.Successful
		p.Done = totalFiles
	}
	p.DoneTime = time.Now()
	if pSendErr := processBar.SendUpdateProcessMsg(p, true); pSendErr != nil {
		slog.Error("Error sending process update", "error", pSendErr)
	}
	return err
}
