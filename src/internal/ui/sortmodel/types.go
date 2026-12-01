package sortmodel

type SortKind int

// NOTE: Update the validation of DefaultSortType config if you make changes here
const (
	SortByName SortKind = iota
	SortBySize
	SortByDate
	SortByType
	SortByNatural
	SortByDateCreated
	SortBySizeDirs
	SortBySizeDisk
	SortBySizeDiskDirs
)

// sortMenuOrder is the order of the kinds in the menu. The kinds keep their numbers, which are used by
// the default_sort_type config.
var sortMenuOrder = []SortKind{ //nolint: gochecknoglobals // Effectively const
	SortByNatural,
	SortByName,
	SortBySize,
	SortBySizeDirs,
	SortBySizeDisk,
	SortBySizeDiskDirs,
	SortByDate,
	SortByDateCreated,
	SortByType,
}

var SortOptionsStr = []string{ //nolint: gochecknoglobals // Effectively const
	"Name", "Size (apparent)", "Date Modified", "Suffix", "Natural", "Date Created",
	"Size (apparent, with dirs)", "Size (on disk)", "Size (on disk, with dirs)",
}

var SortOptionsShortStr = []string{ //nolint: gochecknoglobals // Effectively const
	"Name", "SizeA", "DateM", "Suffix", "Natural", "DateC", "SizeA+", "SizeD", "SizeD+",
}

// Sort options
type Model struct {
	Width  int
	Height int
	open   bool

	// Cursor has meaning only during open state, its lost on close
	Cursor int
}
