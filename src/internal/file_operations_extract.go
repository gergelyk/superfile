package internal

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"golift.io/xtractr"

	"github.com/yorukot/superfile/src/internal/archive"

	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func extractCompressFile(src, dest string, processBar *processbar.Model) error {
	p, err := processBar.SendAddProcessMsgWithDetails(filepath.Base(src), processbar.OpExtract,
		1, []string{src}, dest, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process : %w", err)
	}

	x := &xtractr.XFile{
		FilePath:  src,
		OutputDir: dest,
		FileMode:  utils.ExtractedFileMode,
		DirMode:   utils.ExtractedDirMode,
	}

	_, _, _, err = xtractr.ExtractFile(x)

	if err != nil {
		p.State = processbar.Failed
		slog.Error("Error extracting", "path", src, "error", err)
	} else {
		p.State = processbar.Successful
		p.Done = 1
	}

	p.DoneTime = time.Now()
	pSendErr := processBar.SendUpdateProcessMsg(p, true)
	if pSendErr != nil {
		slog.Error("Error sending process update", "error", pSendErr)
	}

	return err
}

// extractEncryptedFile extracts an encrypted zip or 7z, with the password that was given for it
func extractEncryptedFile(src, dest string, processBar *processbar.Model) error {
	p, err := processBar.SendAddProcessMsgWithDetails(filepath.Base(src), processbar.OpExtract,
		1, []string{src}, dest, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process : %w", err)
	}
	err = archive.ExtractAll(src, dest)
	if err != nil {
		p.State = processbar.Failed
	} else {
		p.State = processbar.Successful
		p.Done = 1
	}
	p.DoneTime = time.Now()
	if pSendErr := processBar.SendUpdateProcessMsg(p, true); pSendErr != nil {
		slog.Error("Error sending process update", "error", pSendErr)
	}
	return err
}
