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

// Logger を設定すると診断ログ(デバイス検出、生レポート等)を出力する
var Logger func(format string, v ...interface{})

func logf(format string, v ...interface{}) {
	if Logger != nil {
		Logger(format, v...)
	}
}
