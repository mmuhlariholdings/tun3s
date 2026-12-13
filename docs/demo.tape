# Demo GIF for the README. Render with `make demo-gif` (needs vhs, ttyd and
# ffmpeg). Uses only the synthetic fixtures in testdata/fixtures.

Output docs/demo.gif

Set Shell "bash"
Set FontSize 15
Set Width 1280
Set Height 760
Set Padding 12
Set TypingSpeed 60ms
Set Theme "Builtin Dark"

Hide
Type "export TUN3S_HOME=$(mktemp -d) PATH=$PWD/bin:$PATH PS1='$ '" Enter
Type "clear" Enter
Show

Type "tun3s open --xdf testdata/fixtures/synthetic.xdf --bin testdata/fixtures/synthetic.bin" Sleep 500ms Enter
Sleep 2s

# Find a table and open it.
Ctrl+P Sleep 400ms
Type "embedded" Sleep 800ms Enter
Sleep 1.5s

# Move around and raise a few cells.
Type "ll" Sleep 300ms Type "jj" Sleep 400ms
Type "]]]" Sleep 1s
Type "P" Sleep 2s

# Open a second table and split the main pane.
Ctrl+P Sleep 400ms
Type "gear" Sleep 800ms Enter
Sleep 1.5s
Type ":" Sleep 400ms Type "split" Sleep 800ms Enter
Sleep 2.5s
Tab Sleep 1s

# Try another theme.
Space Sleep 600ms Type "t" Sleep 1s
Type "j" Sleep 900ms Type "j" Sleep 900ms Type "j" Sleep 1.2s
Escape Sleep 1s

Type "q" Sleep 500ms
