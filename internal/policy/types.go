package policy

type Rules struct {
	MaxSizeBytes   *int64   `json:"max_size_bytes,omitempty"`
	BlockMimeTypes []string `json:"block_mime_types,omitempty"`
}

type Policy struct {
	Name  string `json:"name"`
	Rules Rules  `json:"rules"`
}

type File struct {
	Filename  string
	MimeType  string
	SizeBytes int64
}

type Decision struct {
	Action string
	Reason string
}
