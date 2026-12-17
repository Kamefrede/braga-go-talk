#!/bin/sh
# Same output as caveman v5.1.0's SessionStart activation hook (src/hooks/caveman-activate.js)
# for the default mode: a banner, then the SKILL.md body without its frontmatter.
skill="$(dirname "$0")/skills/caveman/SKILL.md"
printf 'CAVEMAN MODE ACTIVE — mode: caveman\n\n'
awk 'NR==1 && /^---$/ {fm=1; next} fm && /^---$/ {fm=0; next} !fm' "$skill"
