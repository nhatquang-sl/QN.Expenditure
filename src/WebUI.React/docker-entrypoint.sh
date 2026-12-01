#!/bin/sh
set -e

# Replace build-time placeholder with the actual runtime value from the environment.
# This allows VITE_API_ENDPOINT to be overridden via docker-compose environment: without
# rebuilding the image.
find /usr/share/nginx/html -name '*.js' -exec \
  sed -i "s|__VITE_API_ENDPOINT__|${VITE_API_ENDPOINT}|g" {} \;

exec nginx -g 'daemon off;'
