#!/usr/bin/env bash
# Rewrites the research console's custom media breakpoints into plain width queries (platform/ui needs no Lightning
# CSS plugin in a consumer). Usage: scripts/unbp.sh <files...>
sed -i '' -e 's/(--bp-sm)/(width >= 640px)/g; s/(--bp-desk)/(width >= 1024px)/g; s/(--bp-wide)/(width >= 1280px)/g; s/(--bp-xwide)/(width >= 1536px)/g' "$@"
