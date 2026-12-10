package safetext

const frontMatterFence = "---"

const maxSlugLength = 64

//sumtype:decl
type Document interface{ isDocument() }

type WithFrontMatter struct {
	Head string
	Body string
}

type Plain struct{ Body string }

type ParseError struct {
	Input  string
	Reason string
}

type SlugError struct {
	Input  string
	Reason string
}
