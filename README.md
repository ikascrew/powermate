PowerMate をLinux/Windowsで使用する為のソフトです

https://github.com/awly/pmd

を元に作成しましたが、
音量を調整するような作りになっていましたので、関数を登録しておいて、
それで実行するような形式にしたものです。


## Linux

udev を利用しています
上記プロジェクトと同じようにruleファイルを利用してデバイスを読み込みます

ACTION=="add", ENV{ID_USB_DRIVER}=="powermate", SYMLINK+="input/powermate", MODE="0666"

## Windows

Windows では Listen のパス引数は無視され、USBのベンダーID/プロダクトID
(0x077D/0x0410) でデバイスを自動検出します。udev等の設定は不要で、
デバイスを接続するだけで動作します。


