package mission

type Slug struct{ text string }

func ParseSlug(raw string) (Slug, error) {
	if len(raw) == 0 || len(raw) > maxSlugLength {
		return Slug{}, &ParseError{Input: raw, Reason: "a mission name has 1 to 64 characters"}
	}
	if raw[0] == '-' || raw[len(raw)-1] == '-' {
		return Slug{}, &ParseError{Input: raw, Reason: "a mission name cannot start or end with -"}
	}
	for index, char := range raw {
		if !isSlugChar(char) {
			return Slug{}, &ParseError{Input: raw, Reason: "a mission name uses a-z, 0-9 and single -"}
		}
		if char == '-' && raw[index-1] == '-' {
			return Slug{}, &ParseError{Input: raw, Reason: "a mission name uses a-z, 0-9 and single -"}
		}
	}
	return Slug{text: raw}, nil
}

func (s Slug) String() string {
	return s.text
}

const maxSlugLength = 64

func isSlugChar(char rune) bool {
	return ('a' <= char && char <= 'z') || ('0' <= char && char <= '9') || char == '-'
}
