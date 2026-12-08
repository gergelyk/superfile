package notify

type ConfirmActionType int

const (
	RenameAction ConfirmActionType = iota
	DeleteAction
	QuitAction
	NoAction
	PermanentDeleteAction
	BulkRenameAction
	TransferAction
	BulkRenameRetryAction
	SymlinkAction
	UnpinAction
	UnmountAction
	TransferChoiceAction
	CopyPathAction
	GitAction
	RestoreBackupAction
	GitConfirmAction
	OverwriteAction
	OverwriteDirAction
)
