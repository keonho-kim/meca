#!/bin/sh
# Purpose: Register the fixed MECA launcher inside a new macOS guest.
# Pattern: Guest-only setup wrapper around the upstream enrollment program.
# Usage: Run from the shared volume in the template's Terminal.
# Related: internal/tools/desktop/vm/template_darwin.go.
set -eu

share="/Volumes/My Shared Files"
test -f "$share/guest-setup.sh"
launcher="$HOME/Applications/MECA Guest.app"
mkdir -p "$HOME/Applications"
if [ ! -e "$launcher" ]; then
  /usr/bin/osacompile -s -o "$launcher" \
    -e 'do shell script "/usr/bin/open -n -g " & quoted form of "/Volumes/My Shared Files/meca/Project.app"'
fi
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$launcher"
/bin/sh "$share/guest-setup.sh"
printf '\nFor MECA, enter the key above in Settings > Extensions or meca setup macos-vm on the host.\n'
