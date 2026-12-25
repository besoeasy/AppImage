#!/usr/bin/env bash
set -euo pipefail

# Prints the AppImage client version using the project scheme:
#   X.YYMM.Z
#   X = major (manual, bumped by devs)
#   Y = UTC year/month as YYMM (e.g. 2026-12 -> 2612)
#   Z = UTC minutes since the start of the current month: (day-1)*1440 + hour*60 + minute
#
# The result is monotonic, unambiguous, and compatible with MAJOR.MINOR.PATCH
# package versioning (apt/dnf/pacman compare numeric components).

X="${MAJOR:-1}"

read -r year month day hour minute <<EOF
$(date -u '+%y %m %d %H %M')
EOF

# Force base-10 so values like 08/09 are not parsed as octal.
year=$((10#$year))
month=$((10#$month))
day=$((10#$day))
hour=$((10#$hour))
minute=$((10#$minute))

Y=$((year * 100 + month))
Z=$(((day - 1) * 1440 + hour * 60 + minute))

printf '%s.%s.%s\n' "$X" "$Y" "$Z"
