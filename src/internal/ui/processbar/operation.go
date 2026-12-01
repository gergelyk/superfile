package processbar

import "github.com/yorukot/superfile/src/config/icon"

type OperationType int

const (
	OpCopy OperationType = iota
	OpCut
	OpDelete
	OpCompress
	OpExtract
	OpCreate
)

// GetIcon returns the appropriate icon for the operation type
func (op OperationType) GetIcon() string {
	switch op {
	case OpCopy:
		return icon.Copy
	case OpCut:
		return icon.Cut
	case OpDelete:
		return icon.Delete
	case OpCompress:
		return icon.CompressFile
	case OpExtract:
		return icon.ExtractFile
	case OpCreate:
		return icon.NewFile
	default:
		return icon.InOperation
	}
}

// Cancellable tells if a running operation can be stopped by the user
func (op OperationType) Cancellable() bool {
	return op != OpExtract
}

// GetName returns the short name of the operation
func (op OperationType) GetName() string {
	switch op {
	case OpCopy:
		return "Copy"
	case OpCut:
		return "Move"
	case OpDelete:
		return "Delete"
	case OpCompress:
		return "Compress"
	case OpExtract:
		return "Extract"
	case OpCreate:
		return "Create"
	default:
		return "Process"
	}
}

// GetVerb returns the present tense verb for the operation
func (op OperationType) GetVerb() string {
	switch op {
	case OpCopy:
		return "Copying"
	case OpCut:
		return "Moving"
	case OpDelete:
		return "Deleting"
	case OpCompress:
		return "Compressing"
	case OpExtract:
		return "Extracting"
	case OpCreate:
		return "Creating"
	default:
		return "Processing"
	}
}

// GetPastVerb returns the past tense verb for the operation
func (op OperationType) GetPastVerb() string {
	switch op {
	case OpCopy:
		return "Copied"
	case OpCut:
		return "Moved"
	case OpDelete:
		return "Deleted"
	case OpCompress:
		return "Compressed"
	case OpExtract:
		return "Extracted"
	case OpCreate:
		return "Created"
	default:
		return "Processed"
	}
}
