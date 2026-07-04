package powermate

type Event struct {
	Type  Type
	Value Value
}

type Type int

const (
	Rotation = 1
	None     = 0
	Press    = -1
)

type Value int

const (
	Left  = 0
	Right = -1
)

const (
	Up   = 0
	Down = -1
)

var handler func(Event) error

func HandleFunc(fn func(Event) error) {
	handler = fn
}
