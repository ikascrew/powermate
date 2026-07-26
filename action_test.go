package powermate

import (
	"errors"
	"math"
	"testing"
)

// TestHandleFunc は HandleFunc で登録したハンドラが package-level の handler 変数に
// 反映され、Listen 実装から呼ばれるのと同じ形(Event を受け取り error を返す)で
// 呼び出せることを確認する。
func TestHandleFunc(t *testing.T) {
	// テスト後に他のテストへ影響しないよう元に戻す
	orig := handler
	defer func() { handler = orig }()

	var got Event
	called := false
	HandleFunc(func(e Event) error {
		called = true
		got = e
		return nil
	})

	want := Event{Type: Rotation, Value: Right}
	if err := handler(want); err != nil {
		t.Fatalf("handler() returned unexpected error: %v", err)
	}
	if !called {
		t.Fatal("HandleFunc で登録したハンドラが呼ばれなかった")
	}
	if got != want {
		t.Fatalf("handler received Event = %+v, want %+v", got, want)
	}
}

// TestHandleFuncError はハンドラが返したエラーがそのまま呼び出し元に返ることを確認する。
// listen_linux.go / listen_windows.go はこのエラーでループを終了する仕様のため重要。
func TestHandleFuncError(t *testing.T) {
	orig := handler
	defer func() { handler = orig }()

	wantErr := errors.New("boom")
	HandleFunc(func(e Event) error {
		return wantErr
	})

	if err := handler(Event{}); !errors.Is(err, wantErr) {
		t.Fatalf("handler() error = %v, want %v", err, wantErr)
	}
}

// TestEventConstants は Event の定数値の回帰テスト。
// Rotation/Press や Left・Up / Right・Down の値は listen_linux.go / listen_windows.go の
// 変換ロジックおよびクライアント側の分岐が依存する固定値。
func TestEventConstants(t *testing.T) {
	cases := []struct {
		name string
		got  int
		want int
	}{
		{"Rotation", Rotation, 1},
		{"None", None, 0},
		{"Press", Press, -1},
		{"Left", Left, 0},
		{"Right", Right, -1},
		{"Up", Up, 0},
		{"Down", Down, -1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("%s = %d, want %d", c.name, c.got, c.want)
			}
		})
	}
}

// TestHandleFunc_EventDispatch はテーブル駆動で HID イベント相当の Event
// (回転方向・押下/解放・境界値・レジストリにない不正値)がハンドラへそのまま
// 渡されることを確認する。listen_linux.go / listen_windows.go はどちらも
// binary.Varint やレポートバイトから組み立てた Event を素通しで handler に渡す
// だけなので、Event の値がそのまま保存されることが両実装の正しさの前提になる。
func TestHandleFunc_EventDispatch(t *testing.T) {
	orig := handler
	defer func() { handler = orig }()

	cases := []struct {
		name  string
		event Event
	}{
		{"rotation left", Event{Type: Rotation, Value: Left}},
		{"rotation right", Event{Type: Rotation, Value: Right}},
		{"press up (release)", Event{Type: Press, Value: Up}},
		{"press down (press)", Event{Type: Press, Value: Down}},
		{"none/zero type", Event{Type: None, Value: 0}},
		{"zero value", Event{Type: Rotation, Value: 0}},
		{"unrecognized type value", Event{Type: Type(42), Value: Value(7)}},
		{"unrecognized negative value", Event{Type: Rotation, Value: Value(-99)}},
		{"boundary max int", Event{Type: Type(math.MaxInt32), Value: Value(math.MaxInt32)}},
		{"boundary min int", Event{Type: Type(math.MinInt32), Value: Value(math.MinInt32)}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got Event
			called := false
			HandleFunc(func(e Event) error {
				called = true
				got = e
				return nil
			})

			if err := handler(c.event); err != nil {
				t.Fatalf("handler() returned unexpected error: %v", err)
			}
			if !called {
				t.Fatal("handler was not invoked")
			}
			if got != c.event {
				t.Fatalf("handler received Event = %+v, want %+v", got, c.event)
			}
		})
	}
}

// TestHandleFunc_Reassign は HandleFunc を複数回呼び出した場合、最後に登録した
// ハンドラだけが有効になり、以前のハンドラは呼ばれなくなることを確認する。
// listen_* の起動前に HandleFunc を呼び直すケース(再設定)を想定した回帰テスト。
func TestHandleFunc_Reassign(t *testing.T) {
	orig := handler
	defer func() { handler = orig }()

	firstCalled := false
	HandleFunc(func(e Event) error {
		firstCalled = true
		return nil
	})

	secondCalled := false
	var secondGot Event
	HandleFunc(func(e Event) error {
		secondCalled = true
		secondGot = e
		return nil
	})

	want := Event{Type: Press, Value: Down}
	if err := handler(want); err != nil {
		t.Fatalf("handler() returned unexpected error: %v", err)
	}
	if firstCalled {
		t.Fatal("previous handler was called after HandleFunc reassigned it")
	}
	if !secondCalled {
		t.Fatal("latest handler registered via HandleFunc was not called")
	}
	if secondGot != want {
		t.Fatalf("handler received Event = %+v, want %+v", secondGot, want)
	}
}

// TestLogf は Logger が未設定でも logf がパニックしないこと、
// 設定した場合に呼ばれることを確認する。
func TestLogf(t *testing.T) {
	orig := Logger
	defer func() { Logger = orig }()

	// 未設定時はパニックしないこと
	Logger = nil
	logf("no logger set: %d", 1)

	var gotFormat string
	var gotArgs []interface{}
	Logger = func(format string, v ...interface{}) {
		gotFormat = format
		gotArgs = v
	}
	logf("hello %s", "world")

	if gotFormat != "hello %s" {
		t.Fatalf("Logger format = %q, want %q", gotFormat, "hello %s")
	}
	if len(gotArgs) != 1 || gotArgs[0] != "world" {
		t.Fatalf("Logger args = %v, want [world]", gotArgs)
	}
}
