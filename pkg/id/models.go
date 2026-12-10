package id

import "uuid"

const uuidVersion7 = 7

type Mission struct{ value }

type Session struct{ value }

type Run struct{ value }

type Request struct{ value }

type Event struct{ value }

type Kind interface {
	Mission | Session | Run | Request | Event
}

type ParseError struct {
	Input  string
	Reason string
}

type value struct{ uuid uuid.UUID }
